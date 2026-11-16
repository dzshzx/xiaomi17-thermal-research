package loadthermal

import (
	"math"
	"math/big"
	"slices"
	"strconv"
)

// The summaries round, average and take medians by these rules; the archived
// summaries under data/load-thermal were computed by the same rules.

// round rounds x to n decimal places, correctly from its exact binary value
// with ties to even: 2.675 is stored just below 2.675 and rounds to 2.67,
// 0.125 is exact and rounds to 0.12.
func round(x float64, n int) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	f, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', n, 64), 64)
	return f
}

// mean is the exact sum of xs divided by their count, rounded once to a
// float64 (0.1, 0.2 and 0.3 average to exactly 0.2).
func mean(xs []float64) float64 {
	sum := new(big.Rat)
	for _, x := range xs {
		sum.Add(sum, new(big.Rat).SetFloat64(x))
	}
	sum.Quo(sum, new(big.Rat).SetInt64(int64(len(xs))))
	f, _ := sum.Float64()
	return f
}

// median is the middle value of xs, or the mean of the two middle values.
func median(xs []float64) float64 {
	s := slices.Clone(xs)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
