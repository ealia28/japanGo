package app_test

import (
	"context"
	"errors"
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/go-telegram/bot/models"

	"japango/internal/app"
	"japango/internal/i18n"
	"japango/internal/pricing"
	"japango/internal/rates"
	"japango/internal/store"
	"japango/internal/testdb"
)

// fakeTelegram records what the application sends back.
type fakeTelegram struct {
	failFor  int64 // sending to this chat fails, to test unreachable recipients
	mu       sync.Mutex
	sent     []sentMessage
	photos   []sentPhoto
	answered []string
}

type sentPhoto struct {
	ChatID  int64
	URL     string
	Caption string
}

func (f *fakeTelegram) SendPhoto(_ context.Context, chatID int64, url, caption string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.photos = append(f.photos, sentPhoto{chatID, url, caption})
	return nil
}

type sentMessage struct {
	ChatID   int64
	Text     string
	Keyboard app.Keyboard
}

func (f *fakeTelegram) SendMessage(_ context.Context, chatID int64, text string, kb app.Keyboard) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if chatID == f.failFor {
		return errors.New("chat not reachable")
	}
	f.sent = append(f.sent, sentMessage{chatID, text, kb})
	return nil
}

func (f *fakeTelegram) AnswerCallback(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answered = append(f.answered, id)
	return nil
}

// sentTo lists the messages sent to one chat, oldest first.
func (f *fakeTelegram) sentTo(chatID int64) []sentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []sentMessage
	for _, m := range f.sent {
		if m.ChatID == chatID {
			out = append(out, m)
		}
	}
	return out
}

func (f *fakeTelegram) lastTo(t *testing.T, chatID int64) sentMessage {
	t.Helper()
	msgs := f.sentTo(chatID)
	if len(msgs) == 0 {
		t.Fatalf("nothing was sent to %d", chatID)
	}
	return msgs[len(msgs)-1]
}

// harness drives the whole application through Telegram updates against a real database.
type harness struct {
	t      *testing.T
	app    *app.App
	tg     *fakeTelegram
	reader *fakeReader
	rates  *fakeRates
	deps   app.Deps
	store  *store.Store
	now    time.Time
}

func newHarness(t *testing.T) *harness { return newHarnessWith(t, nil) }

// newHarnessWith lets a test change the pricing settings before the app is built.
func newHarnessWith(t *testing.T, tune func(*pricing.Settings)) *harness {
	pool := testdb.New(t)
	h := &harness{
		t:      t,
		tg:     &fakeTelegram{},
		reader: &fakeReader{results: map[string]readResult{}},
		rates: &fakeRates{r: rates.Rates{
			"USDT": big.NewRat(66, 10000), // 0.0066 per JPY
			"RUB":  big.NewRat(55, 100),   // 0.55
			"CNY":  big.NewRat(48, 1000),  // 0.048
		}},
		store: store.New(pool),
		now:   time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC),
	}
	settings := pricing.Settings{
		ServiceFeeJPY: 1000,
		TransitFeeJPY: 1000,
		Currencies:    []string{"USDT", "RUB", "CNY"},
		Validity:      24 * time.Hour,
	}
	if tune != nil {
		tune(&settings)
	}
	h.deps = app.Deps{
		Store:       h.store,
		Sender:      h.tg,
		Reader:      h.reader,
		Rates:       h.rates,
		Pricing:     settings,
		Now:         func() time.Time { return h.now },
		OperatorIDs: []int64{operatorID},
	}
	h.app = app.New(h.deps)
	return h
}

// reconfigure restarts the application with changed pricing settings on the same database,
// the way a configuration change takes effect after a restart.
func (h *harness) reconfigure(tune func(*pricing.Settings)) {
	tune(&h.deps.Pricing)
	h.app = app.New(h.deps)
}

// fakeRates stands in for the public rate source.
type fakeRates struct {
	mu  sync.Mutex
	r   rates.Rates
	err error
}

func (f *fakeRates) Rates(context.Context) (rates.Rates, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := rates.Rates{}
	for k, v := range f.r {
		out[k] = new(big.Rat).Set(v)
	}
	return out, nil
}

func (f *fakeRates) set(cur string, r *big.Rat) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.r[cur] = r
}

var ctxBackground = context.Background()

const (
	userID     = 4242
	operatorID = 5001
)

func (h *harness) say(text string) { h.t.Helper(); h.sayAs(userID, text) }

func (h *harness) press(data string) { h.t.Helper(); h.pressAs(userID, data) }

func (h *harness) sayAs(id int64, text string) {
	h.t.Helper()
	err := h.app.Handle(context.Background(), &models.Update{Message: &models.Message{
		From: &models.User{ID: id},
		Chat: models.Chat{ID: id, Type: models.ChatTypePrivate},
		Text: text,
	}})
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) pressAs(id int64, data string) {
	h.t.Helper()
	err := h.app.Handle(context.Background(), &models.Update{CallbackQuery: &models.CallbackQuery{
		ID:   "cb-" + data,
		From: models.User{ID: id},
		Data: data,
	}})
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) customer() store.Customer {
	h.t.Helper()
	c, err := h.store.Upsert(context.Background(), userID, userID)
	if err != nil {
		h.t.Fatal(err)
	}
	return c
}

