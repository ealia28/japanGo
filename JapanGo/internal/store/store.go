// Package store persists Customers.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Steps a Customer can be on. Language and Terms make up onboarding; Name and Phone
// only occur in the middle of a first checkout, so nothing personal is asked before
// the Customer decides to buy.
const (
	StepLanguage = "language"
	StepTerms    = "terms"
	StepReady    = "ready"
	StepName     = "name"
	StepPhone    = "phone"
)

type Customer struct {
	ID              int64
	TelegramID      int64
	ChatID          int64
	Language        string // "", "ru" or "en"
	Step            string
	TermsVersion    string
	TermsAcceptedAt *time.Time
	FullName        string // empty until checkout
	Phone           string // empty until checkout
	PendingQuoteID  int64  // the Quote being checked out while Step is Name or Phone, else 0
}

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const customerColumns = `id, telegram_id, chat_id, language, step, terms_version, terms_accepted_at, full_name, phone, COALESCE(pending_quote_id, 0)`

func scanCustomer(row pgx.Row) (Customer, error) {
	var c Customer
	err := row.Scan(&c.ID, &c.TelegramID, &c.ChatID, &c.Language, &c.Step, &c.TermsVersion, &c.TermsAcceptedAt, &c.FullName, &c.Phone, &c.PendingQuoteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// Upsert returns the Customer for a Telegram account, creating them on first contact.
func (s *Store) Upsert(ctx context.Context, telegramID, chatID int64) (Customer, error) {
	return scanCustomer(s.pool.QueryRow(ctx, `
		INSERT INTO customers (telegram_id, chat_id) VALUES ($1, $2)
		ON CONFLICT (telegram_id) DO UPDATE SET chat_id = EXCLUDED.chat_id
		RETURNING `+customerColumns, telegramID, chatID))
}

func (s *Store) CustomerByID(ctx context.Context, id int64) (Customer, error) {
	return scanCustomer(s.pool.QueryRow(ctx, `SELECT `+customerColumns+` FROM customers WHERE id = $1`, id))
}

// Save writes back the fields the conversation changes.
func (s *Store) Save(ctx context.Context, c Customer) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE customers SET language = $2, step = $3, terms_version = $4, terms_accepted_at = $5,
			full_name = $6, phone = $7, pending_quote_id = NULLIF($8, 0), updated_at = now()
		WHERE id = $1`,
		c.ID, c.Language, c.Step, c.TermsVersion, c.TermsAcceptedAt, c.FullName, c.Phone, c.PendingQuoteID)
	return err
}
