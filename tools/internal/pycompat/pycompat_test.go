package pycompat

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestObjJSON(t *testing.T) {
	o := NewObj("b", 1, "a", []any{1.5, "é<\n", nil, true}, "e", NewObj(), "l", []int{}, "n", (*Obj)(nil))
	o.Set("b", 2)
	var buf bytes.Buffer
	if err := WriteJSON(&buf, o, "  "); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), "{\n  \"b\": 2,\n  \"a\": [\n    1.5,\n    \"é<\\n\",\n    null,\n    true\n  ],\n  \"e\": {},\n  \"l\": [],\n  \"n\": null\n}\n"; got != want {
		t.Errorf("indent:\n%s\nwant\n%s", got, want)
	}
	// json.Marshal escapes < even inside an Obj; WriteJSON above does not.
	if got, _ := json.Marshal(o); bytes.ContainsRune(got, '<') || !SameJSON(got, buf.Bytes()) {
		t.Errorf("json.Marshal: %s", got)
	}
	if _, err := json.Marshal(NewObj("x", NewObj("y", math.NaN()))); err == nil || !strings.Contains(err.Error(), "NaN") {
		t.Errorf("NaN: %v", err)
	}
	v, err := Decode([]byte(`{"z": 1, "a": [2.50, -0]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(v); string(got) != `{"z":1,"a":[2.50,-0]}` {
		t.Errorf("decode round trip: %s", got)
	}
	if !SameJSON([]byte(`{"a": [1.0, "x"], "b": null}`), []byte(`{"b":null,"a":[1,"x"]}`)) || SameJSON([]byte(`[1]`), []byte(`[1.5]`)) {
		t.Error("SameJSON")
	}
}

func TestParse(t *testing.T) {
	for s, want := range map[string]int64{"12": 12, " -3\n": -3, "+7": 7} {
		if got, err := ParseInt(s); err != nil || got != want {
			t.Errorf("ParseInt(%q) = %d, %v", s, got, err)
		}
	}
	for _, s := range []string{"", "1.5", "4e4", "1_000", "0x10", "12x", "-", "١٢", "99999999999999999999"} {
		if _, err := ParseInt(s); err == nil {
			t.Errorf("ParseInt(%q) accepted", s)
		}
	}
	for s, want := range map[string]float64{" 1.5": 1.5, "-inf": math.Inf(-1), "88627.27\n": 88627.27, "4e4": 40000} {
		if got, err := ParseFloat(s); err != nil || got != want {
			t.Errorf("ParseFloat(%q) = %v, %v", s, got, err)
		}
	}
	for _, s := range []string{"abc", "0x", ""} {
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
