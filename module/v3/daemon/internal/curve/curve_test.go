package curve

import (
	"fmt"
	"strings"
	"testing"
)

func TestLookupBand(t *testing.T) {
	c := "400:8000 450:5000 480:0 x:1 500:abc 520"
	if v, ok := Lookup(399, c); ok || v != 0 {
		t.Errorf("below first: %d %v", v, ok)
	}
	if v, ok := Lookup(450, c); !ok || v != 5000 {
		t.Errorf("450: %d %v", v, ok)
	}
	if v, ok := Lookup(490, c); !ok || v != 0 {
		t.Errorf("zero band: %d %v", v, ok)
	}
	if v, ok := Lookup(520, c); !ok || v != 520 { // 没有冒号：整段同时作阈值与值
		t.Errorf("no colon: %d %v", v, ok)
	}
	if b, v := Band(455, c); b != 2 || v != 5000 {
		t.Errorf("Band = %d %d", b, v)
	}
	if b, _ := Band(100, c); b != 0 {
		t.Errorf("Band below = %d", b)
	}
	if v, ok := BandValue(3, c); !ok || v != 0 {
		t.Errorf("BandValue 3 = %d %v", v, ok)
	}
	if _, ok := BandValue(9, c); ok {
		t.Error("BandValue out of range")
	}
}

func TestLookupRT(t *testing.T) {
	c := "420:3187200/4262400 460:2745600 500:0 540:0/2880000 560:1000/x bad"
	r, ok := LookupRT(430, c)
	if !ok || r.V0 != 3187200 || !r.V6Set || r.V6 != 4262400 {
		t.Errorf("420 band: %+v %v", r, ok)
	}
	r, _ = LookupRT(470, c)
	if r.V0 != 2745600 || r.V6Set {
		t.Errorf("follow: %+v", r)
	}
	r, _ = LookupRT(510, c) // 500:0 单值零档跳过，仍是 460 档
	if r.Th != 460 {
		t.Errorf("single zero skipped: %+v", r)
	}
	r, _ = LookupRT(550, c)
	if r.V0 != 0 || !r.V6Set || r.V6 != 2880000 {
		t.Errorf("explicit zero: %+v", r)
	}
	r, _ = LookupRT(570, c) // Prime 非数字：当作跟随
	if r.Th != 560 || r.V6Set || r.V0 != 1000 {
		t.Errorf("bad v6: %+v", r)
	}
	if _, ok := LookupRT(100, c); ok {
		t.Error("below first must miss")
	}
}

func TestHystThreshold(t *testing.T) {
	ths := Thresholds("420:1 460:2 500:3")
	if len(ths) != 3 {
		t.Fatalf("Thresholds = %v", ths)
	}
	// 升温：立即进档
	if th := HystThreshold(465, 20, 420, ths); th != 460 {
		t.Errorf("up = %d", th)
	}
	// 降温到 455：按 455+20=475 仍在 460 档，保持
	if th := HystThreshold(455, 20, 460, ths); th != 460 {
		t.Errorf("hold = %d", th)
	}
	// 降到 439：439+20=459 < 460，放宽到 420 档
	if th := HystThreshold(439, 20, 460, ths); th != 420 {
		t.Errorf("release = %d", th)
	}
	// 回差 0 等于无回差
	if th := HystThreshold(455, 0, 460, ths); th != 420 {
		t.Errorf("no hyst = %d", th)
	}
	// 当前档不存在于曲线（曲线被改）：不超过当前档
	if th := HystThreshold(455, 20, 440, ths); th != 440 {
		t.Errorf("cap at cur = %d", th)
	}
	if th := HystThreshold(100, 20, 0, ths); th != 0 {
		t.Errorf("none = %d", th)
	}
}

func TestStateOfFreq(t *testing.T) {
	tb := ParseTable("3628800 3513600 3340800 2745600 ")
	cases := []struct {
		target int64
		want   int
	}{{4000000, 0}, {3628800, 0}, {3600000, 1}, {3513600, 1}, {3000000, 3}, {2745600, 3}, {1000, 3}}
	for _, c := range cases {
		if got := StateOfFreq(c.target, tb); got != c.want {
			t.Errorf("StateOfFreq(%d) = %d want %d", c.target, got, c.want)
		}
	}
	if StateOfFreq(1, nil) != -1 {
		t.Error("empty table")
	}
}

func TestChargeBand(t *testing.T) {
	c := "450:5000 400:8000 x:1 480:0 450:6000"
	// 升序、同温度取最后书写：400:8000 450:6000 480:0
	for _, k := range []struct {
		t    int64
		band int
		v    int64
	}{{100, 1, 8000}, {400, 1, 8000}, {401, 2, 6000}, {450, 2, 6000}, {451, 3, 0}, {480, 3, 0}, {900, 3, 0}} {
		if b, v := ChargeBand(k.t, c); b != k.band || v != k.v {
			t.Errorf("ChargeBand(%d) = %d %d, want %d %d", k.t, b, v, k.band, k.v)
		}
	}
	if v, ok := ChargeBandValue(2, c); !ok || v != 6000 {
		t.Errorf("ChargeBandValue 2 = %d %v", v, ok)
	}
	if _, ok := ChargeBandValue(4, c); ok {
		t.Error("ChargeBandValue out of range")
	}
	if b, _ := ChargeBand(400, "bad x:y"); b != 0 {
		t.Errorf("no valid entry = %d", b)
	}
	// 档序号随温度单调不减（回差依赖这一点）
	prev := 0
	for T := int64(0); T < 1000; T++ {
		b, _ := ChargeBand(T, c)
		if b < prev {
			t.Fatalf("band decreased at %d", T)
		}
		prev = b
	}
}

func TestUpperIndexHyst(t *testing.T) {
	ths := []int64{420, 460, 500}
	for _, k := range []struct {
		t    int64
		want int
	}{{100, 0}, {420, 0}, {421, 1}, {460, 1}, {461, 2}, {500, 2}, {900, 2}} {
		if got := UpperIndex(k.t, ths); got != k.want {
			t.Errorf("UpperIndex(%d) = %d, want %d", k.t, got, k.want)
		}
	}
	if UpperIndex(400, nil) != -1 {
		t.Error("empty must be -1")
	}
	// 当前在 500 档（下标 2），回差 20：降到 480 仍在 500 档，降到 440 才回 460 档
	for _, k := range []struct {
		t    int64
		want int
	}{{480, 2}, {441, 2}, {440, 1}, {300, 0}, {510, 2}} {
		if got := UpperHyst(k.t, 20, 500, ths); got != k.want {
			t.Errorf("UpperHyst(%d) = %d, want %d", k.t, got, k.want)
		}
	}
	if got := UpperHyst(300, 20, 0, ths); got != 0 {
		t.Errorf("no memory = %d", got)
	}
	if got := UpperHyst(300, 0, 500, ths); got != 0 {
		t.Errorf("hyst 0 = %d", got)
	}
	if got := UpperHyst(300, 20, 999, ths); got != 0 { // 记忆的阈值不在曲线中：不套回差
		t.Errorf("unknown memory = %d", got)
	}
}

func TestRTSorted(t *testing.T) {
	es := RTSorted("500:1000 420:0/0 460:2000 500:900/800 480:0")
	var o []string
	for _, e := range es {
		o = append(o, fmt.Sprintf("%d:%d/%d/%v", e.Th, e.V0, e.V6, e.V6Set))
	}
	if s := strings.Join(o, " "); s != "420:0/0/true 460:2000/0/false 500:900/800/true" {
		t.Errorf("RTSorted = %s", s)
	}
}
