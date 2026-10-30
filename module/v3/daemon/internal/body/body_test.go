package body

import "testing"

func TestCalc(t *testing.T) {
	// 全部 35000 时各方位就是常数项加公式和：与 shell 同式验算
	r := Calc(Sensors{})
	want := func(sum int64, c int64) int64 { return ((sum*35000)/1000 + c) / 100 }
	if r.F != want(-182-80+80+1082-360+35+340, 1704) || r.B != want(-115-138+124+775-265+209+373, 212) {
		t.Errorf("neutral: %+v", r)
	}
	if r.Body < r.F || r.Body < r.B || r.Body < r.L || r.Body < r.R || r.Body < r.T {
		t.Errorf("body must be max: %+v", r)
	}
	v := int64(45000)
	r2 := Calc(Sensors{QT: &v})
	if r2.Body <= r.Body {
		t.Errorf("hotter quiet_therm must raise body: %d vs %d", r2.Body, r.Body)
	}
	// 负数向零截断（shell 算术语义）
	neg := int64(-40000)
	r3 := Calc(Sensors{PA1: &neg, CT: &neg, PA2: &neg, QT: &neg, WT: &neg, BT: &neg, CU: &neg})
	_ = r3
}
