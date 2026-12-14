package app

import (
	"context"
	"fmt"
	"strings"

	"japango/internal/i18n"
	"japango/internal/store"
)

// Checkout starts when a Customer presses Buy on a valid Quote. Their full name and phone
// are asked here, once, and never earlier; then they choose how to pay.

// startCheckout asks for whatever personal details are missing, or goes straight to the
// payment methods. Pressing Buy again simply picks up where the Customer is.
func (a *App) startCheckout(ctx context.Context, c store.Customer, q store.Quote) error {
	switch {
	case c.FullName == "":
		c.Step = store.StepName
	case c.Phone == "":
		c.Step = store.StepPhone
	default:
		return a.showMethods(ctx, c, q)
	}
	c.PendingQuoteID = q.ID
	if err := a.store.Save(ctx, c); err != nil {
		return err
	}
	return a.askDetail(ctx, c)
}

// askDetail asks for the detail the Customer's step is waiting on, with a way out.
func (a *App) askDetail(ctx context.Context, c store.Customer) error {
	key := i18n.AskName
	if c.Step == store.StepPhone {
		key = i18n.AskPhone
	}
	lang := i18n.Lang(c.Language)
	return a.sender.SendMessage(ctx, c.ChatID, i18n.T(lang, key), Keyboard{{
		{Text: i18n.T(lang, i18n.BtnBack), Data: fmt.Sprintf("q:back:%d", c.PendingQuoteID)},
	}})
}

// checkoutInput handles the Customer's text answer to a name or phone question.
func (a *App) checkoutInput(ctx context.Context, c store.Customer, text string) error {
	if c.Step == store.StepName {
		name, ok := normalizeName(text)
		if !ok {
			return a.send(ctx, c, i18n.BadName, nil)
		}
		c.FullName = name
		if c.Phone == "" {
			c.Step = store.StepPhone
			if err := a.store.Save(ctx, c); err != nil {
				return err
			}
			return a.askDetail(ctx, c)
		}
	} else {
		phone, ok := normalizePhone(text)
		if !ok {
			return a.send(ctx, c, i18n.BadPhone, nil)
		}
		c.Phone = phone
	}

	// Both details are in: go back to normal and carry on with the purchase.
	quoteID := c.PendingQuoteID
	c.Step, c.PendingQuoteID = store.StepReady, 0
	if err := a.store.Save(ctx, c); err != nil {
		return err
	}
	q, err := a.store.GetQuote(ctx, quoteID)
	if err != nil {
		return a.send(ctx, c, i18n.QuoteGone, nil)
	}
	return a.continueCheckout(ctx, c, q)
}

// continueCheckout shows the payment methods, unless the Quote ran out while the Customer
// was typing.
func (a *App) continueCheckout(ctx context.Context, c store.Customer, q store.Quote) error {
	r, err := a.store.GetRequest(ctx, q.RequestID)
	if err != nil {
		return err
	}
	if q.Status == store.QuoteActive && !a.now().Before(q.ExpiresAt) {
		if _, err := a.store.ExpireQuote(ctx, q.ID); err != nil {
			return err
		}
		q.Status, r.Status = store.QuoteExpired, store.StatusExpired
	}
	switch {
	case q.Status == store.QuoteActive:
		return a.showMethods(ctx, c, q)
	case r.Status == store.StatusExpired:
		return a.sendExpired(ctx, c, r.ID)
	default:
		return a.send(ctx, c, i18n.QuoteGone, nil)
	}
}

// showMethods lists the enabled payment methods, each with its amount from the Quote.
func (a *App) showMethods(ctx context.Context, c store.Customer, q store.Quote) error {
	lang := i18n.Lang(c.Language)
	var kb Keyboard
	for _, cur := range currencyOrder {
		if !a.currencyEnabled(cur) {
			continue
		}
		minor, ok := q.Amounts[cur]
		if !ok {
			continue
		}
		kb = append(kb, []Button{{
			Text: fmt.Sprintf("%s — %s", methodLabel(lang, cur), formatMinor(minor)),
			Data: fmt.Sprintf("q:pay:%d:%s", q.ID, cur),
		}})
	}
	text := fmt.Sprintf(i18n.T(lang, i18n.ChooseMethod), formatYen(q.TotalJPY))
	return a.sender.SendMessage(ctx, c.ChatID, text, kb)
}

// choosePaymentMethod records the Customer's choice and confirms the amount in that currency.
func (a *App) choosePaymentMethod(ctx context.Context, c store.Customer, q store.Quote, currency string, gone func() error) error {
	minor, ok := q.Amounts[currency]
	if !ok || !a.currencyEnabled(currency) {
		return gone()
	}
	applied, err := a.store.SetPaymentMethod(ctx, q.ID, currency)
	if err != nil {
		return err
	}
	if !applied {
		return gone()
	}

	lang := i18n.Lang(c.Language)
	text := fmt.Sprintf(i18n.T(lang, i18n.MethodChosen), methodLabel(lang, currency), fmt.Sprintf("%s %s", formatMinor(minor), currency))
	return a.sender.SendMessage(ctx, c.ChatID, text, Keyboard{{
		{Text: i18n.T(lang, i18n.BtnChangeMethod), Data: fmt.Sprintf("q:buy:%d", q.ID)},
	}})
}

// leaveCheckout drops a half-finished checkout. The Quote stays valid until it expires.
func (a *App) leaveCheckout(ctx context.Context, c store.Customer) error {
	if c.Step != store.StepName && c.Step != store.StepPhone {
		return nil // a stale button
	}
	quoteID := c.PendingQuoteID
	c.Step, c.PendingQuoteID = store.StepReady, 0
	if err := a.store.Save(ctx, c); err != nil {
		return err
	}
	q, err := a.store.GetQuote(ctx, quoteID)
	if err != nil {
		return a.send(ctx, c, i18n.Ready, nil)
	}
	lang := i18n.Lang(c.Language)
	text := fmt.Sprintf(i18n.T(lang, i18n.CheckoutLeft), q.RequestID, q.ExpiresAt.UTC().Format("02.01.2006 15:04"))
	return a.sender.SendMessage(ctx, c.ChatID, text, nil)
}

func (a *App) currencyEnabled(cur string) bool {
	for _, c := range a.price.Currencies {
		if strings.EqualFold(c, cur) {
			return true
		}
	}
	return false
}

func methodLabel(lang i18n.Lang, cur string) string {
	switch cur {
	case "USDT":
		return i18n.T(lang, i18n.MethodUSDT)
	case "RUB":
		return i18n.T(lang, i18n.MethodRUB)
	default:
		return i18n.T(lang, i18n.MethodCNY)
	}
}
