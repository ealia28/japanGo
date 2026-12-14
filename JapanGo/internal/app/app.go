// Package app is the Telegram-facing application: it turns incoming updates
// into Customer state changes and outgoing messages.
package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot/models"

	"japango/internal/i18n"
	"japango/internal/marketplace"
	"japango/internal/pricing"
	"japango/internal/rates"
	"japango/internal/store"
)

type Button struct {
	Text string
	Data string
}

type Keyboard [][]Button

// Sender is everything the application needs from Telegram to talk back.
type Sender interface {
	SendMessage(ctx context.Context, chatID int64, text string, keyboard Keyboard) error
	AnswerCallback(ctx context.Context, callbackID string) error
	SendPhoto(ctx context.Context, chatID int64, photoURL, caption string) error
}

type App struct {
	store  *store.Store
	sender Sender
	reader marketplace.Reader
	rates  rates.Source
	price  pricing.Settings
	now    func() time.Time
	locks  sync.Map // telegram ID -> *sync.Mutex, so one Customer's updates run in order

	operators map[int64]bool
	opMu      sync.Mutex
	opInput   map[int64]opInput // an Operator's pending text answer, by Telegram ID
}

// Deps is everything the application needs from outside.
type Deps struct {
	Store       *store.Store
	Sender      Sender
	Reader      marketplace.Reader
	Rates       rates.Source
	Pricing     pricing.Settings
	Now         func() time.Time
	OperatorIDs []int64 // Telegram IDs allowed to use Operator actions
}

func New(d Deps) *App {
	ops := make(map[int64]bool, len(d.OperatorIDs))
	for _, id := range d.OperatorIDs {
		ops[id] = true
	}
	return &App{store: d.Store, sender: d.Sender, reader: d.Reader, rates: d.Rates, price: d.Pricing,
		now: d.Now, operators: ops, opInput: map[int64]opInput{}}
}

// Handle processes one Telegram update.
func (a *App) Handle(ctx context.Context, u *models.Update) error {
	switch {
	case u.CallbackQuery != nil:
		return a.handleCallback(ctx, u.CallbackQuery)
	case u.Message != nil && u.Message.From != nil && u.Message.Chat.Type == models.ChatTypePrivate:
		return a.handleMessage(ctx, u.Message)
	}
	return nil
}

func (a *App) lock(telegramID int64) (unlock func()) {
	m, _ := a.locks.LoadOrStore(telegramID, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (a *App) handleMessage(ctx context.Context, m *models.Message) error {
	defer a.lock(m.From.ID)()

	if a.operators[m.From.ID] {
		if handled, err := a.handleOperatorMessage(ctx, m.From.ID, strings.TrimSpace(m.Text)); handled || err != nil {
			return err
		}
	}

	c, err := a.store.Upsert(ctx, m.From.ID, m.Chat.ID)
	if err != nil {
		return fmt.Errorf("load customer: %w", err)
	}
	text := strings.TrimSpace(m.Text)

	if strings.HasPrefix(text, "/start") {
		if c.Step == store.StepReady {
			return a.send(ctx, c, i18n.WelcomeBack, nil)
		}
		return a.prompt(ctx, c)
	}

	switch c.Step {
	case store.StepReady:
		return a.handleLink(ctx, c, text)
	case store.StepName, store.StepPhone:
		return a.checkoutInput(ctx, c, text)
	}
	// Language and Terms wait for a button press.
	return a.prompt(ctx, c)
}

func (a *App) handleCallback(ctx context.Context, q *models.CallbackQuery) error {
	defer a.lock(q.From.ID)()

	if strings.HasPrefix(q.Data, "op:") {
		if err := a.sender.AnswerCallback(ctx, q.ID); err != nil {
			return err
		}
		if !a.operators[q.From.ID] {
			return nil // Operator buttons do nothing for anyone else
		}
		return a.handleOperatorCallback(ctx, q.From.ID, q.Data)
	}

	// The bot serves private chats only, where the chat ID equals the user ID.
	c, err := a.store.Upsert(ctx, q.From.ID, q.From.ID)
	if err != nil {
		return fmt.Errorf("load customer: %w", err)
	}
	if err := a.sender.AnswerCallback(ctx, q.ID); err != nil {
		return err
	}

	if strings.HasPrefix(q.Data, "q:") {
		return a.handleQuoteCallback(ctx, c, q.Data)
	}

	switch {
	case c.Step == store.StepLanguage && (q.Data == "lang:ru" || q.Data == "lang:en"):
		c.Language = strings.TrimPrefix(q.Data, "lang:")
		c.Step = store.StepTerms
		if err := a.store.Save(ctx, c); err != nil {
			return err
		}
		return a.prompt(ctx, c)
	case c.Step == store.StepTerms && q.Data == "terms:accept":
		now := a.now()
		c.TermsVersion, c.TermsAcceptedAt = i18n.TermsVersion, &now
		c.Step = store.StepReady
		if err := a.store.Save(ctx, c); err != nil {
			return err
		}
		return a.prompt(ctx, c)
	}
	return nil // a stale button from an earlier step
}

// prompt repeats the question the Customer's current step is waiting on.
func (a *App) prompt(ctx context.Context, c store.Customer) error {
	switch c.Step {
	case store.StepLanguage:
		return a.send(ctx, c, i18n.ChooseLanguage, Keyboard{{
			{Text: "Русский", Data: "lang:ru"},
			{Text: "English", Data: "lang:en"},
		}})
	case store.StepTerms:
		return a.send(ctx, c, i18n.Terms, Keyboard{{
			{Text: i18n.T(i18n.Lang(c.Language), i18n.AcceptTerms), Data: "terms:accept"},
		}})
	case store.StepName, store.StepPhone:
		return a.askDetail(ctx, c)
	default:
		return a.send(ctx, c, i18n.Ready, nil)
	}
}

// sendf sends a message whose text has format placeholders.
func (a *App) sendf(ctx context.Context, c store.Customer, key i18n.Key, args ...any) error {
	text := fmt.Sprintf(i18n.T(i18n.Lang(c.Language), key), args...)
	return a.sender.SendMessage(ctx, c.ChatID, text, nil)
}

func (a *App) send(ctx context.Context, c store.Customer, key i18n.Key, kb Keyboard) error {
	return a.sender.SendMessage(ctx, c.ChatID, i18n.T(i18n.Lang(c.Language), key), kb)
}
