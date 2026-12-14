package marketplace

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

const (
	defaultBaseURL     = "https://jp.mercari.com"
	defaultUserAgent   = "Mozilla/5.0 (compatible; JapanGoBot/0.1)"
	defaultMinInterval = 3 * time.Second
	genericSiteTitle   = "メルカリ - 日本最大のフリマサービス"
	maxBodyBytes       = 5 << 20
)

// MercariReader reads Listings from jp.mercari.com with plain HTTP. It fetches
// one page per call and waits between calls, so it never hits the site in bulk.
type MercariReader struct {
	Client      *http.Client
	BaseURL     string
	UserAgent   string
	MinInterval time.Duration

	mu    sync.Mutex
	last  time.Time
	sleep func(ctx context.Context, d time.Duration) error // replaced in tests
	now   func() time.Time
}

func NewMercariReader() *MercariReader {
	return &MercariReader{
		Client:      &http.Client{Timeout: 15 * time.Second},
		BaseURL:     defaultBaseURL,
		UserAgent:   defaultUserAgent,
		MinInterval: defaultMinInterval,
	}
}

func (r *MercariReader) Read(ctx context.Context, itemID string) (Listing, error) {
	if err := r.pause(ctx); err != nil {
		return Listing{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.BaseURL+"/item/"+itemID, nil)
	if err != nil {
		return Listing{}, err
	}
	req.Header.Set("User-Agent", r.UserAgent)
	req.Header.Set("Accept-Language", "ja,en;q=0.5")

	resp, err := r.Client.Do(req)
	if err != nil {
		return Listing{}, fmt.Errorf("fetch listing: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Listing{}, ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return Listing{}, fmt.Errorf("fetch listing: unexpected status %d", resp.StatusCode)
	}

	page := parsePage(io.LimitReader(resp.Body, maxBodyBytes))
	title := cleanTitle(page.ogTitle, page.title)
	price, priceErr := strconv.ParseInt(page.price, 10, 64)
	if title == "" || priceErr != nil || price <= 0 {
		return Listing{}, ErrUnreadable
	}
	return Listing{
		ItemID:   itemID,
		URL:      CanonicalMercariURL(itemID),
		Title:    title,
		PriceJPY: price,
		PhotoURL: page.image,
	}, nil
}

// pause keeps at least MinInterval between page fetches.
func (r *MercariReader) pause(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	now, sleep := time.Now, sleepCtx
	if r.now != nil {
		now = r.now
	}
	if r.sleep != nil {
		sleep = r.sleep
	}
	if wait := r.MinInterval - now().Sub(r.last); !r.last.IsZero() && wait > 0 {
		if err := sleep(ctx, wait); err != nil {
			return err
		}
	}
	r.last = now()
	return nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type page struct {
	title, ogTitle, price, image string
}

// parsePage collects the few meta tags a Listing page carries in its server-rendered HTML.
func parsePage(r io.Reader) page {
	var p page
	z := html.NewTokenizer(r)
	inTitle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return p
		case html.TextToken:
			if inTitle && p.title == "" {
				p.title = strings.TrimSpace(string(z.Text()))
			}
		case html.EndTagToken:
			inTitle = false
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			switch string(name) {
			case "title":
				inTitle = true
			case "meta":
				if !hasAttr {
					continue
				}
				var key, content string
				for {
					k, v, more := z.TagAttr()
					switch string(k) {
					case "property", "name":
						key = string(v)
					case "content":
						content = string(v)
					}
					if !more {
						break
					}
				}
				switch key {
				case "og:title":
					if p.ogTitle == "" {
						p.ogTitle = content
					}
				case "product:price:amount":
					if p.price == "" {
						p.price = content
					}
				case "og:image":
					if p.image == "" {
						p.image = content
					}
				}
			}
		}
	}
}

// cleanTitle removes Mercari's site suffix and rejects the generic site title
// that a page shows when the Listing is not really there.
func cleanTitle(ogTitle, pageTitle string) string {
	t := strings.TrimSuffix(strings.TrimSpace(ogTitle), " by メルカリ")
	if t == "" {
		t = strings.TrimSuffix(strings.TrimSpace(pageTitle), " - メルカリ")
	}
	t = strings.TrimSpace(t)
	if t == genericSiteTitle || t == "メルカリ" {
		return ""
	}
	return t
}
