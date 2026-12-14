package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"japango/internal/app"
	"japango/internal/config"
	"japango/internal/db"
	"japango/internal/marketplace"
	"japango/internal/rates"
	"japango/internal/store"
	"japango/internal/tg"
)

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := db.Migrate(ctx, cfg.DatabaseURL); err != nil {
		log.Fatal(err)
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	var application *app.App
	b, err := bot.New(cfg.TelegramToken, bot.WithDefaultHandler(func(ctx context.Context, _ *bot.Bot, u *models.Update) {
		if err := application.Handle(ctx, u); err != nil {
			log.Printf("update %d: %v", u.ID, err)
		}
	}))
	if err != nil {
		log.Fatalf("start Telegram bot: %v", err)
	}
	application = app.New(app.Deps{
		Store:       store.New(pool),
		Sender:      tg.NewSender(b),
		Reader:      marketplace.NewMercariReader(),
		Rates:       rates.Cached(rates.WithFallback(rates.NewOpenER(), cfg.FallbackRates), 5*time.Minute, time.Now),
		Pricing:     cfg.Pricing,
		Now:         time.Now,
		OperatorIDs: cfg.OperatorIDs,
	})
	go expireQuotesEvery(ctx, time.Minute, application)

	log.Println("japango bot started")
	b.Start(ctx)
	log.Println("japango bot stopped")
}

// expireQuotesEvery ends Quotes whose time is up and tells their Customers.
func expireQuotesEvery(ctx context.Context, every time.Duration, a *app.App) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := a.ExpireQuotes(ctx); err != nil {
				log.Printf("expire quotes: %v", err)
			}
		}
	}
}
