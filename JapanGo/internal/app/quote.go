package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"

	"japango/internal/i18n"
	"japango/internal/pricing"
	"japango/internal/store"
)

// errRates means no usable exchange rates could be had, so no Quote can be priced.
var errRates = errors.New("exchange rates unavailable")

// currencyOrder is the order amounts are shown in.
var currencyOrder = []string{"USDT", "RUB", "CNY"}

// issueQuote prices a reviewed Request at today's rates and stores the Quote.
func (a *App) issueQuote(ctx context.Context, r store.Request) (store.Quote, error) {
	if !r.ReviewComplete() {
		return store.Quote{}, store.ErrConflict
	}
	current, err := a.rates.Rates(ctx)
	if err != nil {
		return store.Quote{}, fmt.Errorf("%w: %v", errRates, err)
	}

	var domestic *int64
	switch r.Shipping {
	case store.ShippingSeller:
		zero := int64(0)
		domestic = &zero
	case store.ShippingBuyerKnown:
		domestic = r.ShippingJPY
	}
	b := pricing.Compute(*r.PriceJPY, domestic, a.price)
	amounts, used, err := pricing.Amounts(b.TotalJPY, current, a.price)
	if err != nil {
		return store.Quote{}, fmt.Errorf("%w: %v", errRates, err)
	}

	now := a.now()
	return a.store.IssueQuote(ctx, store.Quote{
		RequestID:        r.ID,
		ListingJPY:       b.ListingJPY,
		ServiceFeeJPY:    b.ServiceFeeJPY,
		TransitFeeJPY:    b.TransitFeeJPY,
		DomesticJPY:      b.DomesticJPY,
		DomesticDeferred: b.DomesticDeferred,
		TotalJPY:         b.TotalJPY,
		Amounts:          amounts,
		Rates:            used,
		CreatedAt:        now,
		ExpiresAt:        now.Add(a.price.Validity),
	})
}

// operatorQuote is the Operator's "issue Quote" button.
func (a *App) operatorQuote(ctx context.Context, operatorID int64, r store.Request) error {
	if !r.ReadyForQuote() {
		return a.say(ctx, operatorID, fmt.Sprintf("Заявка №%d ещё не готова к расчёту: заполните %s.", r.ID, strings.Join(missingFields(r), ", ")))
	}
	q, err := a.issueQuote(ctx, r)
	switch {
	case errors.Is(err, errRates):
		log.Printf("quote for request %d: %v", r.ID, err)
		return a.say(ctx, operatorID, fmt.Sprintf("Не удалось получить курсы валют, расчёт по заявке №%d не выставлен. Попробуйте позже.", r.ID))
	case errors.Is(err, store.ErrConflict):
		return a.afterEdit(ctx, operatorID, r.ID, false)
	case err != nil:
		return err
	}

	c, err := a.store.CustomerByID(ctx, r.CustomerID)
	if err != nil {
		return err
	}
	if err := a.sendQuote(ctx, c, q); err != nil {
		log.Printf("send quote %d to customer: %v", q.ID, err)
		return a.say(ctx, operatorID, fmt.Sprintf("Расчёт по заявке №%d создан, но клиенту отправить не удалось. Клиент увидит его, если напишет боту.", r.ID))
	}
	if err := a.say(ctx, operatorID, fmt.Sprintf("Расчёт по заявке №%d отправлен клиенту.", r.ID)); err != nil {
		return err
	}
	return a.afterEdit(ctx, operatorID, r.ID, true)
}

// sendQuote shows a Customer a Quote with its Buy and Cancel buttons.
func (a *App) sendQuote(ctx context.Context, c store.Customer, q store.Quote) error {
	lang := i18n.Lang(c.Language)
	t := func(k i18n.Key, args ...any) string { return fmt.Sprintf(i18n.T(lang, k), args...) }

	var b strings.Builder
	b.WriteString(t(i18n.QuoteTitle, q.RequestID) + "\n\n")
	b.WriteString(t(i18n.QuoteListing, formatYen(q.ListingJPY)) + "\n")
	b.WriteString(t(i18n.QuoteService, formatYen(q.ServiceFeeJPY)) + "\n")
	b.WriteString(t(i18n.QuoteTransit, formatYen(q.TransitFeeJPY)) + "\n")
	switch {
	case q.DomesticDeferred:
		b.WriteString(t(i18n.QuoteDomesticDeferred) + "\n")
	case q.DomesticJPY == 0:
		b.WriteString(t(i18n.QuoteDomesticIncluded) + "\n")
	default:
		b.WriteString(t(i18n.QuoteDomestic, formatYen(q.DomesticJPY)) + "\n")
	}
	b.WriteString("\n" + t(i18n.QuoteTotal, formatYen(q.TotalJPY)) + "\n\n")

	b.WriteString(t(i18n.QuoteCurrencies) + "\n")
	for _, cur := range currencyOrder {
		if minor, ok := q.Amounts[cur]; ok {
			fmt.Fprintf(&b, "%s: %s\n", cur, formatMinor(minor))
		}
	}
	b.WriteString("\n" + t(i18n.QuoteValid, q.ExpiresAt.UTC().Format("02.01.2006 15:04")))

	return a.sender.SendMessage(ctx, c.ChatID, b.String(), Keyboard{{
		{Text: t(i18n.BtnBuy), Data: fmt.Sprintf("q:buy:%d", q.ID)},
		{Text: t(i18n.BtnCancel), Data: fmt.Sprintf("q:cancel:%d", q.ID)},
	}})
}

