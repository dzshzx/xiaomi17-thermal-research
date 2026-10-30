// Package body 合成机身体感温度：五个方位各一条线性公式，取最大值。
// 权重来自原厂 normal 场景的 [VIRTUAL-SENSOR-FORMULA-*]，全设备唯一、与场景无关。
// 无效传感器用 35000（35.0°C）中性值兜底；公式在 m°C 域计算，对外换算成 0.1°C。
package body

// Sensors 是七个机身传感器的读数，nil 表示本轮读不到。
type Sensors struct {
	PA1, CT, PA2, QT, WT, BT, CU *int64
}

// Result 是体感温度与五个方位（0.1°C）。
type Result struct {
	Body          int64
	F, B, L, R, T int64
}

const neutral = 35000

func or(p *int64) int64 {
	if p == nil {
		return neutral
	}
	return *p
}

// Calc 等价于 shell 的 calc_body（整数除法与 shell 相同，向零截断）。
func Calc(s Sensors) Result {
	p1, ct, p2, qt, wt, bt, cu := or(s.PA1), or(s.CT), or(s.PA2), or(s.QT), or(s.WT), or(s.BT), or(s.CU)
	f := (-182*p1-80*ct+80*p2+1082*qt-360*wt+35*bt+340*cu)/1000 + 1704
	b := (-115*p1-138*ct+124*p2+775*qt-265*wt+209*bt+373*cu)/1000 + 212
	l := (-215*p1-3*ct+516*p2+866*qt-369*wt-30*bt+82*cu)/1000 + 3779
	r := (-130*p1-99*ct+48*p2+1140*qt-318*wt+30*bt+251*cu)/1000 + 1191
	t := (-195*p1-13*ct+350*p2+1065*qt-356*wt-74*bt+84*cu)/1000 + 3290
	m := f
	for _, x := range []int64{b, l, r, t} {
		if x > m {
			m = x
		}
	}
	return Result{Body: m / 100, F: f / 100, B: b / 100, L: l / 100, R: r / 100, T: t / 100}
}
