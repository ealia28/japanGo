package app_test

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"japango/internal/i18n"
	"japango/internal/pricing"
	"japango/internal/store"
)

// quoted returns a harness where the Operator has reviewed Request №1 (shipping paid by the
// buyer, ¥800) and issued its Quote, so the Customer has a Quote in front of them.
func quoted(t *testing.T, lang string) *harness {
	h := withRequest(t, lang)
	reviewWithShipping800(h)
	h.opPress("💬 Выставить расчёт")
	return h
}

func reviewWithShipping800(h *harness) {
	h.opPress("Состояние")
	h.opPress("Почти новый")
	h.opPress("Доставка")
	h.opPress("Платит покупатель")
	h.sayAs(operatorID, "800")
	h.opPress("Наличие")
	h.opPress("Доступен")
}

// custPress presses the Customer button whose label starts with the given text.
func (h *harness) custPress(label string) {
	h.t.Helper()
	msgs := h.tg.sentTo(userID)
	for i := len(msgs) - 1; i >= 0; i-- {
		for _, row := range msgs[i].Keyboard {
			for _, b := range row {
				if strings.HasPrefix(b.Text, label) {
					h.press(b.Data)
					return
				}
			}
		}
	}
	h.t.Fatalf("no Customer button starting with %q", label)
}

func (h *harness) activeQuote(requestID int64) store.Quote {
	h.t.Helper()
	q, err := h.store.ActiveQuote(ctxBackground, requestID)
	if err != nil {
		h.t.Fatal(err)
	}
	return q
}

func TestQuoteButtonAppearsOnlyWhenTheReviewIsComplete(t *testing.T) {
	h := withRequest(t, "ru")
	if hasButton(h.opCard(), "💬") {
		t.Fatal("Quote button shown before the review is complete")
	}
	reviewWithShipping800(h)
	if !hasButton(h.opCard(), "💬 Выставить расчёт") {
		t.Fatal("no Quote button on a reviewed Request")
	}
}

func TestOperatorIssuesAQuoteAndTheCustomerSeesTheBreakdown(t *testing.T) {
	h := quoted(t, "ru")

	msg := h.tg.lastTo(t, userID)
	for _, want := range []string{
		"Расчёт по заявке №1",
		"Лот: ¥4,080",
		"Комиссия сервиса: ¥1,000",
		"Доставка Япония → Китай: ¥1,000",
		"Доставка по Японии: ¥800",
		"Итого: ¥6,880",
		"USDT: 45.41",   // 6,880 × 0.0066 = 45.408, rounded up
		"RUB: 3,784.00", // 6,880 × 0.55
		"CNY: 330.24",   // 6,880 × 0.048
		"21.09.2026 12:00 UTC",
	} {
		if !contains(msg.Text, want) {
			t.Errorf("Quote %q does not contain %q", msg.Text, want)
		}
	}
	if !hasButton(msg, "Купить") || !hasButton(msg, "Отменить") {
		t.Errorf("Quote buttons = %+v", msg.Keyboard)
	}

	q := h.activeQuote(1)
	if q.TotalJPY != 6880 || q.Amounts["RUB"] != 378400 || q.Amounts["USDT"] != 4541 || q.Amounts["CNY"] != 33024 {
		t.Fatalf("stored quote = %+v", q)
	}
	if !q.ExpiresAt.Equal(h.now.Add(24 * time.Hour)) {
		t.Fatalf("expires at %v", q.ExpiresAt)
	}
	if r := h.request(1); r.Status != store.StatusQuoted {
		t.Fatalf("request status = %q", r.Status)
	}
	if got := h.opCard().Text; !contains(got, "Расчёт выставлен") {
		t.Fatalf("Operator card = %q", got)
	}
}

func TestTheQuoteIsInTheCustomersLanguage(t *testing.T) {
	h := quoted(t, "en")
	msg := h.tg.lastTo(t, userID)
	for _, want := range []string{"Quote for Request #1", "Service fee: ¥1,000", "Total: ¥6,880", "valid until 21.09.2026 12:00 UTC"} {
		if !contains(msg.Text, want) {
			t.Errorf("Quote %q does not contain %q", msg.Text, want)
		}
	}
	if !hasButton(msg, "Buy") || !hasButton(msg, "Cancel") {
		t.Errorf("buttons = %+v", msg.Keyboard)
	}
}