// formatMinor writes an amount in a currency's smallest unit as 3,784.00.
func formatMinor(n int64) string {
	return fmt.Sprintf("%s.%02d", formatYen(n/100), n%100)
}

// sendExpired tells a Customer their Quote ran out and offers a new one.
func (a *App) sendExpired(ctx context.Context, c store.Customer, requestID int64) error {
	lang := i18n.Lang(c.Language)
	return a.sender.SendMessage(ctx, c.ChatID, fmt.Sprintf(i18n.T(lang, i18n.QuoteExpired), requestID), Keyboard{{
		{Text: i18n.T(lang, i18n.BtnRenew), Data: fmt.Sprintf("q:renew:%d", requestID)},
	}})
}

// ExpireQuotes ends every Quote whose time is up and tells its Customer. Run it on a timer.
func (a *App) ExpireQuotes(ctx context.Context) error {
	due, err := a.store.DueQuotes(ctx, a.now())
	if err != nil {
		return err
	}
	for _, q := range due {
		ok, err := a.store.ExpireQuote(ctx, q.ID)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		r, err := a.store.GetRequest(ctx, q.RequestID)
		if err != nil {
			return err
		}
		c, err := a.store.CustomerByID(ctx, r.CustomerID)
		if err != nil {
			return err
		}
		if err := a.sendExpired(ctx, c, r.ID); err != nil {
			log.Printf("tell customer about expired quote %d: %v", q.ID, err)
		}
	}
	return nil
}

// handleQuoteCallback handles a Customer's Quote and checkout buttons:
// q:buy:<quote>, q:cancel:<quote>, q:pay:<quote>:<currency>, q:back:<quote>, q:renew:<request>.
func (a *App) handleQuoteCallback(ctx context.Context, c store.Customer, data string) error {
	parts := strings.Split(data, ":")
	if len(parts) < 3 || len(parts) > 4 {
		return nil
	}
	id, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return nil
	}
	lang := i18n.Lang(c.Language)
	gone := func() error { return a.sender.SendMessage(ctx, c.ChatID, i18n.T(lang, i18n.QuoteGone), nil) }

	switch parts[1] {
	case "renew":
		return a.renewQuote(ctx, c, id, gone)
	case "back":
		return a.leaveCheckout(ctx, c)
	}

	q, err := a.store.GetQuote(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return gone()
	}
	if err != nil {
		return err
	}
	r, err := a.store.GetRequest(ctx, q.RequestID)
	if err != nil {
		return err
	}
	if r.CustomerID != c.ID {
		return gone() // someone else's Quote
	}

	// A Quote whose time is up counts as expired even if the timer has not run yet.
	if q.Status == store.QuoteActive && !a.now().Before(q.ExpiresAt) {
		if _, err := a.store.ExpireQuote(ctx, q.ID); err != nil {
			return err
		}
		q.Status, r.Status = store.QuoteExpired, store.StatusExpired
	}
	if q.Status != store.QuoteActive {
		if r.Status == store.StatusExpired {
			return a.sendExpired(ctx, c, r.ID)
		}
		return gone()
	}

	switch parts[1] {
	case "buy":
		return a.startCheckout(ctx, c, q)
	case "pay":
		if len(parts) != 4 {
			return nil
		}
		return a.choosePaymentMethod(ctx, c, q, parts[3], gone)
	case "cancel":
		ok, err := a.store.CancelQuote(ctx, q.ID)
		if err != nil {
			return err
		}
		if !ok {
			return gone()
		}
		for opID := range a.operators {
			if err := a.say(ctx, opID, fmt.Sprintf("Клиент отменил заявку №%d.", r.ID)); err != nil {
				log.Printf("tell operator %d about cancelled request %d: %v", opID, r.ID, err)
			}
		}
		return a.sendf(ctx, c, i18n.QuoteCancelled, r.ID)
	}
	return nil
}

// renewQuote gives a Customer a fresh Quote for an expired one, at today's rates.
func (a *App) renewQuote(ctx context.Context, c store.Customer, requestID int64, gone func() error) error {
	r, err := a.store.GetRequest(ctx, requestID)
	if errors.Is(err, store.ErrNotFound) {
		return gone()
	}
	if err != nil {
		return err
	}
	if r.CustomerID != c.ID || r.Status != store.StatusExpired {
		return gone()
	}

	q, err := a.issueQuote(ctx, r)
	switch {
	case errors.Is(err, errRates):
		log.Printf("renew quote for request %d: %v", r.ID, err)
		return a.send(ctx, c, i18n.RatesUnavailable, nil)
	case errors.Is(err, store.ErrConflict):
		return gone()
	case err != nil:
		return err
	}
	return a.sendQuote(ctx, c, q)
}
