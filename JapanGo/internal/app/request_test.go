package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"japango/internal/i18n"
	"japango/internal/marketplace"
	"japango/internal/store"
)

type readResult struct {
	listing marketplace.Listing
	err     error
}

// fakeReader stands in for Mercari and records which Listings were asked for.
type fakeReader struct {
	mu      sync.Mutex
	results map[string]readResult
	calls   []string
}

func (f *fakeReader) Read(_ context.Context, itemID string) (marketplace.Listing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, itemID)
	r, ok := f.results[itemID]
	if !ok {
		return marketplace.Listing{}, marketplace.ErrNotFound
	}
	return r.listing, r.err
}

var casio = marketplace.Listing{
	ItemID:   "m94751400796",
	URL:      "https://jp.mercari.com/item/m94751400796",
	Title:    "CASIO B612W JAPAN M 電池交換済み 動作品 腕時計",
	PriceJPY: 4080,
	PhotoURL: "https://static.mercdn.net/item/detail/orig/photos/m94751400796_1.jpg?1783647914",
}

// onboarded returns a harness whose Customer has finished onboarding in the given language.
func onboarded(t *testing.T, lang string) *harness {
	h := newHarness(t)
	h.say("/start")
	h.press("lang:" + lang)
	h.press("terms:accept")
	h.tg.sent, h.tg.photos = nil, nil
	return h
}

func (h *harness) requests() []store.Request {
	h.t.Helper()
	rs, err := h.store.RequestsByCustomer(context.Background(), h.customer().ID)
	if err != nil {
		h.t.Fatal(err)
	}
	return rs
}

func TestMercariLinkCreatesRequestAndShowsCard(t *testing.T) {
	h := onboarded(t, "ru")
	h.reader.results["m94751400796"] = readResult{listing: casio}

	h.say("https://jp.mercari.com/item/m94751400796")

	if got := h.tg.sentTo(userID); len(got) != 1 || got[0].Text != i18n.T(i18n.RU, i18n.RequestAck) {
		t.Fatalf("expected one acknowledgement, got %+v", got)
	}
	if len(h.tg.photos) != 1 {
		t.Fatalf("expected one card with a photo, got %+v", h.tg.photos)
	}
	card := h.tg.photos[0]
	if card.URL != casio.PhotoURL {
		t.Errorf("card photo = %q", card.URL)
	}
	for _, want := range []string{casio.Title, "¥4,080"} {
		if !contains(card.Caption, want) {
			t.Errorf("card %q does not contain %q", card.Caption, want)
		}
	}

	rs := h.requests()
	if len(rs) != 1 {
		t.Fatalf("expected one Request, got %d", len(rs))
	}
	r := rs[0]
	switch {
	case r.Status != store.StatusRequest, r.Marketplace != "mercari", r.ItemID != "m94751400796":
		t.Errorf("request = %+v", r)
	case r.Title != casio.Title, r.PriceJPY == nil, *r.PriceJPY != 4080, r.PhotoURL != casio.PhotoURL:
		t.Errorf("snapshot = %+v", r)
	case r.ReadingFailed:
		t.Errorf("reading was flagged as failed")
	}
}

func TestTrackingParametersAndLanguagePathAreDropped(t *testing.T) {
	h := onboarded(t, "en")
	h.reader.results["m94751400796"] = readResult{listing: casio}

	h.say("look at this https://jp.mercari.com/en/item/m94751400796?utm_source=ios&afid=7 please")

	if len(h.reader.calls) != 1 || h.reader.calls[0] != "m94751400796" {
		t.Fatalf("reader calls = %v", h.reader.calls)
	}
	if rs := h.requests(); len(rs) != 1 || rs[0].URL != "https://jp.mercari.com/item/m94751400796" {
		t.Fatalf("requests = %+v", rs)
	}
	if got := h.tg.photos[0].Caption; !contains(got, "Price: ¥4,080") {
		t.Errorf("English card = %q", got)
	}
}

func TestLinkWithoutSchemeIsAccepted(t *testing.T) {
	h := onboarded(t, "ru")
	h.reader.results["m94751400796"] = readResult{listing: casio}

	h.say("jp.mercari.com/item/m94751400796")

	if len(h.reader.calls) != 1 || len(h.requests()) != 1 {
		t.Fatalf("reader calls = %v, requests = %d", h.reader.calls, len(h.requests()))
	}
}