func TestShippingIncludedInThePriceAddsNothingAndSaysSo(t *testing.T) {
	h := withRequest(t, "ru")
	h.opPress("Состояние")
	h.opPress("Новый")
	h.opPress("Доставка")
	h.opPress("Включена в цену")
	h.opPress("Наличие")
	h.opPress("Доступен")
	h.opPress("💬 Выставить расчёт")

	msg := h.tg.lastTo(t, userID).Text
	if !contains(msg, "Итого: ¥6,080") || !contains(msg, "Доставка по Японии: включена в цену") {
		t.Fatalf("Quote = %q", msg)
	}
}

func TestUnknownShippingIsLeftOutAndFlaggedForTheSecondPayment(t *testing.T) {
	h := withRequest(t, "ru")
	h.opPress("Состояние")
	h.opPress("Новый")
	h.opPress("Доставка")
	h.opPress("Платит покупатель")
	h.opPress("Неизвестна")
	h.opPress("Наличие")
	h.opPress("Доступен")
	h.opPress("💬 Выставить расчёт")

	msg := h.tg.lastTo(t, userID).Text
	if !contains(msg, "Итого: ¥6,080") || !contains(msg, "добавим её ко второму платежу") {
		t.Fatalf("Quote = %q", msg)
	}
	if q := h.activeQuote(1); !q.DomesticDeferred || q.DomesticJPY != 0 {
		t.Fatalf("stored quote = %+v", q)
	}
}

func TestOnlyEnabledCurrenciesAreShown(t *testing.T) {
	h := newHarnessWith(t, func(s *pricing.Settings) { s.Currencies = []string{"RUB"} })
	h = onboardedOn(h, "ru")
	h.reader.results["m94751400796"] = readResult{listing: casio}
	h.say("https://jp.mercari.com/item/m94751400796")
	reviewWithShipping800(h)
	h.opPress("💬 Выставить расчёт")

	msg := h.tg.lastTo(t, userID).Text
	if !contains(msg, "RUB: 3,784.00") || contains(msg, "USDT:") || contains(msg, "CNY:") {
		t.Fatalf("Quote = %q", msg)
	}
}

// onboardedOn finishes onboarding on an existing harness.
func onboardedOn(h *harness, lang string) *harness {
	h.say("/start")
	h.press("lang:" + lang)
	h.press("terms:accept")
	h.tg.sent, h.tg.photos = nil, nil
	return h
}

func TestTheMarginRaisesTheAmountsButNotTheYenTotal(t *testing.T) {
	h := newHarnessWith(t, func(s *pricing.Settings) { s.MarginPercent = big.NewRat(2, 1) })
	h = onboardedOn(h, "ru")
	h.reader.results["m94751400796"] = readResult{listing: casio}
	h.say("https://jp.mercari.com/item/m94751400796")
	reviewWithShipping800(h)
	h.opPress("💬 Выставить расчёт")

	msg := h.tg.lastTo(t, userID).Text
	if !contains(msg, "Итого: ¥6,880") || !contains(msg, "RUB: 3,859.68") {
		t.Fatalf("Quote = %q", msg)
	}
}

func TestTheRateStaysLockedAfterTheMarketMoves(t *testing.T) {
	h := quoted(t, "ru")
	h.rates.set("RUB", big.NewRat(70, 100))

	if q := h.activeQuote(1); q.Amounts["RUB"] != 378400 || q.Rates["RUB"] != "0.5500000000" {
		t.Fatalf("quote changed with the market: %+v", q)
	}
	if got := h.tg.lastTo(t, userID).Text; !contains(got, "RUB: 3,784.00") {
		t.Fatalf("Quote text = %q", got)
	}
}

