package app_test

import (
	"math/big"
	"strings"
	"testing"
	"time"

	"japango/internal/i18n"
	"japango/internal/pricing"
	"japango/internal/store"
)

func (h *harness) methodButtons() []string {
	h.t.Helper()
	var labels []string
	for _, row := range h.tg.lastTo(h.t, userID).Keyboard {
		for _, b := range row {
			labels = append(labels, b.Text)
		}
	}
	return labels
}

func (h *harness) quote(id int64) store.Quote {
	h.t.Helper()
	q, err := h.store.GetQuote(ctxBackground, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return q
}

func TestPersonalDetailsAreNotAskedUntilTheCustomerPressesBuy(t *testing.T) {
	h := quoted(t, "ru")
	if c := h.customer(); c.FullName != "" || c.Phone != "" {
		t.Fatalf("details collected before Buy: %+v", c)
	}
	for _, m := range h.tg.sentTo(userID) {
		if m.Text == i18n.T(i18n.RU, i18n.AskName) || m.Text == i18n.T(i18n.RU, i18n.AskPhone) {
			t.Fatalf("the Customer was asked for details before Buy: %q", m.Text)
		}
	}
}

func TestTheFirstBuyAsksForNameThenPhoneThenOffersPaymentMethods(t *testing.T) {
	h := quoted(t, "ru")

	h.custPress("Купить")
	h.expectLast(i18n.RU, i18n.AskName)
	if c := h.customer(); c.Step != store.StepName || c.PendingQuoteID != 1 {
		t.Fatalf("customer = %+v", c)
	}

	h.say("Иван   Петров")
	h.expectLast(i18n.RU, i18n.AskPhone)
	if h.customer().FullName != "Иван Петров" {
		t.Fatalf("name = %q", h.customer().FullName)
	}

	h.say("+7 (900) 123-45-67")
	msg := h.tg.lastTo(t, userID)
	if want := strings.Replace(i18n.T(i18n.RU, i18n.ChooseMethod), "%s", "6,880", 1); msg.Text != want {
		t.Fatalf("got %q, want %q", msg.Text, want)
	}
	want := []string{
		"USDT (сеть TRON, TRC-20) — 45.41",
		"Рубли: QR, карта или телефон — 3,784.00",
		"Юани: Alipay — 330.24",
	}
	if got := h.methodButtons(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("methods = %v, want %v", got, want)
	}

	c := h.customer()
	if c.Step != store.StepReady || c.PendingQuoteID != 0 || c.Phone != "+79001234567" {
		t.Fatalf("customer after checkout details = %+v", c)
	}
}

func TestBadDetailsAreAskedAgainAndNothingIsStoredUntilTheyAreValid(t *testing.T) {
	h := quoted(t, "ru")
	h.custPress("Купить")

	for _, bad := range []string{"Иван", "И1ван Петров", "<b>Иван</b> Петров"} {
		h.say(bad)
		h.expectLast(i18n.RU, i18n.BadName)
	}
	if h.customer().FullName != "" {
		t.Fatal("an invalid name was stored")
	}

	h.say("Иван Петров")
	for _, bad := range []string{"12345", "позвоните мне", "+7 900 abc"} {
		h.say(bad)
		h.expectLast(i18n.RU, i18n.BadPhone)
	}
	if h.customer().Phone != "" {
		t.Fatal("an invalid phone was stored")
	}
}

// secondQuote gives the Customer of h another reviewed and quoted Request (№2).
func secondQuote(h *harness) {
	other := casio
	other.ItemID, other.Title, other.PriceJPY = "m93219906064", "NIKEA.P.C. スニーカー", 2200
	h.reader.results["m93219906064"] = readResult{listing: other}
	h.say("https://jp.mercari.com/item/m93219906064")
	reviewWithShipping800(h)
	h.opPress("💬 Выставить расчёт")
}

func TestLaterPurchasesReuseTheStoredDetails(t *testing.T) {
	h := quoted(t, "ru")
	h.custPress("Купить")
	h.say("Иван Петров")
	h.say("+79001234567")

	secondQuote(h)
	h.custPress("Купить")

	msg := h.tg.lastTo(t, userID)
	if !contains(msg.Text, "К оплате ¥5,000") { // 2,200 + 1,000 fee + 1,000 transit + 800 shipping
		t.Fatalf("second Quote total not shown: %q", msg.Text)
	}
	if msg.Text == i18n.T(i18n.RU, i18n.AskName) || msg.Text == i18n.T(i18n.RU, i18n.AskPhone) {
		t.Fatal("the Customer was asked for their details a second time")
	}
	if len(msg.Keyboard) != 3 {
		t.Fatalf("expected the payment methods, got %+v", msg.Keyboard)
	}
	if c := h.customer(); c.Step != store.StepReady {
		t.Fatalf("step = %q", c.Step)
	}
}

func TestOnlyEnabledPaymentMethodsAreOffered(t *testing.T) {
	h := newHarnessWith(t, func(s *pricing.Settings) { s.Currencies = []string{"RUB", "USDT"} })
	onboardedOn(h, "ru")
	h.reader.results["m94751400796"] = readResult{listing: casio}
	h.say("https://jp.mercari.com/item/m94751400796")
	reviewWithShipping800(h)
	h.opPress("💬 Выставить расчёт")
	h.custPress("Купить")
	h.say("Иван Петров")
	h.say("+79001234567")

	got := h.methodButtons()
	if len(got) != 2 || !strings.HasPrefix(got[0], "USDT") || !strings.HasPrefix(got[1], "Рубли") {
		t.Fatalf("methods = %v", got)
	}

	// A hand-made button for the disabled currency does nothing.
	h.press("q:pay:1:CNY")
	h.expectLast(i18n.RU, i18n.QuoteGone)
	if h.quote(1).PaymentMethod != "" {
		t.Fatal("a disabled currency was accepted")
	}
}

func TestACurrencyDisabledAfterTheQuoteWasIssuedIsNoLongerAccepted(t *testing.T) {
	h := quoted(t, "ru")
	h.custPress("Купить")
	h.say("Иван Петров")
	h.say("+79001234567")
	h.reconfigure(func(s *pricing.Settings) { s.Currencies = []string{"RUB"} })

	h.press("q:pay:1:CNY")
	h.expectLast(i18n.RU, i18n.QuoteGone)
	if h.quote(1).PaymentMethod != "" {
		t.Fatal("a currency that is now disabled was accepted")
	}

	h.press("q:buy:1")
	if got := h.methodButtons(); len(got) != 1 || !strings.HasPrefix(got[0], "Рубли") {
		t.Fatalf("methods = %v", got)
	}
}

func TestChoosingAMethodConfirmsTheAmountLockedInTheQuote(t *testing.T) {
	h := quoted(t, "ru")
	h.custPress("Купить")
	h.say("Иван Петров")
	h.say("+79001234567")
	h.rates.set("RUB", big.NewRat(70, 100)) // the market moves after the Quote

	h.custPress("Рубли")

	msg := h.tg.lastTo(t, userID)
	if !contains(msg.Text, "Способ оплаты: Рубли: QR, карта или телефон") || !contains(msg.Text, "К оплате: 3,784.00 RUB") {
		t.Fatalf("confirmation = %q", msg.Text)
	}
	if h.quote(1).PaymentMethod != "RUB" {
		t.Fatalf("payment method = %q", h.quote(1).PaymentMethod)
	}
}

func TestTheMethodCanBeChangedBeforePaying(t *testing.T) {
	h := quoted(t, "ru")
	h.custPress("Купить")
	h.say("Иван Петров")
	h.say("+79001234567")
	h.custPress("Рубли")

	h.custPress("Изменить способ")
	if len(h.tg.lastTo(t, userID).Keyboard) != 3 {
		t.Fatalf("methods were not offered again: %+v", h.tg.lastTo(t, userID))
	}
	h.custPress("USDT")

	if h.quote(1).PaymentMethod != "USDT" {
		t.Fatalf("payment method = %q", h.quote(1).PaymentMethod)
	}
	if got := h.tg.lastTo(t, userID).Text; !contains(got, "К оплате: 45.41 USDT") {
		t.Fatalf("confirmation = %q", got)
	}
}

func TestPressingBuyRepeatedlyCreatesNothingExtra(t *testing.T) {
	h := quoted(t, "ru")
	before := len(h.requests())

	h.press("q:buy:1")
	h.press("q:buy:1")
	h.expectLast(i18n.RU, i18n.AskName)
	if c := h.customer(); c.Step != store.StepName || c.PendingQuoteID != 1 {
		t.Fatalf("customer = %+v", c)
	}

	h.say("Иван Петров")
	h.say("+79001234567")
	h.press("q:buy:1")
	h.press("q:buy:1")

	if len(h.requests()) != before {
		t.Fatal("Buy created a Request")
	}
	if q := h.activeQuote(1); q.PaymentMethod != "" || q.Status != store.QuoteActive {
		t.Fatalf("quote = %+v", q)
	}
	if h.customer().FullName != "Иван Петров" {
		t.Fatal("details were lost")
	}
}

func TestStartDuringCheckoutRepeatsTheQuestion(t *testing.T) {
	h := quoted(t, "ru")
	h.custPress("Купить")
	h.say("Иван Петров")

	h.say("/start")

	h.expectLast(i18n.RU, i18n.AskPhone)
}

func TestLeavingCheckoutKeepsTheQuoteValid(t *testing.T) {
	h := quoted(t, "ru")
	h.custPress("Купить")
	h.say("Иван")
	h.custPress("Отмена")

	msg := h.tg.lastTo(t, userID).Text
	if !contains(msg, "Оформление отменено") || !contains(msg, "21.09.2026 12:00 UTC") {
		t.Fatalf("message = %q", msg)
	}
	if c := h.customer(); c.Step != store.StepReady || c.PendingQuoteID != 0 {
		t.Fatalf("customer = %+v", c)
	}
	if h.activeQuote(1).Status != store.QuoteActive {
		t.Fatal("leaving checkout ended the Quote")
	}

	// Ordinary messages work again, and Buy resumes the checkout.
	h.say("привет")
	h.expectLast(i18n.RU, i18n.Ready)
	h.custPress("Купить")
	h.expectLast(i18n.RU, i18n.AskName)
}

func TestAStaleBackButtonDoesNothing(t *testing.T) {
	h := quoted(t, "ru")
	before := len(h.tg.sentTo(userID))

	h.press("q:back:1")

	if got := len(h.tg.sentTo(userID)); got != before {
		t.Fatalf("a stale Back button produced %d new messages", got-before)
	}
}

func TestAQuoteThatExpiresWhileTheCustomerTypesIsNotPaidAgainstTheOldRate(t *testing.T) {
	h := quoted(t, "ru")
	h.custPress("Купить")
	h.say("Иван Петров")
	h.now = h.now.Add(25 * time.Hour)

	h.say("+79001234567")

	msg := h.tg.lastTo(t, userID)
	if !hasButton(msg, "Новый расчёт") {
		t.Fatalf("expected the expired message, got %+v", msg)
	}
	if r := h.request(1); r.Status != store.StatusExpired {
		t.Fatalf("request status = %q", r.Status)
	}
	if h.customer().Phone != "+79001234567" {
		t.Fatal("the details were not kept for the next attempt")
	}
	// Renewing brings the methods straight up without asking again.
	h.custPress("Новый расчёт")
	h.custPress("Купить")
	if len(h.tg.lastTo(t, userID).Keyboard) != 3 {
		t.Fatalf("expected the payment methods, got %+v", h.tg.lastTo(t, userID))
	}
}

func TestBuyOnAnExpiredOrCancelledQuoteExplainsWhy(t *testing.T) {
	h := quoted(t, "ru")
	h.now = h.now.Add(25 * time.Hour)
	h.custPress("Купить")
	if !hasButton(h.tg.lastTo(t, userID), "Новый расчёт") {
		t.Fatal("no way to get a new Quote after expiry")
	}

	h2 := quoted(t, "ru")
	h2.custPress("Отменить")
	h2.press("q:buy:1")
	h2.expectLast(i18n.RU, i18n.QuoteGone)
	if h2.customer().Step != store.StepReady {
		t.Fatal("checkout started on a cancelled Quote")
	}
}

func TestNobodyElseCanChoosePaymentOnSomeonesQuote(t *testing.T) {
	h := quoted(t, "ru")
	h.custPress("Купить")
	h.say("Иван Петров")
	h.say("+79001234567")
	const stranger = 9999
	h.sayAs(stranger, "/start")
	h.pressAs(stranger, "lang:ru")
	h.pressAs(stranger, "terms:accept")

	h.pressAs(stranger, "q:pay:1:RUB")

	if got := h.tg.lastTo(t, stranger).Text; got != i18n.T(i18n.RU, i18n.QuoteGone) {
		t.Fatalf("stranger got %q", got)
	}
	if h.quote(1).PaymentMethod != "" {
		t.Fatal("a stranger chose the payment method")
	}
}

func TestCheckoutSpeaksEnglishToEnglishSpeakers(t *testing.T) {
	h := quoted(t, "en")
	h.custPress("Buy")
	h.expectLast(i18n.EN, i18n.AskName)
	h.say("John Smith")
	h.expectLast(i18n.EN, i18n.AskPhone)
	h.say("+31 6 12345678")

	got := h.methodButtons()
	if len(got) != 3 || got[0] != "USDT (TRON network, TRC-20) — 45.41" || !strings.HasPrefix(got[2], "Yuan: Alipay") {
		t.Fatalf("methods = %v", got)
	}
	h.custPress("Yuan")
	if msg := h.tg.lastTo(t, userID).Text; !contains(msg, "Amount due: 330.24 CNY") {
		t.Fatalf("confirmation = %q", msg)
	}
}
