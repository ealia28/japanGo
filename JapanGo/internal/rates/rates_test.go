package rates

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func feed(t *testing.T, status int, body string) *OpenER {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &OpenER{URL: srv.URL, Client: srv.Client()}
}

const okBody = `{"result":"success","base_code":"JPY","rates":{"JPY":1,"USD":0.006367,"RUB":0.536657,"CNY":0.042713,"EUR":0.005547}}`

func TestOpenERReadsRatesAndTreatsUSDTAsUSD(t *testing.T) {
	got, err := feed(t, 200, okBody).Rates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got["RUB"].Cmp(big.NewRat(536657, 1000000)) != 0 || got["CNY"].Cmp(big.NewRat(42713, 1000000)) != 0 || got["USDT"].Cmp(big.NewRat(6367, 1000000)) != 0 {
		t.Fatalf("rates = %v", got)
	}
	if _, ok := got["EUR"]; ok {
		t.Fatal("unrelated currency leaked in")
	}
}

func TestOpenERRejectsBadAnswers(t *testing.T) {
	for name, src := range map[string]*OpenER{
		"server error": feed(t, 503, "down"),
		"error result": feed(t, 200, `{"result":"error"}`),
		"not json":     feed(t, 200, `<html>`),
		"non-positive": feed(t, 200, `{"result":"success","rates":{"RUB":0}}`),
		"unparseable":  feed(t, 200, `{"result":"success","rates":{"RUB":"abc"}}`),
	} {
		if _, err := src.Rates(context.Background()); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

type stub struct {
	r     Rates
	err   error
	calls int
}

func (s *stub) Rates(context.Context) (Rates, error) {
	s.calls++
	return s.r, s.err
}

func rate(s string) *big.Rat { r, _ := new(big.Rat).SetString(s); return r }

func TestFallbackFillsGapsAndCoversOutages(t *testing.T) {
	manual := Rates{"RUB": rate("0.5"), "USDT": rate("0.006")}

	got, err := WithFallback(&stub{r: Rates{"RUB": rate("0.55")}}, manual).Rates(context.Background())
	if err != nil || got["RUB"].Cmp(rate("0.55")) != 0 || got["USDT"].Cmp(rate("0.006")) != 0 {
		t.Fatalf("gap filling: %v, %v", got, err)
	}

	got, err = WithFallback(&stub{err: errors.New("down")}, manual).Rates(context.Background())
	if err != nil || got["RUB"].Cmp(rate("0.5")) != 0 {
		t.Fatalf("outage: %v, %v", got, err)
	}

	if _, err = WithFallback(&stub{err: errors.New("down")}, nil).Rates(context.Background()); err == nil {
		t.Fatal("an outage with no manual rates must fail")
	}
}

func TestCachedReusesAnAnswerUntilItExpires(t *testing.T) {
	src := &stub{r: Rates{"RUB": rate("0.55")}}
	clock := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	c := Cached(src, 5*time.Minute, func() time.Time { return clock })

	c.Rates(context.Background())
	clock = clock.Add(4 * time.Minute)
	c.Rates(context.Background())
	if src.calls != 1 {
		t.Fatalf("calls = %d, want 1", src.calls)
	}
	clock = clock.Add(2 * time.Minute)
	c.Rates(context.Background())
	if src.calls != 2 {
		t.Fatalf("calls = %d, want 2", src.calls)
	}

	// A failure is not remembered.
	src.err = errors.New("down")
	clock = clock.Add(10 * time.Minute)
	if _, err := c.Rates(context.Background()); err == nil {
		t.Fatal("expected the upstream error")
	}
}
