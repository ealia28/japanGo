package app_test

import (
	"strings"
	"testing"

	"japango/internal/i18n"
	"japango/internal/marketplace"
	"japango/internal/store"
)

// withRequest returns a harness with an onboarded Customer whose Request №1 is waiting for the Operator.
func withRequest(t *testing.T, lang string) *harness {
	h := onboarded(t, lang)
	h.reader.results["m94751400796"] = readResult{listing: casio}
	h.say("https://jp.mercari.com/item/m94751400796")
	return h
}

// opCard is the last message the Operator received.
func (h *harness) opCard() sentMessage { h.t.Helper(); return h.tg.lastTo(h.t, operatorID) }

// opPress presses the Operator button whose label starts with the given text, on the latest
// message that has one, the way a person would.
func (h *harness) opPress(label string) {
	h.t.Helper()
	msgs := h.tg.sentTo(operatorID)
	for i := len(msgs) - 1; i >= 0; i-- {
		for _, row := range msgs[i].Keyboard {
			for _, b := range row {
				if strings.HasPrefix(b.Text, label) {
					h.pressAs(operatorID, b.Data)
					return
				}
			}
		}
	}
	h.t.Fatalf("no Operator button starting with %q", label)
}

func (h *harness) request(id int64) store.Request {
	h.t.Helper()
	r, err := h.store.GetRequest(ctxBackground, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

func hasButton(m sentMessage, label string) bool {
	for _, row := range m.Keyboard {
		for _, b := range row {
			if strings.HasPrefix(b.Text, label) {
				return true
			}
		}
	}
	return false
}

func TestNewRequestReachesTheOperator(t *testing.T) {
	h := withRequest(t, "ru")

	card := h.opCard()
	for _, want := range []string{"Заявка №1", casio.Title, "¥4,080", "https://jp.mercari.com/item/m94751400796", "Осталось заполнить"} {
		if !contains(card.Text, want) {
			t.Errorf("card %q does not contain %q", card.Text, want)
		}
	}
	for _, label := range []string{"Состояние", "Доставка", "Наличие", "Отклонить"} {
		if !hasButton(card, label) {
			t.Errorf("card has no %q button", label)
		}
	}
}

func TestOperatorCompletesTheReview(t *testing.T) {
	h := withRequest(t, "ru")

	h.opPress("Состояние")
	h.opPress("Почти новый")
	h.opPress("Доставка")
	h.opPress("Платит покупатель")
	h.sayAs(operatorID, "800 иен")
	h.opPress("Наличие")
	h.opPress("Доступен")

	card := h.opCard()
	for _, want := range []string{"✅ Готово к расчёту", "Почти новый", "платит покупатель, ¥800", "доступен"} {
		if !contains(card.Text, want) {
			t.Errorf("card %q does not contain %q", card.Text, want)
		}
	}
	r := h.request(1)
	if !r.ReadyForQuote() || r.Condition != "like_new" || r.Shipping != store.ShippingBuyerKnown || r.ShippingJPY == nil || *r.ShippingJPY != 800 {
		t.Fatalf("request = %+v", r)
	}
}

func TestShippingIncludedOrUnknown(t *testing.T) {
	h := withRequest(t, "ru")
	h.opPress("Доставка")
	h.opPress("Включена в цену")
	if r := h.request(1); r.Shipping != store.ShippingSeller || r.ShippingJPY == nil || *r.ShippingJPY != 0 {
		t.Fatalf("seller pays: %+v", r)
	}
	if !contains(h.opCard().Text, "включена в цену") {
		t.Fatalf("card = %q", h.opCard().Text)
	}

	h.opPress("Доставка")
	h.opPress("Платит покупатель")
	h.opPress("Неизвестна")
	r := h.request(1)
	if r.Shipping != store.ShippingBuyerUnknown || r.ShippingJPY != nil {
		t.Fatalf("unknown cost: %+v", r)
	}
	if !contains(h.opCard().Text, "войдёт во второй платёж") {
		t.Fatalf("card = %q", h.opCard().Text)
	}
}

func TestUnavailableListingIsNotReadyAndSuggestsRejecting(t *testing.T) {
	h := withRequest(t, "ru")
	h.opPress("Наличие")
	h.opPress("Недоступен")

	card := h.opCard()
	if !contains(card.Text, "отклоните заявку") || h.request(1).ReadyForQuote() {
		t.Fatalf("card = %q", card.Text)
	}
}

func TestOperatorFillsInAnUnreadableRequest(t *testing.T) {
	h := onboarded(t, "ru")
	h.reader.results["m10086243076"] = readResult{err: marketplace.ErrUnreadable}
	h.say("https://jp.mercari.com/item/m10086243076")

	card := h.opCard()
	if !contains(card.Text, "Название не прочитано") || !contains(card.Text, "Цена не прочитана") {
		t.Fatalf("card = %q", card.Text)
	}

	h.opPress("Исправить название")
	h.sayAs(operatorID, "Rassvet XL tシャツ ロゴ")
	h.opPress("Исправить цену")
	h.sayAs(operatorID, "¥3,199")

	r := h.request(1)
	if r.Title != "Rassvet XL tシャツ ロゴ" || r.PriceJPY == nil || *r.PriceJPY != 3199 {
		t.Fatalf("request = %+v", r)
	}
	if card := h.opCard(); contains(card.Text, "не прочитан") || !contains(card.Text, "¥3,199") {
		t.Fatalf("card = %q", card.Text)
	}
}

func TestBadOperatorAnswersAreAskedAgainAndChangeNothing(t *testing.T) {
	h := withRequest(t, "ru")

	h.opPress("Исправить цену")
	h.sayAs(operatorID, "дорого")
	if !contains(h.opCard().Text, "Не похоже на цену") {
		t.Fatalf("reply = %q", h.opCard().Text)
	}
	h.sayAs(operatorID, "0")
	if !contains(h.opCard().Text, "Не похоже на цену") {
		t.Fatalf("reply = %q", h.opCard().Text)
	}
	if r := h.request(1); r.PriceJPY == nil || *r.PriceJPY != 4080 {
		t.Fatalf("price changed to %v", r.PriceJPY)
	}

	// Still waiting for a price, so a good answer now works.
	h.sayAs(operatorID, "4500")
	if r := h.request(1); *r.PriceJPY != 4500 {
		t.Fatalf("price = %d", *r.PriceJPY)
	}

	h.opPress("Доставка")
	h.opPress("Платит покупатель")
	h.sayAs(operatorID, "abc")
	if !contains(h.opCard().Text, "Не похоже на сумму") || h.request(1).Shipping != "" {
		t.Fatalf("reply = %q, shipping = %q", h.opCard().Text, h.request(1).Shipping)
	}
}

func TestCancelDropsThePendingQuestion(t *testing.T) {
	h := withRequest(t, "ru")
	h.opPress("Исправить цену")
	h.sayAs(operatorID, "/cancel")

	h.sayAs(operatorID, "5000") // no longer an answer to anything
	if r := h.request(1); *r.PriceJPY != 4080 {
		t.Fatalf("price = %d", *r.PriceJPY)
	}
}

func TestOnlyOperatorsCanUseOperatorButtons(t *testing.T) {
	h := withRequest(t, "ru")
	before := len(h.tg.sentTo(operatorID))

	h.press("op:rej:1:prohibited")
	h.press("op:cond:1:new")
	h.press("op:open:1")

	if r := h.request(1); r.Status != store.StatusRequest || r.Condition != "" {
		t.Fatalf("a Customer changed the Request: %+v", r)
	}
	if got := len(h.tg.sentTo(operatorID)); got != before {
		t.Fatalf("Operator got %d new messages", got-before)
	}
	for _, m := range h.tg.sentTo(userID) {
		if contains(m.Text, "Заявка №1 ·") {
			t.Fatalf("Customer saw the Operator card: %q", m.Text)
		}
	}
}

func TestRejectAsProhibitedItem(t *testing.T) {
	h := withRequest(t, "ru")

	h.opPress("Отклонить")
	h.opPress("Запрещённый товар")

	want := strings.Replace(i18n.T(i18n.RU, i18n.RejectProhibited), "%d", "1", 1)
	if got := h.tg.lastTo(t, userID).Text; got != want {
		t.Fatalf("Customer got %q, want %q", got, want)
	}
	r := h.request(1)
	if r.Status != store.StatusRejected || r.RejectReason != "запрещённый товар" {
		t.Fatalf("request = %+v", r)
	}
	card := h.opCard()
	if !contains(card.Text, "❌ Отклонена: запрещённый товар") || len(card.Keyboard) != 0 {
		t.Fatalf("card = %+v", card)
	}
}

func TestRejectWithAReasonOfTheOperatorsOwn(t *testing.T) {
	h := withRequest(t, "en")

	h.opPress("Отклонить")
	h.opPress("Другая причина")
	h.sayAs(operatorID, "the seller does not ship abroad")

	got := h.tg.lastTo(t, userID).Text
	if got != "Request #1: sorry, we cannot buy this. Reason: the seller does not ship abroad" {
		t.Fatalf("Customer got %q", got)
	}
	if r := h.request(1); r.Status != store.StatusRejected || r.RejectReason != "the seller does not ship abroad" {
		t.Fatalf("request = %+v", r)
	}
}

func TestRejectingAnUnavailableListing(t *testing.T) {
	h := withRequest(t, "en")
	h.opPress("Отклонить")
	h.opPress("Лот недоступен")

	want := strings.Replace(i18n.T(i18n.EN, i18n.RejectUnavailable), "%d", "1", 1)
	if got := h.tg.lastTo(t, userID).Text; got != want {
		t.Fatalf("Customer got %q, want %q", got, want)
	}
}

func TestAHandledRequestCannotBeChangedOrRejectedAgain(t *testing.T) {
	h := withRequest(t, "ru")
	h.opPress("Отклонить")
	h.opPress("Запрещённый товар")
	customerMessages := len(h.tg.sentTo(userID))

	for _, data := range []string{"op:rej:1:unavailable", "op:cond:1:new", "op:avail:1:yes", "op:ship:1:seller", "op:title:1"} {
		h.pressAs(operatorID, data)
		if got := h.opCard().Text; !contains(got, "уже обработана") {
			t.Errorf("%s: reply = %q", data, got)
		}
	}
	if r := h.request(1); r.Condition != "" || r.Availability != "" || r.RejectReason != "запрещённый товар" {
		t.Fatalf("request changed: %+v", r)
	}
	if got := len(h.tg.sentTo(userID)); got != customerMessages {
		t.Fatalf("Customer was messaged again (%d new)", got-customerMessages)
	}
}

func TestAnEditRacingWithARejectionIsRefused(t *testing.T) {
	// The Operator has a question open, then the Request is rejected before they answer.
	h := withRequest(t, "ru")
	h.opPress("Исправить цену")
	if _, err := h.store.Reject(ctxBackground, 1, "гонка"); err != nil {
		t.Fatal(err)
	}

	h.sayAs(operatorID, "9999")

	if !contains(h.opCard().Text, "уже обработана") {
		t.Fatalf("reply = %q", h.opCard().Text)
	}
	if r := h.request(1); *r.PriceJPY != 4080 {
		t.Fatalf("price = %d", *r.PriceJPY)
	}
}

func TestRequestsCommandListsOpenRequests(t *testing.T) {
	h := onboarded(t, "ru")
	h.sayAs(operatorID, "/requests")
	if got := h.opCard().Text; got != "Открытых заявок нет." {
		t.Fatalf("reply = %q", got)
	}

	other := casio
	other.ItemID, other.Title, other.PriceJPY = "m93219906064", "NIKEA.P.C. スニーカー", 2200
	h.reader.results["m94751400796"] = readResult{listing: casio}
	h.reader.results["m93219906064"] = readResult{listing: other}
	h.say("https://jp.mercari.com/item/m94751400796")
	h.say("https://jp.mercari.com/item/m93219906064")

	h.sayAs(operatorID, "/requests")
	list := h.opCard()
	if !contains(list.Text, "№1") || !contains(list.Text, "№2") || !hasButton(list, "Открыть №1") {
		t.Fatalf("list = %+v", list)
	}

	h.opPress("Открыть №2")
	if !contains(h.opCard().Text, "NIKEA.P.C.") {
		t.Fatalf("card = %q", h.opCard().Text)
	}

	h.opPress("Отклонить")
	h.opPress("Запрещённый товар")
	h.sayAs(operatorID, "/requests")
	if got := h.opCard().Text; contains(got, "№2") || !contains(got, "№1") {
		t.Fatalf("list after rejecting №2 = %q", got)
	}
}

func TestAnOperatorsOrdinaryMessagesGoThroughTheCustomerFlow(t *testing.T) {
	h := newHarness(t)
	h.sayAs(operatorID, "/start")
	if got, want := h.tg.lastTo(t, operatorID).Text, i18n.T(i18n.RU, i18n.ChooseLanguage); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRepeatedLinkReturnsTheOpenRequest(t *testing.T) {
	h := withRequest(t, "ru")
	operatorMessages := len(h.tg.sentTo(operatorID))

	h.say("https://jp.mercari.com/item/m94751400796?utm_source=share")

	want := strings.Replace(i18n.T(i18n.RU, i18n.DuplicateRequest), "%d", "1", 1)
	if got := h.tg.lastTo(t, userID).Text; got != want {
		t.Fatalf("Customer got %q, want %q", got, want)
	}
	if len(h.requests()) != 1 {
		t.Fatalf("expected one Request, got %d", len(h.requests()))
	}
	if len(h.reader.calls) != 1 {
		t.Fatalf("reader was called %d times", len(h.reader.calls))
	}
	if got := len(h.tg.sentTo(operatorID)); got != operatorMessages {
		t.Fatalf("Operator was notified again")
	}
}

func TestALinkAfterARejectionStartsAFreshRequest(t *testing.T) {
	h := withRequest(t, "ru")
	h.opPress("Отклонить")
	h.opPress("Лот недоступен")

	h.say("https://jp.mercari.com/item/m94751400796")

	if rs := h.requests(); len(rs) != 2 {
		t.Fatalf("expected a second Request, got %d", len(rs))
	}
}

func TestAnOperatorWhoCannotBeReachedDoesNotBlockTheCustomer(t *testing.T) {
	h := onboarded(t, "ru")
	h.tg.failFor = operatorID
	h.reader.results["m94751400796"] = readResult{listing: casio}

	h.say("https://jp.mercari.com/item/m94751400796")

	if len(h.requests()) != 1 || len(h.tg.photos) != 1 {
		t.Fatal("the Customer's Request was lost because the Operator could not be notified")
	}
}
