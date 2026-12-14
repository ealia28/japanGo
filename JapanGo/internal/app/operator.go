package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"

	"japango/internal/i18n"
	"japango/internal/store"
)

// The Operator console is in Russian only: its user is the JapanGo team, not a Customer.

// opInput is what the Operator's next text message is an answer to.
type opInput struct {
	Action    string // title, price, shipcost or rejreason
	RequestID int64
}

var conditionLabels = []struct{ Key, Label string }{
	{"new", "Новый, не использовался"},
	{"like_new", "Почти новый"},
	{"good", "Без заметных царапин и грязи"},
	{"fair", "Небольшие царапины или грязь"},
	{"poor", "Заметные царапины или грязь"},
	{"bad", "Плохое состояние"},
}

func conditionLabel(key string) string {
	for _, c := range conditionLabels {
		if c.Key == key {
			return c.Label
		}
	}
	return "—"
}

// notifyOperators sends every Operator the review card of a new Request.
// A failure to reach one Operator is logged and never blocks the Customer.
func (a *App) notifyOperators(ctx context.Context, r store.Request) {
	for id := range a.operators {
		if err := a.sendReviewCard(ctx, id, r); err != nil {
			log.Printf("notify operator %d about request %d: %v", id, r.ID, err)
		}
	}
}

func (a *App) sendReviewCard(ctx context.Context, chatID int64, r store.Request) error {
	text, kb := reviewCard(r)
	return a.sender.SendMessage(ctx, chatID, text, kb)
}

func reviewCard(r store.Request) (string, Keyboard) {
	var b strings.Builder
	fmt.Fprintf(&b, "Заявка №%d · Mercari\n", r.ID)
	if r.Title != "" {
		b.WriteString(r.Title + "\n")
	} else {
		b.WriteString("⚠️ Название не прочитано\n")
	}
	if r.PriceJPY != nil {
		fmt.Fprintf(&b, "Цена: ¥%s\n", formatYen(*r.PriceJPY))
	} else {
		b.WriteString("⚠️ Цена не прочитана\n")
	}
	b.WriteString(r.URL + "\n\n")

	fmt.Fprintf(&b, "Состояние: %s\n", conditionLabel(r.Condition))
	fmt.Fprintf(&b, "Доставка по Японии: %s\n", shippingLabel(r))
	fmt.Fprintf(&b, "Наличие: %s\n\n", availabilityLabel(r.Availability))

	switch {
	case r.Status == store.StatusRejected:
		fmt.Fprintf(&b, "❌ Отклонена: %s", r.RejectReason)
		return b.String(), nil
	case r.Status == store.StatusQuoted:
		b.WriteString("💬 Расчёт выставлен, ждём клиента")
		return b.String(), nil
	case r.Status == store.StatusExpired:
		b.WriteString("⌛ Расчёт истёк, клиент может запросить новый")
		return b.String(), nil
	case r.Status == store.StatusCancelled:
		b.WriteString("🚫 Отменена клиентом")
		return b.String(), nil
	case r.Status != store.StatusRequest:
		fmt.Fprintf(&b, "Статус: %s", r.Status)
		return b.String(), nil
	case r.ReadyForQuote():
		b.WriteString("✅ Готово к расчёту")
	default:
		b.WriteString("⏳ Осталось заполнить: " + strings.Join(missingFields(r), ", "))
		if r.Availability == store.AvailabilityNo {
			b.WriteString("\nЛот недоступен: отклоните заявку.")
		}
	}

	id := r.ID
	var quoteRow []Button
	if r.ReadyForQuote() {
		quoteRow = []Button{{Text: "💬 Выставить расчёт", Data: fmt.Sprintf("op:quote:%d", id)}}
	}
	kb := Keyboard{
		{{Text: "Состояние", Data: fmt.Sprintf("op:cond:%d", id)}, {Text: "Доставка", Data: fmt.Sprintf("op:ship:%d", id)}, {Text: "Наличие", Data: fmt.Sprintf("op:avail:%d", id)}},
		{{Text: "Исправить название", Data: fmt.Sprintf("op:title:%d", id)}, {Text: "Исправить цену", Data: fmt.Sprintf("op:price:%d", id)}},
		{{Text: "Отклонить", Data: fmt.Sprintf("op:rej:%d", id)}},
	}
	if quoteRow != nil {
		kb = append(Keyboard{quoteRow}, kb...)
	}
	return b.String(), kb
}