func TestQuoteExpiresAfterItsTimeAndTheCustomerIsToldByTheTimer(t *testing.T) {
	h := quoted(t, "ru")

	h.now = h.now.Add(24*time.Hour - time.Second)
	if err := h.app.ExpireQuotes(ctxBackground); err != nil {
		t.Fatal(err)
	}
	if r := h.request(1); r.Status != store.StatusQuoted {
		t.Fatalf("expired one second early: %q", r.Status)
	}

	h.now = h.now.Add(time.Second)
	if err := h.app.ExpireQuotes(ctxBackground); err != nil {
		t.Fatal(err)
	}
	msg := h.tg.lastTo(t, userID)
	if want := strings.Replace(i18n.T(i18n.RU, i18n.QuoteExpired), "%d", "1", 1); msg.Text != want {
		t.Fatalf("Customer got %q, want %q", msg.Text, want)
	}
	if !hasButton(msg, "Новый расчёт") {
		t.Fatalf("no renew button: %+v", msg.Keyboard)
	}
	if r := h.request(1); r.Status != store.StatusExpired {
		t.Fatalf("request status = %q", r.Status)
	}

	// The timer tells the Customer once.
	before := len(h.tg.sentTo(userID))
	h.ExpireAgain()
	if got := len(h.tg.sentTo(userID)); got != before {
		t.Fatal("Customer was told twice")
	}
}

func (h *harness) ExpireAgain() {
	h.t.Helper()
	if err := h.app.ExpireQuotes(ctxBackground); err != nil {
		h.t.Fatal(err)
	}
}

func TestBuyingAfterTheTimeIsUpCountsAsExpiredEvenBeforeTheTimerRuns(t *testing.T) {
	h := quoted(t, "ru")
	h.now = h.now.Add(25 * time.Hour)

	h.custPress("Купить")

	if got := h.tg.lastTo(t, userID); !hasButton(got, "Новый расчёт") {
		t.Fatalf("expected the expired message, got %+v", got)
	}
	if r := h.request(1); r.Status != store.StatusExpired {
		t.Fatalf("request status = %q", r.Status)
	}
}

func TestANewQuoteAfterExpiryUsesTodaysRates(t *testing.T) {
	h := quoted(t, "ru")
	oldQuote := h.activeQuote(1)
	h.now = h.now.Add(25 * time.Hour)
	h.ExpireAgain()
	h.rates.set("RUB", big.NewRat(60, 100))

	h.custPress("Новый расчёт")

	q := h.activeQuote(1)
	if q.ID == oldQuote.ID || q.Amounts["RUB"] != 412800 {
		t.Fatalf("new quote = %+v", q)
	}
	if !q.ExpiresAt.Equal(h.now.Add(24 * time.Hour)) {
		t.Fatalf("new expiry = %v", q.ExpiresAt)
	}
	if got := h.tg.lastTo(t, userID).Text; !contains(got, "RUB: 4,128.00") || !contains(got, "Итого: ¥6,880") {
		t.Fatalf("Quote = %q", got)
	}
	if old, _ := h.store.GetQuote(ctxBackground, oldQuote.ID); old.Status != store.QuoteExpired || old.Amounts["RUB"] != 378400 {
		t.Fatalf("old quote = %+v", old)
	}
	if r := h.request(1); r.Status != store.StatusQuoted {
		t.Fatalf("request status = %q", r.Status)
	}
}

func TestRenewingWhileRatesAreDownTellsTheCustomerToTryLater(t *testing.T) {
	h := quoted(t, "ru")
	h.now = h.now.Add(25 * time.Hour)
	h.ExpireAgain()
	h.rates.err = errors.New("provider down")

	h.custPress("Новый расчёт")

	h.expectLast(i18n.RU, i18n.RatesUnavailable)
	if r := h.request(1); r.Status != store.StatusExpired {
		t.Fatalf("request status = %q", r.Status)
	}
}

func TestOperatorCannotQuoteWhileRatesAreDown(t *testing.T) {
	h := withRequest(t, "ru")
	reviewWithShipping800(h)
	h.rates.err = errors.New("provider down")

	h.opPress("💬 Выставить расчёт")

	if got := h.opCard().Text; !contains(got, "Не удалось получить курсы валют") {
		t.Fatalf("Operator got %q", got)
	}
	if r := h.request(1); r.Status != store.StatusRequest {
		t.Fatalf("request status = %q", r.Status)
	}
	if _, err := h.store.ActiveQuote(ctxBackground, 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a Quote exists: %v", err)
	}
	for _, m := range h.tg.sentTo(userID) {
		if contains(m.Text, "Расчёт по заявке") {
			t.Fatal("the Customer was sent a Quote")
		}
	}
}

func TestACurrencyWithoutARateBlocksTheQuote(t *testing.T) {
	h := withRequest(t, "ru")
	reviewWithShipping800(h)
	delete(h.rates.r, "CNY")

	h.opPress("💬 Выставить расчёт")

	if r := h.request(1); r.Status != store.StatusRequest {
		t.Fatalf("request status = %q", r.Status)
	}
}