func TestUnsupportedLinksAreRefusedWithoutReading(t *testing.T) {
	for _, link := range []string{
		"https://jp.mercari.com/shops/product/abc123",
		"https://www.2ndstreet.jp/goods/detail/goodsId/123",
		"https://rakuma.rakuten.co.jp/item/123",
	} {
		h := onboarded(t, "ru")
		h.say(link)
		h.expectLast(i18n.RU, i18n.NotSupported)
		if len(h.reader.calls) != 0 || len(h.requests()) != 0 {
			t.Errorf("%s: reader called or Request created", link)
		}
	}
}

func TestInvalidLinksAreRefusedWithoutReading(t *testing.T) {
	for _, link := range []string{
		"https://www.mercari.com/us/item/m123456789/", // the US market is a different service
		"https://example.com/item/m94751400796",
		"example.com/item/m94751400796",
	} {
		h := onboarded(t, "en")
		h.say(link)
		h.expectLast(i18n.EN, i18n.InvalidLink)
		if len(h.reader.calls) != 0 || len(h.requests()) != 0 {
			t.Errorf("%s: reader called or Request created", link)
		}
	}
}

func TestTextWithoutALinkGetsTheReminder(t *testing.T) {
	h := onboarded(t, "ru")
	h.say("привет, как заказать?")
	h.expectLast(i18n.RU, i18n.Ready)
	if len(h.reader.calls) != 0 || len(h.requests()) != 0 {
		t.Fatal("reader called or Request created")
	}
}

func TestRemovedListingCreatesNoRequest(t *testing.T) {
	h := onboarded(t, "ru")
	h.reader.results["m21632406007"] = readResult{err: marketplace.ErrNotFound}

	h.say("https://jp.mercari.com/item/m21632406007")

	h.expectLast(i18n.RU, i18n.ListingGone)
	if len(h.requests()) != 0 {
		t.Fatal("a Request was created for a removed Listing")
	}
}

func TestUnreadableOrFailedReadingStillCreatesARequestForTheOperator(t *testing.T) {
	for name, readErr := range map[string]error{
		"page without title or price": marketplace.ErrUnreadable,
		"network failure":             errors.New("connection reset"),
	} {
		t.Run(name, func(t *testing.T) {
			h := onboarded(t, "en")
			h.reader.results["m10086243076"] = readResult{err: readErr}

			h.say("https://jp.mercari.com/item/m10086243076")

			h.expectLast(i18n.EN, i18n.ReadFailed)
			rs := h.requests()
			if len(rs) != 1 || !rs[0].ReadingFailed || rs[0].PriceJPY != nil || rs[0].Title != "" {
				t.Fatalf("requests = %+v", rs)
			}
			if rs[0].ItemID != "m10086243076" || rs[0].URL != "https://jp.mercari.com/item/m10086243076" {
				t.Fatalf("request lost its link: %+v", rs[0])
			}
		})
	}
}

func TestCardFallsBackToTextWithoutAPhoto(t *testing.T) {
	h := onboarded(t, "ru")
	noPhoto := casio
	noPhoto.PhotoURL = ""
	h.reader.results["m94751400796"] = readResult{listing: noPhoto}

	h.say("https://jp.mercari.com/item/m94751400796")

	if len(h.tg.photos) != 0 {
		t.Fatal("sent a photo without a photo URL")
	}
	if got := h.tg.lastTo(t, userID).Text; !contains(got, casio.Title) {
		t.Fatalf("card text = %q", got)
	}
}

func TestLinkBeforeOnboardingIsNotRead(t *testing.T) {
	h := newHarness(t)
	h.reader.results["m94751400796"] = readResult{listing: casio}
	h.say("/start")
	h.press("lang:ru")

	h.say("https://jp.mercari.com/item/m94751400796")

	h.expectLast(i18n.RU, i18n.Terms)
	if len(h.reader.calls) != 0 || len(h.requests()) != 0 {
		t.Fatal("a link was processed before Terms were accepted")
	}
}

func TestSeveralRequestsCanBeOpenAtOnce(t *testing.T) {
	h := onboarded(t, "ru")
	h.reader.results["m94751400796"] = readResult{listing: casio}
	other := casio
	other.ItemID, other.Title, other.PriceJPY = "m93219906064", "NIKEA.P.C. ホワイト/ブラック スニーカー", 2200
	h.reader.results["m93219906064"] = readResult{listing: other}

	h.say("https://jp.mercari.com/item/m94751400796")
	h.say("https://jp.mercari.com/item/m93219906064")

	rs := h.requests()
	if len(rs) != 2 || rs[0].ItemID != "m93219906064" || rs[1].ItemID != "m94751400796" {
		t.Fatalf("requests = %+v", rs)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
