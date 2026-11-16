package pycompat

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

func isRange(err error) bool { return errors.Is(err, strconv.ErrRange) }

// FloatRepr formats f like Python's repr(float): the shortest digits that
// read back to f, in fixed notation for decimal exponents -4..15 (with at
// least one digit after the point) and in scientific notation otherwise.
func FloatRepr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	sign := ""
	if math.Signbit(f) {
		sign, f = "-", -f
	}
	if f == 0 {
		return sign + "0.0"
	}
	sci := strconv.FormatFloat(f, 'e', -1, 64)
	mant, expText, _ := strings.Cut(sci, "e")
	exp, _ := strconv.Atoi(expText)
	digits := strings.Replace(mant, ".", "", 1)
	decpt := exp + 1
	if decpt <= -4 || decpt > 16 {
		m := digits[:1]
		if len(digits) > 1 {
			m += "." + digits[1:]
		}
		es := "+"
		if exp < 0 {
			es, exp = "-", -exp
		}
		return fmt.Sprintf("%s%se%s%02d", sign, m, es, exp)
	}
	switch {
	case decpt <= 0:
		return sign + "0." + strings.Repeat("0", -decpt) + digits
	case decpt >= len(digits):
		return sign + digits + strings.Repeat("0", decpt-len(digits)) + ".0"
	}
	return sign + digits[:decpt] + "." + digits[decpt:]
}

// IsSpace reports whether r is whitespace for Python's str.split and strip.
func IsSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// Fields splits s like Python's str.split() with no argument.
func Fields(s string) []string { return strings.FieldsFunc(s, IsSpace) }

// Strip trims s like Python's str.strip() with no argument.
func Strip(s string) string { return strings.TrimFunc(s, IsSpace) }

// SplitLines splits s like Python's str.splitlines() without line ends.
func SplitLines(s string) []string {
	var out []string
	start := 0
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		case '\r':
			out = append(out, string(rs[start:i]))
			if i+1 < len(rs) && rs[i+1] == '\n' {
				i++
			}
			start = i + 1
			continue
		default:
			continue
		}
		out = append(out, string(rs[start:i]))
		start = i + 1
	}
	if start < len(rs) {
		out = append(out, string(rs[start:]))
	}
	return out
}

// digitsWithUnderscores removes the underscores Python allows between digits
// (PEP 515) and reports false for any other underscore.
func digitsWithUnderscores(s string) (string, bool) {
	if !strings.Contains(s, "_") {
		return s, true
	}
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		if r == '_' {
			if i == 0 || i == len(rs)-1 || !unicode.IsDigit(rs[i-1]) || !unicode.IsDigit(rs[i+1]) {
				return "", false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String(), true
}

// ParseInt parses s like Python's int(s): surrounding whitespace, an optional
// sign, decimal digits (any script) with single underscores between them.
// Values outside int64 saturate, which keeps every range comparison the
// tools make.
func ParseInt(s string) (int64, error) {
	t := Strip(s)
	neg := false
	if t != "" && (t[0] == '+' || t[0] == '-') {
		neg, t = t[0] == '-', t[1:]
	}
	t, ok := digitsWithUnderscores(t)
	if !ok || t == "" {
		return 0, fmt.Errorf("invalid literal for int(): %q", s)
	}
	n := new(big.Int)
	for _, r := range t {
		if !unicode.IsDigit(r) {
			return 0, fmt.Errorf("invalid literal for int(): %q", s)
		}
		n.Mul(n, big.NewInt(10))
		n.Add(n, big.NewInt(int64(digitValue(r))))
	}
	if neg {
		n.Neg(n)
	}
	switch {
	case n.IsInt64():
		return n.Int64(), nil
	case neg:
		return math.MinInt64, nil
	}
	return math.MaxInt64, nil
}

// digitValue is the decimal value of a Unicode decimal digit (category Nd);
// every run of consecutive Nd code points is made of whole blocks of ten,
// each starting at its zero.
func digitValue(r rune) int {
	start := r
	for unicode.IsDigit(start - 1) {
		start--
	}
	return int(r-start) % 10
}

// ParseFloat parses s like Python's float(s): surrounding whitespace, PEP 515
// underscores, inf/infinity/nan, and no hexadecimal form. An overflow gives
// an infinity, as in Python.
func ParseFloat(s string) (float64, error) {
	t := Strip(s)
	if strings.ContainsAny(t, "xXpP") {
		return 0, fmt.Errorf("could not convert string to float: %q", s)
	}
	t, ok := digitsWithUnderscores(t)
	if !ok {
		return 0, fmt.Errorf("could not convert string to float: %q", s)
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil && !isRange(err) {
		return 0, fmt.Errorf("could not convert string to float: %q", s)
	}
	return f, nil
}

// Round rounds like Python's round(x, n): correctly rounded from the exact
// binary value, ties to even.
func Round(x float64, n int) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	f, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', n, 64), 64)
	return f
}

// Mean is Python's statistics.mean of floats: the exact sum divided by the
// count, rounded once.
func Mean(xs []float64) float64 {
	sum := new(big.Rat)
	for _, x := range xs {
		sum.Add(sum, new(big.Rat).SetFloat64(x))
	}
	sum.Quo(sum, new(big.Rat).SetInt64(int64(len(xs))))
	f, _ := sum.Float64()
	return f
}

// Median is Python's statistics.median of floats.
func Median(xs []float64) float64 {
	s := slices.Clone(xs)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
