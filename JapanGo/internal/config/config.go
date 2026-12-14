// Package config loads the application's settings from the environment.
package config

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"japango/internal/pricing"
	"japango/internal/rates"
)

type Config struct {
	TelegramToken string
	DatabaseURL   string
	OperatorIDs   []int64
	Pricing       pricing.Settings
	FallbackRates rates.Rates // used when the public rate source is down
}

var knownCurrencies = map[string]bool{"USDT": true, "RUB": true, "CNY": true}

// Load reads the settings through getenv (os.Getenv in production) and reports
// every missing or malformed value at once, so start-up fails with one clear message.
func Load(getenv func(string) string) (Config, error) {
	var cfg Config
	var missing []string
	get := func(name string) string { return strings.TrimSpace(getenv(name)) }
	require := func(name string) string {
		v := get(name)
		if v == "" {
			missing = append(missing, name)
		}
		return v
	}

	cfg.TelegramToken = require("TELEGRAM_BOT_TOKEN")
	cfg.DatabaseURL = require("DATABASE_URL")
	rawIDs := require("OPERATOR_IDS")
	rawServiceFee := require("SERVICE_FEE_JPY")
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	for _, part := range strings.Split(rawIDs, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 {
			return Config{}, fmt.Errorf("OPERATOR_IDS must be comma-separated Telegram user IDs, got %q", part)
		}
		cfg.OperatorIDs = append(cfg.OperatorIDs, id)
	}

	var err error
	if cfg.Pricing.ServiceFeeJPY, err = parseJPY("SERVICE_FEE_JPY", rawServiceFee); err != nil {
		return Config{}, err
	}
	transit := "1000"
	if v := get("TRANSIT_FEE_JPY"); v != "" {
		transit = v
	}
	if cfg.Pricing.TransitFeeJPY, err = parseJPY("TRANSIT_FEE_JPY", transit); err != nil {
		return Config{}, err
	}

	hours := "24"
	if v := get("QUOTE_VALIDITY_HOURS"); v != "" {
		hours = v
	}
	h, err := strconv.ParseInt(hours, 10, 64)
	if err != nil || h <= 0 || h > 24*30 {
		return Config{}, fmt.Errorf("QUOTE_VALIDITY_HOURS must be a whole number of hours between 1 and 720, got %q", hours)
	}
	cfg.Pricing.Validity = time.Duration(h) * time.Hour

	margin := "0"
	if v := get("EXCHANGE_MARGIN_PERCENT"); v != "" {
		margin = v
	}
	m, ok := new(big.Rat).SetString(margin)
	if !ok || m.Sign() < 0 || m.Cmp(big.NewRat(100, 1)) > 0 {
		return Config{}, fmt.Errorf("EXCHANGE_MARGIN_PERCENT must be a number from 0 to 100, got %q", margin)
	}
	cfg.Pricing.MarginPercent = m

	currencies := "USDT,RUB,CNY"
	if v := get("PAYMENT_CURRENCIES"); v != "" {
		currencies = v
	}
	seen := map[string]bool{}
	for _, c := range strings.Split(currencies, ",") {
		c = strings.ToUpper(strings.TrimSpace(c))
		if !knownCurrencies[c] {
			return Config{}, fmt.Errorf("PAYMENT_CURRENCIES may list USDT, RUB and CNY, got %q", c)
		}
		if !seen[c] {
			seen[c] = true
			cfg.Pricing.Currencies = append(cfg.Pricing.Currencies, c)
		}
	}

	if raw := get("FALLBACK_RATES"); raw != "" {
		if cfg.FallbackRates, err = parseRates(raw); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

func parseJPY(name, v string) (int64, error) {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 || n > 10_000_000 {
		return 0, fmt.Errorf("%s must be a whole number of yen, got %q", name, v)
	}
	return n, nil
}

// parseRates reads "RUB=0.53,CNY=0.042,USDT=0.0063": units of each currency per one JPY.
func parseRates(raw string) (rates.Rates, error) {
	out := rates.Rates{}
	for _, part := range strings.Split(raw, ",") {
		cur, val, ok := strings.Cut(strings.TrimSpace(part), "=")
		cur = strings.ToUpper(strings.TrimSpace(cur))
		r, parsed := new(big.Rat).SetString(strings.TrimSpace(val))
		if !ok || !knownCurrencies[cur] || !parsed || r.Sign() <= 0 {
			return nil, fmt.Errorf("FALLBACK_RATES must look like RUB=0.53,CNY=0.042,USDT=0.0063, got %q", part)
		}
		out[cur] = r
	}
	return out, nil
}