func TestQuotingTwiceIsRefused(t *testing.T) {
	h := quoted(t, "ru")
	before := len(h.tg.sentTo(userID))

	h.pressAs(operatorID, "op:quote:1")

	if got := h.opCard().Text; !contains(got, "уже обработана") {
		t.Fatalf("Operator got %q", got)
	}
	if got := len(h.tg.sentTo(userID)); got != before {
		t.Fatal("the Customer got a second Quote")
	}
}

func TestReviewEditsAreClosedOnceQuoted(t *testing.T) {
	h := quoted(t, "ru")
	h.pressAs(operatorID, "op:cond:1:bad")
	if got := h.opCard().Text; !contains(got, "уже обработана") {
		t.Fatalf("Operator got %q", got)
	}
	if h.request(1).Condition != "like_new" {
		t.Fatal("the review changed after quoting")
	}
}

func TestTheCustomerCancelsBeforePaying(t *testing.T) {
	h := quoted(t, "ru")

	h.custPress("Отменить")

	want := strings.Replace(i18n.T(i18n.RU, i18n.QuoteCancelled), "%d", "1", 1)
	if got := h.tg.lastTo(t, userID).Text; got != want {
		t.Fatalf("Customer got %q, want %q", got, want)
	}
	if r := h.request(1); r.Status != store.StatusCancelled {
		t.Fatalf("request status = %q", r.Status)
	}
	if got := h.opCard().Text; !contains(got, "Клиент отменил заявку №1") {
		t.Fatalf("Operator got %q", got)
	}

	// The old Buy button no longer works.
	h.press("q:buy:1")
	h.expectLast(i18n.RU, i18n.QuoteGone)
}

func TestNobodyElseCanUseSomeonesQuoteButtons(t *testing.T) {
	h := quoted(t, "ru")
	const stranger = 9999
	h.sayAs(stranger, "/start")
	h.pressAs(stranger, "lang:ru")
	h.pressAs(stranger, "terms:accept")

	for _, data := range []string{"q:cancel:1", "q:buy:1", "q:renew:1"} {
		h.pressAs(stranger, data)
		if got := h.tg.lastTo(t, stranger).Text; got != i18n.T(i18n.RU, i18n.QuoteGone) {
			t.Errorf("%s: stranger got %q", data, got)
		}
	}
	if r := h.request(1); r.Status != store.StatusQuoted {
		t.Fatalf("a stranger changed the Request: %q", r.Status)
	}
	if q := h.activeQuote(1); q.Status != store.QuoteActive {
		t.Fatalf("a stranger changed the Quote: %+v", q)
	}
}

func TestRenewingAQuoteThatIsNotExpiredIsRefused(t *testing.T) {
	h := quoted(t, "ru")
	before := h.activeQuote(1)

	h.press("q:renew:1")

	h.expectLast(i18n.RU, i18n.QuoteGone)
	if after := h.activeQuote(1); after.ID != before.ID {
		t.Fatal("a second Quote was issued")
	}
}

func TestARepeatedLinkWhileQuotedReturnsTheSameRequest(t *testing.T) {
	h := quoted(t, "ru")

	h.say("https://jp.mercari.com/item/m94751400796")

	want := strings.Replace(i18n.T(i18n.RU, i18n.DuplicateRequest), "%d", "1", 1)
	if got := h.tg.lastTo(t, userID).Text; got != want {
		t.Fatalf("Customer got %q, want %q", got, want)
	}
	if len(h.requests()) != 1 {
		t.Fatalf("requests = %d", len(h.requests()))
	}
}

func TestAmountsAreWholeMinorUnitsEvenForAwkwardRates(t *testing.T) {
	h := withRequest(t, "ru")
	reviewWithShipping800(h)
	h.rates.set("USDT", big.NewRat(1, 3)) // 6,880 x 1/3 = 2,293.333... USDT
	h.opPress("💬 Выставить расчёт")

	if q := h.activeQuote(1); q.Amounts["USDT"] != 229334 {
		t.Fatalf("USDT minor units = %d, want 229334 (2,293.34 rounded up)", q.Amounts["USDT"])
	}
	if got := h.tg.lastTo(t, userID).Text; !contains(got, "USDT: 2,293.34") {
		t.Fatalf("Quote = %q", got)
	}
}
