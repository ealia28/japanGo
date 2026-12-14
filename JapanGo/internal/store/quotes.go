package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	QuoteActive    = "active"
	QuoteExpired   = "expired"
	QuoteCancelled = "cancelled"
)

// ErrConflict means the record was not in a state that allows the change.
var ErrConflict = errors.New("conflict")

// Quote is a price offer for a Request. Its amounts and rates never change after issue.
type Quote struct {
	ID               int64
	RequestID        int64
	Status           string
	ListingJPY       int64
	ServiceFeeJPY    int64
	TransitFeeJPY    int64
	DomesticJPY      int64
	DomesticDeferred bool
	TotalJPY         int64
	Amounts          map[string]int64  // smallest unit per payment currency
	Rates            map[string]string // rate used per currency, as text
	PaymentMethod    string            // chosen at checkout: USDT, RUB or CNY; empty until then
	CreatedAt        time.Time
	ExpiresAt        time.Time
}

const quoteColumns = `id, request_id, status, listing_jpy, service_fee_jpy, transit_fee_jpy, domestic_jpy, domestic_deferred,
	total_jpy, amounts, rates, payment_method, created_at, expires_at`

func scanQuote(row pgx.Row) (Quote, error) {
	var q Quote
	err := row.Scan(&q.ID, &q.RequestID, &q.Status, &q.ListingJPY, &q.ServiceFeeJPY, &q.TransitFeeJPY, &q.DomesticJPY, &q.DomesticDeferred,
		&q.TotalJPY, &q.Amounts, &q.Rates, &q.PaymentMethod, &q.CreatedAt, &q.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return q, ErrNotFound
	}
	return q, err
}

// IssueQuote stores a Quote and moves its Request to Quoted. The Request must be
// waiting for a Quote (status Request) or have an expired one; otherwise ErrConflict.
func (s *Store) IssueQuote(ctx context.Context, q Quote) (Quote, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return q, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `UPDATE requests SET status = $2 WHERE id = $1 AND status IN ($3, $4)`,
		q.RequestID, StatusQuoted, StatusRequest, StatusExpired)
	if err != nil {
		return q, err
	}
	if tag.RowsAffected() != 1 {
		return q, ErrConflict
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO quotes (request_id, listing_jpy, service_fee_jpy, transit_fee_jpy, domestic_jpy, domestic_deferred,
			total_jpy, amounts, rates, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, status`,
		q.RequestID, q.ListingJPY, q.ServiceFeeJPY, q.TransitFeeJPY, q.DomesticJPY, q.DomesticDeferred,
		q.TotalJPY, q.Amounts, q.Rates, q.CreatedAt, q.ExpiresAt).Scan(&q.ID, &q.Status)
	if err != nil {
		return q, err
	}
	return q, tx.Commit(ctx)
}

func (s *Store) GetQuote(ctx context.Context, id int64) (Quote, error) {
	return scanQuote(s.pool.QueryRow(ctx, `SELECT `+quoteColumns+` FROM quotes WHERE id = $1`, id))
}

// ActiveQuote returns a Request's active Quote, or ErrNotFound.
func (s *Store) ActiveQuote(ctx context.Context, requestID int64) (Quote, error) {
	return scanQuote(s.pool.QueryRow(ctx, `SELECT `+quoteColumns+` FROM quotes WHERE request_id = $1 AND status = $2`, requestID, QuoteActive))
}

// DueQuotes lists active Quotes whose time is up at now.
func (s *Store) DueQuotes(ctx context.Context, now time.Time) ([]Quote, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+quoteColumns+` FROM quotes WHERE status = $1 AND expires_at <= $2 ORDER BY id`, QuoteActive, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Quote
	for rows.Next() {
		q, err := scanQuote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// ExpireQuote ends an active Quote whose time is up and marks its Request Expired.
// It reports false when the Quote was no longer active.
func (s *Store) ExpireQuote(ctx context.Context, quoteID int64) (bool, error) {
	return s.endQuote(ctx, quoteID, QuoteExpired, StatusExpired)
}

// CancelQuote ends an active Quote at the Customer's request and cancels its Request.
func (s *Store) CancelQuote(ctx context.Context, quoteID int64) (bool, error) {
	return s.endQuote(ctx, quoteID, QuoteCancelled, StatusCancelled)
}

func (s *Store) endQuote(ctx context.Context, quoteID int64, quoteStatus, requestStatus string) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var requestID int64
	err = tx.QueryRow(ctx, `UPDATE quotes SET status = $2 WHERE id = $1 AND status = $3 RETURNING request_id`,
		quoteID, quoteStatus, QuoteActive).Scan(&requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE requests SET status = $2 WHERE id = $1`, requestID, requestStatus); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// SetPaymentMethod records the currency the Customer chose for an active Quote. It reports
// false when the Quote is no longer active. Choosing again simply replaces the choice.
func (s *Store) SetPaymentMethod(ctx context.Context, quoteID int64, method string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE quotes SET payment_method = $2 WHERE id = $1 AND status = $3`, quoteID, method, QuoteActive)
	return tag.RowsAffected() == 1, err
}