func shippingLabel(r store.Request) string {
	switch r.Shipping {
	case store.ShippingSeller:
		return "включена в цену (платит продавец)"
	case store.ShippingBuyerKnown:
		if r.ShippingJPY != nil {
			return fmt.Sprintf("платит покупатель, ¥%s", formatYen(*r.ShippingJPY))
		}
	case store.ShippingBuyerUnknown:
		return "платит покупатель, сумма неизвестна (войдёт во второй платёж)"
	}
	return "—"
}

func availabilityLabel(v string) string {
	switch v {
	case store.AvailabilityYes:
		return "доступен"
	case store.AvailabilityNo:
		return "недоступен"
	}
	return "—"
}

func missingFields(r store.Request) []string {
	var m []string
	if r.Title == "" {
		m = append(m, "название")
	}
	if r.PriceJPY == nil {
		m = append(m, "цена")
	}
	if r.Condition == "" {
		m = append(m, "состояние")
	}
	if r.Shipping == "" {
		m = append(m, "доставка")
	}
	if r.Availability != store.AvailabilityYes {
		m = append(m, "наличие")
	}
	return m
}

// handleOperatorMessage handles an Operator's commands and answers to questions.
// It reports handled=false for anything else, which then goes through the Customer flow.
func (a *App) handleOperatorMessage(ctx context.Context, operatorID int64, text string) (handled bool, err error) {
	switch {
	case text == "/cancel":
		a.clearInput(operatorID)
		return true, a.say(ctx, operatorID, "Отменено.")
	case text == "/requests":
		return true, a.listOpenRequests(ctx, operatorID)
	}
	in, ok := a.pendingInput(operatorID)
	if !ok || strings.HasPrefix(text, "/") {
		return false, nil
	}
	return true, a.applyInput(ctx, operatorID, in, text)
}

func (a *App) listOpenRequests(ctx context.Context, operatorID int64) error {
	open, err := a.store.OpenRequests(ctx)
	if err != nil {
		return err
	}
	if len(open) == 0 {
		return a.say(ctx, operatorID, "Открытых заявок нет.")
	}
	var b strings.Builder
	var kb Keyboard
	b.WriteString("Открытые заявки:\n")
	for _, r := range open {
		title := r.Title
		if title == "" {
			title = "(название не прочитано)"
		}
		mark := "⏳"
		if r.ReadyForQuote() {
			mark = "✅"
		}
		fmt.Fprintf(&b, "%s №%d · %s\n", mark, r.ID, title)
		kb = append(kb, []Button{{Text: fmt.Sprintf("Открыть №%d", r.ID), Data: fmt.Sprintf("op:open:%d", r.ID)}})
	}
	return a.sender.SendMessage(ctx, operatorID, b.String(), kb)
}

var digitsOnly = regexp.MustCompile(`[^0-9]`)

// parseYen reads an amount such as "3199", "¥3,199" or "3 199 円".
func parseYen(s string) (int64, bool) {
	d := digitsOnly.ReplaceAllString(s, "")
	if d == "" || len(d) > 9 {
		return 0, false
	}
	n, err := strconv.ParseInt(d, 10, 64)
	return n, err == nil
}