func (h *harness) expectLast(lang i18n.Lang, key i18n.Key) sentMessage {
	h.t.Helper()
	got := h.tg.lastTo(h.t, userID)
	if want := i18n.T(lang, key); got.Text != want {
		h.t.Fatalf("last message = %q, want %q", got.Text, want)
	}
	return got
}

func TestOnboardingInRussian(t *testing.T) {
	h := newHarness(t)

	h.say("/start")
	got := h.expectLast(i18n.RU, i18n.ChooseLanguage)
	if len(got.Keyboard) != 1 || len(got.Keyboard[0]) != 2 {
		t.Fatalf("expected one row with two language buttons, got %+v", got.Keyboard)
	}

	h.press("lang:ru")
	terms := h.expectLast(i18n.RU, i18n.Terms)
	if terms.Keyboard[0][0].Text != i18n.T(i18n.RU, i18n.AcceptTerms) {
		t.Fatalf("accept button = %q", terms.Keyboard[0][0].Text)
	}

	// Typing instead of pressing Accept must not move on.
	h.say("хочу заказать")
	h.expectLast(i18n.RU, i18n.Terms)
	if c := h.customer(); c.TermsAcceptedAt != nil || c.Step != store.StepTerms {
		t.Fatalf("Terms accepted without pressing the button: %+v", c)
	}

	// Accepting the Terms ends onboarding: no personal details are asked yet.
	h.press("terms:accept")
	h.expectLast(i18n.RU, i18n.Ready)

	c := h.customer()
	switch {
	case c.Language != "ru", c.Step != store.StepReady:
		t.Errorf("language/step = %q/%q", c.Language, c.Step)
	case c.FullName != "" || c.Phone != "":
		t.Errorf("personal details were collected during onboarding: %q / %q", c.FullName, c.Phone)
	case c.TermsVersion != i18n.TermsVersion:
		t.Errorf("terms version = %q", c.TermsVersion)
	case c.TermsAcceptedAt == nil || !c.TermsAcceptedAt.Equal(h.now):
		t.Errorf("terms accepted at = %v, want %v", c.TermsAcceptedAt, h.now)
	}
}

func TestOnboardingInEnglish(t *testing.T) {
	h := newHarness(t)

	h.say("/start")
	h.press("lang:en")
	h.expectLast(i18n.EN, i18n.Terms)
	h.press("terms:accept")
	h.expectLast(i18n.EN, i18n.Ready)

	if got := h.customer().Language; got != "en" {
		t.Fatalf("language = %q", got)
	}
}

func TestReturningCustomerIsNotAskedAgain(t *testing.T) {
	h := newHarness(t)
	h.say("/start")
	h.press("lang:ru")
	h.press("terms:accept")
	before := h.customer()

	h.now = h.now.Add(24 * time.Hour)
	h.say("/start")
	h.expectLast(i18n.RU, i18n.WelcomeBack)

	after := h.customer()
	if after.TermsAcceptedAt == nil || !after.TermsAcceptedAt.Equal(*before.TermsAcceptedAt) {
		t.Fatal("Terms acceptance time changed for a returning Customer")
	}
}

func TestInterruptedOnboardingResumesWhereItStopped(t *testing.T) {
	h := newHarness(t)
	h.say("/start")
	h.press("lang:en")

	h.say("/start")
	h.expectLast(i18n.EN, i18n.Terms)
}

func TestStaleButtonsDoNothing(t *testing.T) {
	h := newHarness(t)
	h.say("/start")

	// Accept Terms before a language was chosen.
	h.press("terms:accept")
	if c := h.customer(); c.Step != store.StepLanguage || c.TermsAcceptedAt != nil {
		t.Fatalf("stale button changed state: %+v", c)
	}

	h.press("lang:ru")
	h.press("lang:en") // language buttons again, after choosing
	if got := h.customer().Language; got != "ru" {
		t.Fatalf("language changed by a stale button: %q", got)
	}
	if len(h.tg.answered) != 3 {
		t.Fatalf("every button press should be acknowledged, got %d", len(h.tg.answered))
	}
}

func TestGroupChatsAreIgnored(t *testing.T) {
	h := newHarness(t)
	err := h.app.Handle(context.Background(), &models.Update{Message: &models.Message{
		From: &models.User{ID: userID},
		Chat: models.Chat{ID: -100, Type: models.ChatTypeGroup},
		Text: "/start",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.tg.sent) != 0 {
		t.Fatalf("bot answered in a group: %+v", h.tg.sent)
	}
}
