// Package rates supplies exchange rates from JPY into the payment currencies.
package rates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"
)

// Rates maps a payment currency to how many units of it one JPY buys.
type Rates map[string]*big.Rat

// Source provides current rates.
type Source interface {
	Rates(ctx context.Context) (Rates, error)
}

// OpenER reads the free open.er-api.com feed. It has no USDT, so USDT is taken as
// equal to USD, which the feed does carry.
type OpenER struct {
	URL    string
	Client *http.Client
}

func NewOpenER() *OpenER {
	return &OpenER{URL: "https://open.er-api.com/v6/latest/JPY", Client: &http.Client{Timeout: 10 * time.Second}}
}

func (o *OpenER) Rates(ctx context.Context) (Rates, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := o.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch rates: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch rates: unexpected status %d", resp.StatusCode)
	}

	var body struct {
		Result string                 `json:"result"`
		Rates  map[string]json.Number `json:"rates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("read rates: %w", err)
	}
	if body.Result != "success" {
		return nil, fmt.Errorf("rate provider answered %q", body.Result)
	}

	out := Rates{}
	for _, pair := range [][2]string{{"RUB", "RUB"}, {"CNY", "CNY"}, {"USDT", "USD"}} {
		n, ok := body.Rates[pair[1]]
		if !ok {
			continue
		}
		r, ok := new(big.Rat).SetString(n.String())
		if !ok || r.Sign() <= 0 {
			return nil, fmt.Errorf("bad %s rate %q", pair[1], n)
		}
		out[pair[0]] = r
	}
	return out, nil
}

// WithFallback uses the primary source and fills any currency it lacks from the manual
// rates. If the primary fails altogether, the manual rates are used alone.
func WithFallback(primary Source, manual Rates) Source {
	return fallback{primary: primary, manual: manual}
}

type fallback struct {
	primary Source
	manual  Rates
}

func (f fallback) Rates(ctx context.Context) (Rates, error) {
	got, err := f.primary.Rates(ctx)
	if err != nil {
		if len(f.manual) == 0 {
			return nil, err
		}
		return copyRates(f.manual), nil
	}
	for cur, r := range f.manual {
		if _, ok := got[cur]; !ok {
			got[cur] = r
		}
	}
	return got, nil
}

func copyRates(r Rates) Rates {
	out := make(Rates, len(r))
	for k, v := range r {
		out[k] = new(big.Rat).Set(v)
	}
	return out
}

// Cached remembers a successful answer for ttl, so one busy minute is one upstream call.
func Cached(src Source, ttl time.Duration, now func() time.Time) Source {
	return &cached{src: src, ttl: ttl, now: now}
}

type cached struct {
	src Source
	ttl time.Duration
	now func() time.Time

	mu      sync.Mutex
	rates   Rates
	fetched time.Time
}

func (c *cached) Rates(ctx context.Context) (Rates, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rates != nil && c.now().Sub(c.fetched) < c.ttl {
		return copyRates(c.rates), nil
	}
	r, err := c.src.Rates(ctx)
	if err != nil {
		return nil, err
	}
	c.rates, c.fetched = r, c.now()
	return copyRates(r), nil
}

// ErrMissing is returned when a needed currency has no rate.
var ErrMissing = errors.New("no exchange rate")
