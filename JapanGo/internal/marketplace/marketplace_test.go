package marketplace

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		link string
		kind Kind
		id   string
	}{
		{"https://jp.mercari.com/item/m94751400796", MercariItem, "m94751400796"},
		{"https://jp.mercari.com/item/m94751400796?afid=1&utm_source=x", MercariItem, "m94751400796"},
		{"https://jp.mercari.com/en/item/m94751400796/", MercariItem, "m94751400796"},
		{"  https://jp.mercari.com/item/m94751400796  ", MercariItem, "m94751400796"},
		{"https://jp.mercari.com/shops/product/abc123", Unsupported, ""},
		{"https://jp.mercari.com/search?keyword=watch", Unsupported, ""},
		{"https://www.2ndstreet.jp/goods/detail/goodsId/123", Unsupported, ""},
		{"https://rakuma.rakuten.co.jp/item/123", Unsupported, ""},
		{"https://ragtag.jp/shop/products/123", Unsupported, ""},
		{"https://www.mercari.com/us/item/m123456789/", Invalid, ""}, // the US market is a different service
		{"https://example.com/item/m94751400796", Invalid, ""},
		{"jp.mercari.com/item/m94751400796", Invalid, ""},
		{"ftp://jp.mercari.com/item/m94751400796", Invalid, ""},
		{"not a link", Invalid, ""},
	}
	for _, c := range cases {
		kind, id := Classify(c.link)
		if kind != c.kind || id != c.id {
			t.Errorf("Classify(%q) = %v, %q; want %v, %q", c.link, kind, id, c.kind, c.id)
		}
	}
}

// serve returns a fake Mercari that answers every /item/<id> with the given status and saved page.
func serve(t *testing.T, pages map[string]fakePage) *MercariReader {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[len("/item/"):]
		p, ok := pages[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if p.status != 0 && p.status != http.StatusOK {
			w.WriteHeader(p.status)
			return
		}
		body, err := os.ReadFile("testdata/" + p.file)
		if err != nil {
			t.Error(err)
		}
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	r := NewMercariReader()
	r.BaseURL = srv.URL
	r.MinInterval = 0
	return r
}

type fakePage struct {
	status int
	file   string
}

func TestReadAvailableListing(t *testing.T) {
	r := serve(t, map[string]fakePage{"m94751400796": {200, "available.html"}})

	got, err := r.Read(context.Background(), "m94751400796")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "CASIO B612W JAPAN M 電池交換済み 動作品 腕時計" {
		t.Errorf("title = %q", got.Title)
	}
	if got.PriceJPY != 4080 {
		t.Errorf("price = %d", got.PriceJPY)
	}
	if got.PhotoURL != "https://static.mercdn.net/item/detail/orig/photos/m94751400796_1.jpg?1783647914" {
		t.Errorf("photo = %q", got.PhotoURL)
	}
	if got.URL != "https://jp.mercari.com/item/m94751400796" || got.ItemID != "m94751400796" {
		t.Errorf("url/id = %q / %q", got.URL, got.ItemID)
	}
}

func TestReadListingTitledSold(t *testing.T) {
	// A page's sold status is not in its HTML, so this reads like any other Listing.
	r := serve(t, map[string]fakePage{"m39405702210": {200, "titled_sold.html"}})
	got, err := r.Read(context.Background(), "m39405702210")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "sold" || got.PriceJPY != 96800 {
		t.Errorf("got %+v", got)
	}
}

func TestReadRemovedListing(t *testing.T) {
	r := serve(t, map[string]fakePage{"m21632406007": {404, ""}})
	if _, err := r.Read(context.Background(), "m21632406007"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestReadPageWithOnlyTheSiteTitle(t *testing.T) {
	r := serve(t, map[string]fakePage{"m10086243076": {200, "generic_page.html"}})
	if _, err := r.Read(context.Background(), "m10086243076"); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("err = %v, want ErrUnreadable", err)
	}
}

func TestReadServerErrorIsNeitherNotFoundNorUnreadable(t *testing.T) {
	r := serve(t, map[string]fakePage{"m11111111111": {503, ""}})
	_, err := r.Read(context.Background(), "m11111111111")
	if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrUnreadable) {
		t.Fatalf("err = %v", err)
	}
}

func TestReadWaitsBetweenFetches(t *testing.T) {
	r := serve(t, map[string]fakePage{"m94751400796": {200, "available.html"}})
	r.MinInterval = 3 * time.Second

	clock := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	var waits []time.Duration
	r.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	r.sleep = func(_ context.Context, d time.Duration) error {
		mu.Lock()
		defer mu.Unlock()
		waits = append(waits, d)
		clock = clock.Add(d)
		return nil
	}

	for i := 0; i < 3; i++ {
		if _, err := r.Read(context.Background(), "m94751400796"); err != nil {
			t.Fatal(err)
		}
	}
	if len(waits) != 2 || waits[0] != 3*time.Second || waits[1] != 3*time.Second {
		t.Fatalf("waits = %v, want two waits of 3s", waits)
	}
}

func TestRequestCarriesTheConfiguredUserAgent(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	r := NewMercariReader()
	r.BaseURL, r.MinInterval, r.UserAgent = srv.URL, 0, "TestAgent/1"
	r.Read(context.Background(), "m94751400796")
	if got != "TestAgent/1" {
		t.Fatalf("User-Agent = %q", got)
	}
}
