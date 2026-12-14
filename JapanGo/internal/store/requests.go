package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Request statuses. Later tickets add Quoted, Paid and the rest.
const (
	StatusRequest   = "request"   // waiting for the Operator's review and Quote
	StatusQuoted    = "quoted"    // a Quote is out and waiting for the Customer
	StatusExpired   = "expired"   // the Quote ran out; the Customer can ask for a new one
	StatusCancelled = "cancelled" // the Customer backed out before paying
	StatusRejected  = "rejected"  // the Operator turned the Request down
)

// Where Seller-to-Japan-Warehouse shipping stands.
const (
	ShippingSeller       = "seller"        // included in the price, Seller pays
	ShippingBuyerKnown   = "buyer_known"   // Buyer pays, cost known
	ShippingBuyerUnknown = "buyer_unknown" // Buyer pays, cost unknown: goes into the Shipping payment
)

const (
	AvailabilityYes = "available"
	AvailabilityNo  = "unavailable"
)

// ErrNotFound is returned when a record does not exist.
var ErrNotFound = errors.New("not found")

// Request is a Listing link a Customer submitted, with a snapshot of the Listing
// and the details an Operator added when reviewing it.
type Request struct {
	ID            int64
	CustomerID    int64
	Marketplace   string
	ItemID        string
	URL           string
	Status        string
	Title         string
	PriceJPY      *int64 // nil when the page could not be read
	PhotoURL      string
	ReadingFailed bool

	Condition    string
	Shipping     string
	ShippingJPY  *int64 // set when Shipping is ShippingBuyerKnown
	Availability string
	RejectReason string
}

// ReviewComplete reports whether the Operator has filled in everything a Quote needs.
func (r Request) ReviewComplete() bool {
	return r.Title != "" && r.PriceJPY != nil && r.Condition != "" && r.Shipping != "" && r.Availability == AvailabilityYes
}

// ReadyForQuote is a reviewed Request that is still waiting for its Quote.
func (r Request) ReadyForQuote() bool {
	return r.Status == StatusRequest && r.ReviewComplete()
}

const requestColumns = `id, customer_id, marketplace, item_id, url, status, title, price_jpy, photo_url, reading_failed,
	condition, shipping, shipping_jpy, availability, reject_reason`

func scanRequest(row pgx.Row) (Request, error) {
	var r Request
	err := row.Scan(&r.ID, &r.CustomerID, &r.Marketplace, &r.ItemID, &r.URL, &r.Status, &r.Title, &r.PriceJPY, &r.PhotoURL, &r.ReadingFailed,
		&r.Condition, &r.Shipping, &r.ShippingJPY, &r.Availability, &r.RejectReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// CreateRequest stores a new Request in status Request and returns it with its ID.
func (s *Store) CreateRequest(ctx context.Context, r Request) (Request, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO requests (customer_id, marketplace, item_id, url, title, price_jpy, photo_url, reading_failed)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, status`,
		r.CustomerID, r.Marketplace, r.ItemID, r.URL, r.Title, r.PriceJPY, r.PhotoURL, r.ReadingFailed).
		Scan(&r.ID, &r.Status)
	return r, err
}

func (s *Store) GetRequest(ctx context.Context, id int64) (Request, error) {
	return scanRequest(s.pool.QueryRow(ctx, `SELECT `+requestColumns+` FROM requests WHERE id = $1`, id))
}

// OpenRequestForItem finds a Customer's still-open Request for a Listing, so a repeated link
// does not create a duplicate.
func (s *Store) OpenRequestForItem(ctx context.Context, customerID int64, itemID string) (Request, bool, error) {
	r, err := scanRequest(s.pool.QueryRow(ctx, `
		SELECT `+requestColumns+` FROM requests
		WHERE customer_id = $1 AND item_id = $2 AND status IN ($3, $4, $5)
		ORDER BY id LIMIT 1`, customerID, itemID, StatusRequest, StatusQuoted, StatusExpired))
	if errors.Is(err, ErrNotFound) {
		return Request{}, false, nil
	}
	return r, err == nil, err
}

// OpenRequests lists Requests still waiting for the Operator, oldest first.
func (s *Store) OpenRequests(ctx context.Context) ([]Request, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+requestColumns+` FROM requests WHERE status = $1 ORDER BY id`, StatusRequest)
	if err != nil {
		return nil, err
	}
	return collectRequests(rows)
}

// RequestsByCustomer lists a Customer's Requests, newest first.
func (s *Store) RequestsByCustomer(ctx context.Context, customerID int64) ([]Request, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+requestColumns+` FROM requests WHERE customer_id = $1 ORDER BY created_at DESC, id DESC`, customerID)
	if err != nil {
		return nil, err
	}
	return collectRequests(rows)
}

func collectRequests(rows pgx.Rows) ([]Request, error) {
	defer rows.Close()
	var out []Request
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Every review edit only applies while the Request is still open. The bool
// reports whether it applied, so a Request that was already handled is not changed.
func (s *Store) updateOpen(ctx context.Context, id int64, set string, args ...any) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE requests SET `+set+` WHERE id = $1 AND status = '`+StatusRequest+`'`, append([]any{id}, args...)...)
	return tag.RowsAffected() == 1, err
}

func (s *Store) SetCondition(ctx context.Context, id int64, condition string) (bool, error) {
	return s.updateOpen(ctx, id, `condition = $2`, condition)
}

func (s *Store) SetShipping(ctx context.Context, id int64, kind string, jpy *int64) (bool, error) {
	return s.updateOpen(ctx, id, `shipping = $2, shipping_jpy = $3`, kind, jpy)
}

func (s *Store) SetAvailability(ctx context.Context, id int64, availability string) (bool, error) {
	return s.updateOpen(ctx, id, `availability = $2`, availability)
}

func (s *Store) SetTitle(ctx context.Context, id int64, title string) (bool, error) {
	return s.updateOpen(ctx, id, `title = $2`, title)
}

func (s *Store) SetPrice(ctx context.Context, id int64, priceJPY int64) (bool, error) {
	return s.updateOpen(ctx, id, `price_jpy = $2`, priceJPY)
}

// Reject ends an open Request with a reason.
func (s *Store) Reject(ctx context.Context, id int64, reason string) (bool, error) {
	return s.updateOpen(ctx, id, `status = '`+StatusRejected+`', reject_reason = $2`, reason)
}
