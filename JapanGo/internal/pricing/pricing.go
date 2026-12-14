// Package pricing turns a Listing and a Request's review into a Quote's amounts.
// All money is integer: JPY in yen, other currencies in their smallest unit (two decimals).
package pricing

import (
	"fmt"
	"math/big"
	"time"

	"japango/internal/rates"
)

type Settings struct {
	ServiceFeeJPY int64
	TransitFeeJPY int64
	MarginPercent *big.Rat // added on top of the converted amount; nil means none
	Currencies    []string // enabled payment currencies
	Validity      time.Duration
}

// Breakdown is the JPY side of a Quote.
type Breakdown struct {
	ListingJPY       int64
	ServiceFeeJPY    int64
	TransitFeeJPY    int64
	DomesticJPY      int64 // Seller-to-Japan-Warehouse shipping, when known
	DomesticDeferred bool  // shipping is unknown now and goes into the Shipping payment
	TotalJPY         int64
}

// Compute adds up a Quote. domesticJPY is nil when the shipping cost is not known.
func Compute(listingJPY int64, domesticJPY *int64, s Settings) Breakdown {
	b := Breakdown{ListingJPY: listingJPY, ServiceFeeJPY: s.ServiceFeeJPY, TransitFeeJPY: s.TransitFeeJPY}
	if domesticJPY == nil {
		b.DomesticDeferred = true
	} else {
		b.DomesticJPY = *domesticJPY
	}
	b.TotalJPY = b.ListingJPY + b.ServiceFeeJPY + b.TransitFeeJPY + b.DomesticJPY
	return b
}

// Convert turns yen into the smallest unit of another currency, rounding up so the
// Customer never pays a fraction of a unit less than the quoted rate.
func Convert(totalJPY int64, perJPY *big.Rat, marginPercent *big.Rat) int64 {
	v := new(big.Rat).Mul(new(big.Rat).SetInt64(totalJPY), perJPY)
	if marginPercent != nil && marginPercent.Sign() > 0 {
		factor := new(big.Rat).Add(big.NewRat(1, 1), new(big.Rat).Quo(marginPercent, big.NewRat(100, 1)))
		v.Mul(v, factor)
	}
	v.Mul(v, big.NewRat(100, 1))

	num, den := v.Num(), v.Denom()
	q, m := new(big.Int).QuoRem(num, den, new(big.Int))
	if m.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64()
}

// Amounts converts a total into every enabled currency at the given rates and returns
// the amounts with the exact rates used, so the Quote can show both later.
func Amounts(totalJPY int64, r rates.Rates, s Settings) (amounts map[string]int64, used map[string]string, err error) {
	amounts, used = map[string]int64{}, map[string]string{}
	for _, cur := range s.Currencies {
		rate, ok := r[cur]
		if !ok {
			return nil, nil, fmt.Errorf("%w for %s", rates.ErrMissing, cur)
		}
		amounts[cur] = Convert(totalJPY, rate, s.MarginPercent)
		used[cur] = rate.FloatString(10)
	}
	return amounts, used, nil
}