func (a *App) applyInput(ctx context.Context, operatorID int64, in opInput, text string) error {
	var (
		applied bool
		err     error
		retry   string
	)
	switch in.Action {
	case "title":
		if text == "" || len([]rune(text)) > 200 {
			retry = "Название должно быть от 1 до 200 символов. Пришлите ещё раз или /cancel."
			break
		}
		applied, err = a.store.SetTitle(ctx, in.RequestID, text)
	case "price":
		n, ok := parseYen(text)
		if !ok || n == 0 {
			retry = "Не похоже на цену. Пришлите число в иенах, например 3199, или /cancel."
			break
		}
		applied, err = a.store.SetPrice(ctx, in.RequestID, n)
	case "shipcost":
		n, ok := parseYen(text)
		if !ok {
			retry = "Не похоже на сумму. Пришлите число в иенах, например 800, нажмите «Неизвестна» или /cancel."
			break
		}
		applied, err = a.store.SetShipping(ctx, in.RequestID, store.ShippingBuyerKnown, &n)
	case "rejreason":
		if text == "" || len([]rune(text)) > 300 {
			retry = "Причина должна быть от 1 до 300 символов. Пришлите ещё раз или /cancel."
			break
		}
		return a.reject(ctx, operatorID, in.RequestID, "other", text)
	}
	if retry != "" {
		return a.say(ctx, operatorID, retry)
	}
	if err != nil {
		return err
	}
	a.clearInput(operatorID)
	return a.afterEdit(ctx, operatorID, in.RequestID, applied)
}

// handleOperatorCallback handles an Operator button. data looks like op:<action>:<id>[:<value>].
func (a *App) handleOperatorCallback(ctx context.Context, operatorID int64, data string) error {
	parts := strings.Split(data, ":")
	if len(parts) < 3 {
		return nil
	}
	action, value := parts[1], ""
	id, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return nil
	}
	if len(parts) > 3 {
		value = parts[3]
	}
	a.clearInput(operatorID)

	r, err := a.store.GetRequest(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return a.say(ctx, operatorID, fmt.Sprintf("Заявки №%d нет.", id))
	}
	if err != nil {
		return err
	}
	if action == "open" {
		return a.sendReviewCard(ctx, operatorID, r)
	}
	if r.Status != store.StatusRequest {
		return a.alreadyHandled(ctx, operatorID, r)
	}

	switch action {
	case "cond":
		if value == "" {
			var kb Keyboard
			for _, c := range conditionLabels {
				kb = append(kb, []Button{{Text: c.Label, Data: fmt.Sprintf("op:cond:%d:%s", id, c.Key)}})
			}
			return a.sender.SendMessage(ctx, operatorID, fmt.Sprintf("Заявка №%d: какое состояние?", id), kb)
		}
		ok, err := a.store.SetCondition(ctx, id, value)
		return a.editResult(ctx, operatorID, id, ok, err)

	case "ship":
		switch value {
		case "":
			return a.sender.SendMessage(ctx, operatorID, fmt.Sprintf("Заявка №%d: кто платит за доставку по Японии?", id), Keyboard{
				{{Text: "Включена в цену (платит продавец)", Data: fmt.Sprintf("op:ship:%d:seller", id)}},
				{{Text: "Платит покупатель", Data: fmt.Sprintf("op:ship:%d:buyer", id)}},
			})
		case "seller":
			zero := int64(0)
			ok, err := a.store.SetShipping(ctx, id, store.ShippingSeller, &zero)
			return a.editResult(ctx, operatorID, id, ok, err)
		case "buyer":
			a.setInput(operatorID, opInput{Action: "shipcost", RequestID: id})
			return a.sender.SendMessage(ctx, operatorID, fmt.Sprintf("Заявка №%d: сколько стоит доставка по Японии? Пришлите сумму в иенах.", id), Keyboard{
				{{Text: "Неизвестна", Data: fmt.Sprintf("op:ship:%d:unknown", id)}},
			})
		case "unknown":
			ok, err := a.store.SetShipping(ctx, id, store.ShippingBuyerUnknown, nil)
			return a.editResult(ctx, operatorID, id, ok, err)
		}

	case "avail":
		switch value {
		case "":
			return a.sender.SendMessage(ctx, operatorID, fmt.Sprintf("Заявка №%d: лот доступен на Mercari?", id), Keyboard{{
				{Text: "Доступен", Data: fmt.Sprintf("op:avail:%d:yes", id)},
				{Text: "Недоступен", Data: fmt.Sprintf("op:avail:%d:no", id)},
			}})
		case "yes", "no":
			v := store.AvailabilityYes
			if value == "no" {
				v = store.AvailabilityNo
			}
			ok, err := a.store.SetAvailability(ctx, id, v)
			return a.editResult(ctx, operatorID, id, ok, err)
		}

	case "title", "price":
		a.setInput(operatorID, opInput{Action: action, RequestID: id})
		what := "новое название"
		if action == "price" {
			what = "цену в иенах"
		}
		return a.say(ctx, operatorID, fmt.Sprintf("Заявка №%d: пришлите %s (или /cancel).", id, what))

	case "quote":
		return a.operatorQuote(ctx, operatorID, r)

	case "rej":
		if value == "" {
			return a.sender.SendMessage(ctx, operatorID, fmt.Sprintf("Заявка №%d: почему отклоняем?", id), Keyboard{
				{{Text: "Запрещённый товар", Data: fmt.Sprintf("op:rej:%d:prohibited", id)}},
				{{Text: "Лот недоступен", Data: fmt.Sprintf("op:rej:%d:unavailable", id)}},
				{{Text: "Другая причина…", Data: fmt.Sprintf("op:rej:%d:other", id)}},
			})
		}
		if value == "other" {
			a.setInput(operatorID, opInput{Action: "rejreason", RequestID: id})
			return a.say(ctx, operatorID, fmt.Sprintf("Заявка №%d: напишите причину, её увидит клиент (или /cancel).", id))
		}
		return a.reject(ctx, operatorID, id, value, "")
	}
	return nil
}

