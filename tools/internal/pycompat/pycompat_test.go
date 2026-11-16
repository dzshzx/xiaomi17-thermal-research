package pycompat

import (
	"math"
	"testing"
)

func TestFloatRepr(t *testing.T) {
	for f, want := range map[float64]string{
		0: "0.0", 1: "1.0", 1.5: "1.5", 1e16: "1e+16", 1234567890123456: "1234567890123456.0",
		0.0001: "0.0001", 0.00001: "1e-05", 1.5e-7: "1.5e-07", 4.152: "4.152", 4608000: "4608000.0",
		-2.5: "-2.5", 1e22: "1e+22", 123456789012345680: "1.2345678901234568e+17", 0.30000000000000004: "0.30000000000000004",
	} {
		if got := FloatRepr(f); got != want {
			t.Errorf("FloatRepr(%v) = %q, want %q", f, got, want)
		}
	}
	if got := FloatRepr(math.Copysign(0, -1)); got != "-0.0" {
		t.Errorf("negative zero: %q", got)
	}
}

func TestDumps(t *testing.T) {
	o := NewObj("b", 1, "a", []any{1.0, "é\n", nil, true}, "e", NewObj(), "l", []int{})
	if got, want := Dumps(o, 2, false), "{\n  \"b\": 1,\n  \"a\": [\n    1.0,\n    \"é\\n\",\n    null,\n    true\n  ],\n  \"e\": {},\n  \"l\": []\n}"; got != want {
		t.Errorf("indent 2:\n%s\nwant\n%s", got, want)
	}
	if got, want := Dumps(o, -1, true), "{\"b\": 1, \"a\": [1.0, \"\\u00e9\\n\", null, true], \"e\": {}, \"l\": []}"; got != want {
		t.Errorf("compact ascii: %q", got)
	}
	if got := Dumps("😀\x7f", -1, true); got != "\"\\ud83d\\ude00\\u007f\"" {
		t.Errorf("surrogates: %q", got)
	}
	v, err := Decode([]byte(`{"z": 1, "a": [2.50, -0, 1e400]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := Dumps(v, -1, false); got != `{"z": 1, "a": [2.5, 0, Infinity]}` {
		t.Errorf("decode round trip: %s", got)
	}
}

func TestParse(t *testing.T) {
	for s, want := range map[string]int64{"12": 12, " -3 ": -3, "+7": 7, "1_000": 1000, "١٢": 12, "𝟗": 9, "99999999999999999999": math.MaxInt64} {
		if got, err := ParseInt(s); err != nil || got != want {
			t.Errorf("ParseInt(%q) = %d, %v", s, got, err)
		}
	}
	for _, s := range []string{"", "1.5", "4e4", "_1", "1__0", "0x10", "12x", "-"} {
		if _, err := ParseInt(s); err == nil {
			t.Errorf("ParseInt(%q) accepted", s)
		}
	}
	for s, want := range map[string]float64{" 1.5": 1.5, "1_0.5": 10.5, "-inf": math.Inf(-1), "1e400": math.Inf(1), "88627.27": 88627.27} {
		if got, err := ParseFloat(s); err != nil || got != want {
			t.Errorf("ParseFloat(%q) = %v, %v", s, got, err)
		}
	}
	for _, s := range []string{"0x1p3", "abc", "1__0", ""} {
		if _, err := ParseFloat(s); err == nil {
			t.Errorf("ParseFloat(%q) accepted", s)
		}
	}
}

func TestRoundMeanMedianLines(t *testing.T) {
	if Round(2.675, 2) != 2.67 || Round(0.125, 2) != 0.12 || Round(4.1515, 3) != 4.152 {
		t.Error("Round")
	}
	if Mean([]float64{0.1, 0.2, 0.3}) != 0.2 {
		t.Errorf("Mean exact: %v", Mean([]float64{0.1, 0.2, 0.3}))
	}
	if Median([]float64{3, 1, 2}) != 2 || Median([]float64{4, 1, 2, 3}) != 2.5 {
		t.Error("Median")
	}
	got := SplitLines("a\r\nb\rc\u0085d\n\ne\n")
	want := []string{"a", "b", "c", "d", "", "e"}
	if len(got) != len(want) {
		t.Fatalf("SplitLines: %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("SplitLines: %q", got)
		}
	}
	if f := Fields(" a　b\x1cc "); len(f) != 3 {
		t.Errorf("Fields: %q", f)
	}
}
