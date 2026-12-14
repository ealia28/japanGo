package pricing

import (
	"errors"
	"math/big"
	"testing"

	"japango/internal/rates"
)

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic(s)
	}
	return r
}

func ptr(n int64) *int64 { return &n }

var settings = Settings{ServiceFeeJPY: 1000, TransitFeeJPY: 1000, Currencies: []string{"USDT", "RUB", "CNY"}}

func TestComputeAddsEverythingKnown(t *testing.T) {
	b := Compute(4080, ptr(800), settings)
	if b.TotalJPY != 6880 || b.DomesticJPY != 800 || b.DomesticDeferred {
		t.Fatalf("%+v", b)
	}
}

func TestComputeWhenTheSellerPaysShipping(t *testing.T) {
	b := Compute(4080, ptr(0), settings)
	if b.TotalJPY != 6080 || b.DomesticDeferred {
		t.Fatalf("%+v", b)
	}
}

func TestComputeLeavesOutUnknownShippingAndFlagsIt(t *testing.T) {
	b := Compute(4080, nil, settings)
	if b.TotalJPY != 6080 || b.DomesticJPY != 0 || !b.DomesticDeferred {
		t.Fatalf("%+v", b)
	}
}

func TestConvertUsesSmallestUnitsAndRoundsUp(t *testing.T) {
	cases := []struct {
		jpy    int64
		rate   string
		margin string
		want   int64
	}{
		{6880, "0.55", "", 378400},  // 3,784.00 exactly
		{6880, "0.0066", "", 4541},  // 45.408 rounds up to 45.41
		{6880, "0.048", "", 33024},  // 330.24 exactly
		{1, "0.0066", "", 1},        // 0.0066 rounds up to 0.01
		{6880, "0.55", "2", 385968}, // 3,784.00 * 1.02 = 3,859.68 exactly
		{1000, "0.0333", "1", 3364}, // 33.30 * 1.01 = 33.633 rounds up to 33.64
		{6880, "0.55", "0", 378400}, // zero margin changes nothing
		{100000, "0.536657", "", 5366570},
	}
	for _, c := range cases {
		var margin *big.Rat
		if c.margin != "" {
			margin = rat(c.margin)
		}
		if got := Convert(c.jpy, rat(c.rate), margin); got != c.want {
			t.Errorf("Convert(%d, %s, %q) = %d, want %d", c.jpy, c.rate, c.margin, got, c.want)
		}
	}
}

func TestAmountsCoverEveryEnabledCurrencyAndRecordTheRates(t *testing.T) {
	r := rates.Rates{"USDT": rat("0.0066"), "RUB": rat("0.55"), "CNY": rat("0.048"), "EXTRA": rat("9")}
	amounts, used, err := Amounts(6880, r, settings)
	if err != nil {
		t.Fatal(err)
	}
	if len(amounts) != 3 || amounts["RUB"] != 378400 || amounts["USDT"] != 4541 || amounts["CNY"] != 33024 {
		t.Fatalf("amounts = %v", amounts)
	}
	if used["RUB"] != "0.5500000000" || len(used) != 3 {
		t.Fatalf("rates used = %v", used)
	}
}

func TestAmountsOnlyForEnabledCurrencies(t *testing.T) {
	s := settings
	s.Currencies = []string{"RUB"}
	amounts, _, err := Amounts(6880, rates.Rates{"RUB": rat("0.55"), "CNY": rat("0.048")}, s)
	if err != nil || len(amounts) != 1 || amounts["RUB"] != 378400 {
		t.Fatalf("amounts = %v, err = %v", amounts, err)
	}
}

func TestAmountsFailWhenARateIsMissing(t *testing.T) {
	_, _, err := Amounts(6880, rates.Rates{"RUB": rat("0.55")}, settings)
	if !errors.Is(err, rates.ErrMissing) {
		t.Fatalf("err = %v", err)
	}
}