func (a *App) editResult(ctx context.Context, operatorID, requestID int64, applied bool, err error) error {
	if err != nil {
		return err
	}
	return a.afterEdit(ctx, operatorID, requestID, applied)
}

// afterEdit shows the updated card, or explains that the Request was handled in the meantime.
func (a *App) afterEdit(ctx context.Context, operatorID, requestID int64, applied bool) error {
	r, err := a.store.GetRequest(ctx, requestID)
	if err != nil {
		return err
	}
	if !applied {
		return a.alreadyHandled(ctx, operatorID, r)
	}
	return a.sendReviewCard(ctx, operatorID, r)
}

func (a *App) alreadyHandled(ctx context.Context, operatorID int64, r store.Request) error {
	return a.say(ctx, operatorID, fmt.Sprintf("Заявка №%d уже обработана (статус: %s), изменить её нельзя.", r.ID, r.Status))
}

// reject ends a Request and tells the Customer why. kind is prohibited, unavailable or other.
func (a *App) reject(ctx context.Context, operatorID, requestID int64, kind, customReason string) error {
	reason, key := customReason, i18n.RejectOther
	switch kind {
	case "prohibited":
		reason, key = "запрещённый товар", i18n.RejectProhibited
	case "unavailable":
		reason, key = "лот недоступен", i18n.RejectUnavailable
	}

	applied, err := a.store.Reject(ctx, requestID, reason)
	if err != nil {
		return err
	}
	a.clearInput(operatorID)
	if !applied {
		return a.afterEdit(ctx, operatorID, requestID, false)
	}

	r, err := a.store.GetRequest(ctx, requestID)
	if err != nil {
		return err
	}
	c, err := a.store.CustomerByID(ctx, r.CustomerID)
	if err != nil {
		return err
	}
	if key == i18n.RejectOther {
		err = a.sendf(ctx, c, key, r.ID, reason)
	} else {
		err = a.sendf(ctx, c, key, r.ID)
	}
	if err != nil {
		log.Printf("tell customer about rejected request %d: %v", r.ID, err)
	}
	return a.sendReviewCard(ctx, operatorID, r)
}

func (a *App) say(ctx context.Context, operatorID int64, text string) error {
	return a.sender.SendMessage(ctx, operatorID, text, nil)
}

func (a *App) setInput(operatorID int64, in opInput) {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	a.opInput[operatorID] = in
}

func (a *App) clearInput(operatorID int64) {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	delete(a.opInput, operatorID)
}

func (a *App) pendingInput(operatorID int64) (opInput, bool) {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	in, ok := a.opInput[operatorID]
	return in, ok
}
