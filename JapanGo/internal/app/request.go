package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"

	"japango/internal/i18n"
	"japango/internal/marketplace"
	"japango/internal/store"
)

// linkPattern finds a link with a scheme, or a bare host with a path such as
// jp.mercari.com/item/m123, which is how people often copy links.
var linkPattern = regexp.MustCompile(`https?://\S+|(?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,}/\S*`)

// handleLink turns a link from a Customer who finished onboarding into a Request.
func (a *App) handleLink(ctx context.Context, c store.Customer, text string) error {
	link := linkPattern.FindString(text)
	if link == "" {
		return a.send(ctx, c, i18n.Ready, nil)
	}
	if !strings.HasPrefix(link, "http") {
		link = "https://" + link
	}

	kind, itemID := marketplace.Classify(link)
	switch kind {
	case marketplace.Unsupported:
		return a.send(ctx, c, i18n.NotSupported, nil)
	case marketplace.Invalid:
		return a.send(ctx, c, i18n.InvalidLink, nil)
	}

	if existing, ok, err := a.store.OpenRequestForItem(ctx, c.ID, itemID); err != nil {
		return err
	} else if ok {
		return a.sendf(ctx, c, i18n.DuplicateRequest, existing.ID)
	}

	if err := a.send(ctx, c, i18n.RequestAck, nil); err != nil {
		return err
	}

	req := store.Request{
		CustomerID:  c.ID,
		Marketplace: "mercari",
		ItemID:      itemID,
		URL:         marketplace.CanonicalMercariURL(itemID),
	}
	listing, err := a.reader.Read(ctx, itemID)
	switch {
	case errors.Is(err, marketplace.ErrNotFound):
		return a.send(ctx, c, i18n.ListingGone, nil)
	case err != nil:
		// An unreadable page or a network problem must not lose the Customer's Request:
		// keep it and let the Operator fill in the data by hand.
		if !errors.Is(err, marketplace.ErrUnreadable) {
			log.Printf("read listing %s: %v", itemID, err)
		}
		req.ReadingFailed = true
		created, err := a.store.CreateRequest(ctx, req)
		if err != nil {
			return fmt.Errorf("create request: %w", err)
		}
		a.notifyOperators(ctx, created)
		return a.send(ctx, c, i18n.ReadFailed, nil)
	}

	req.Title, req.PhotoURL = listing.Title, listing.PhotoURL
	req.PriceJPY = &listing.PriceJPY
	created, err := a.store.CreateRequest(ctx, req)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	a.notifyOperators(ctx, created)
	return a.sendCard(ctx, c, listing)
}

// sendCard shows the Listing with its main photo, or as plain text if the photo cannot be sent.
func (a *App) sendCard(ctx context.Context, c store.Customer, l marketplace.Listing) error {
	caption := fmt.Sprintf(i18n.T(i18n.Lang(c.Language), i18n.ListingCard), l.Title, formatYen(l.PriceJPY))
	if l.PhotoURL != "" {
		if err := a.sender.SendPhoto(ctx, c.ChatID, l.PhotoURL, caption); err == nil {
			return nil
		}
	}
	return a.sender.SendMessage(ctx, c.ChatID, caption, nil)
}

// formatYen writes 1234567 as 1,234,567.
func formatYen(n int64) string {
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}
