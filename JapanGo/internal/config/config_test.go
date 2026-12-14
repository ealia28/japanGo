package config_test

import (
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"

	"japango/internal/config"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func base() map[string]string {
	return map[string]string{
		"TELEGRAM_BOT_TOKEN": "token",
		"DATABASE_URL":       "postgres://x",
		"OPERATOR_IDS":       "11, 22",
		"SERVICE_FEE_JPY":    "1500",
	}
}

func with(k, v string) map[string]string {
	m := base()
	m[k] = v
	return m
}

func TestLoad(t *testing.T) {
	cfg, err := config.Load(env(base()))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TelegramToken != "token" || cfg.DatabaseURL != "postgres://x" || !reflect.DeepEqual(cfg.OperatorIDs, []int64{11, 22}) {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	p := cfg.Pricing
	if p.ServiceFeeJPY != 1500 || p.TransitFeeJPY != 1000 || p.Validity != 24*time.Hour || p.MarginPercent.Sign() != 0 {
		t.Fatalf("unexpected defaults: %+v", p)
	}
	if !reflect.DeepEqual(p.Currencies, []string{"USDT", "RUB", "CNY"}) {
		t.Fatalf("currencies = %v", p.Currencies)
	}
	if len(cfg.FallbackRates) != 0 {
		t.Fatalf("fallback rates = %v", cfg.FallbackRates)
	}
}

func TestLoadNamesEveryMissingValue(t *testing.T) {
	_, err := config.Load(env(nil))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{"TELEGRAM_BOT_TOKEN", "DATABASE_URL", "OPERATOR_IDS", "SERVICE_FEE_JPY"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}

func TestLoadPricingOverrides(t *testing.T) {
	m := base()
	m["TRANSIT_FEE_JPY"] = "1200"
	m["QUOTE_VALIDITY_HOURS"] = "12"
	m["EXCHANGE_MARGIN_PERCENT"] = "2.5"
	m["PAYMENT_CURRENCIES"] = "rub, usdt, rub"
	m["FALLBACK_RATES"] = "RUB=0.53, USDT=0.0063"
	cfg, err := config.Load(env(m))
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Pricing
	if p.TransitFeeJPY != 1200 || p.Validity != 12*time.Hour || p.MarginPercent.Cmp(big.NewRat(5, 2)) != 0 {
		t.Fatalf("pricing = %+v", p)
	}
	if !reflect.DeepEqual(p.Currencies, []string{"RUB", "USDT"}) {
		t.Fatalf("currencies = %v", p.Currencies)
	}
	if cfg.FallbackRates["RUB"].Cmp(big.NewRat(53, 100)) != 0 || len(cfg.FallbackRates) != 2 {
		t.Fatalf("fallback rates = %v", cfg.FallbackRates)
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"OPERATOR_IDS":            with("OPERATOR_IDS", "11,abc"),
		"SERVICE_FEE_JPY":         with("SERVICE_FEE_JPY", "lots"),
		"negative fee":            with("SERVICE_FEE_JPY", "-5"),
		"TRANSIT_FEE_JPY":         with("TRANSIT_FEE_JPY", "1.5"),
		"QUOTE_VALIDITY_HOURS":    with("QUOTE_VALIDITY_HOURS", "0"),
		"EXCHANGE_MARGIN_PERCENT": with("EXCHANGE_MARGIN_PERCENT", "150"),
		"PAYMENT_CURRENCIES":      with("PAYMENT_CURRENCIES", "USDT,BTC"),
		"FALLBACK_RATES":          with("FALLBACK_RATES", "RUB=cheap"),
	} {
		if _, err := config.Load(env(m)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
