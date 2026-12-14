// Package marketplace recognises Marketplace links and reads Listings from them.
package marketplace

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Listing is what could be read from a Marketplace page. Plain HTTP gives only
// these fields; condition, shipping and availability are added by the Operator.
type Listing struct {
	ItemID   string
	URL      string // canonical link
	Title    string
	PriceJPY int64
	PhotoURL string
}

var (
	// ErrNotFound means the Listing no longer exists (HTTP 404).
	ErrNotFound = errors.New("listing not found")
	// ErrUnreadable means the page loaded but had no usable title or price.
	ErrUnreadable = errors.New("listing page could not be read")
)

// Reader fetches one Listing.
type Reader interface {
	Read(ctx context.Context, itemID string) (Listing, error)
}

type Kind int

const (
	// Invalid is not a link to any Listing we recognise.
	Invalid Kind = iota
	// MercariItem is a Listing on jp.mercari.com that we can read.
	MercariItem
	// Unsupported is a known Marketplace, or a kind of Mercari page, that is not supported yet.
	Unsupported
)

var mercariItemPath = regexp.MustCompile(`^(?:/en)?/item/(m\d{6,})/?$`)

// otherMarketplaces are hosts (matched by substring) of Marketplaces JapanGo plans to support later.
var otherMarketplaces = []string{"2ndstreet", "rakuma", "fril.jp", "ragtag", "kindal"}

// Classify recognises a link. For a Mercari Listing it also returns the item ID.
func Classify(raw string) (Kind, string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Invalid, ""
	}
	host := strings.ToLower(u.Hostname())

	if host == "jp.mercari.com" {
		if m := mercariItemPath.FindStringSubmatch(u.Path); m != nil {
			return MercariItem, m[1]
		}
		return Unsupported, "" // Mercari Shops, search pages and the like
	}
	for _, other := range otherMarketplaces {
		if strings.Contains(host, other) {
			return Unsupported, ""
		}
	}
	return Invalid, ""
}

// CanonicalMercariURL is the tracking-free link of a Mercari Listing.
func CanonicalMercariURL(itemID string) string {
	return "https://jp.mercari.com/item/" + itemID
}
