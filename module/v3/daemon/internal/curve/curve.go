// Package curve 实现曲线查表与频率换档位，语义逐条照抄 shell 版 run_core.sh
// 的 curve_lookup / curve_lookup_rt / curve_band / band_value / sof_v，以及 run_layer.sh 的
// tj_curve_eval 回差规则（v3 把同一回差规则用到 CPU 机身曲线与 GPU 曲线上）。
//
// 曲线文本是空白分隔的条目 "阈值:值"，按升序书写；温度 >= 阈值即命中，取最后一个命中的条目。
// 非法条目跳过；没有冒号的条目把整段同时当阈值和值（与 shell 的参数展开一致）。
package curve

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// Entry 是一条曲线条目的解析结果。
type Entry struct {
	Th int64
	V  int64
}

// 选档规则（充电、CPU、GPU 三条曲线相同）：每档温度是该档的上界。
// 条目按温度升序排列（同温度保留最后书写的一条），温度 <= 某档温度即用该档，取第一个满足的；
// 高于最后一档仍用最后一档，直到保险丝接手。返回档序号（1 起，按升序）与该档值；没有合法条目为 0。
// 序号随温度单调不减，回差可沿用"按 t+回差再判一次、取更紧者"的写法。
func ChargeBand(t int64, curve string) (int, int64) {
	es := Sorted(curve)
	if len(es) == 0 {
		return 0, 0
	}
	for i, e := range es {
		if t <= e.Th {
			return i + 1, e.V
		}
	}
	return len(es), es[len(es)-1].V
}

// ChargeBandValue 是 ChargeBand 档序号对应的值。
func ChargeBandValue(band int, curve string) (int64, bool) {
	es := Sorted(curve)
	if band < 1 || band > len(es) {
		return 0, false
	}
	return es[band-1].V, true
}

// ChargeBandTh 是 ChargeBand 档序号对应的温度上界。
func ChargeBandTh(band int, curve string) (int64, bool) {
	es := Sorted(curve)
	if band < 1 || band > len(es) {
		return 0, false
	}
	return es[band-1].Th, true
}

type point interface{ threshold() int64 }

func (e Entry) threshold() int64 { return e.Th }
func (r RT) threshold() int64    { return r.Th }

// sorted 先稳定排序，再用同温度的最后一项覆盖前面的项。
func sorted[T point](entries []T) []T {
	slices.SortStableFunc(entries, func(a, b T) int { return cmp.Compare(a.threshold(), b.threshold()) })
	out := entries[:0]
	for _, e := range entries {
		if n := len(out); n > 0 && out[n-1].threshold() == e.threshold() {
			out[n-1] = e
		} else {
			out = append(out, e)
		}
	}
	return out
}

// Sorted 返回充电或 GPU 曲线按温度升序排列的合法条目。
func Sorted(curve string) []Entry { return sorted(simpleEntries(curve)) }

// Cache 按曲线原文缓存选档所需的条目和温度上界，包括没有合法条目的结果。
type Cache[T point] struct {
	raw     string
	entries []T
	ths     []int64
}

func (c *Cache[T]) Get(raw string, parse func(string) []T) ([]T, []int64) {
	if raw != c.raw {
		c.entries = parse(raw)
		c.ths = make([]int64, len(c.entries))
		for i, e := range c.entries {
			c.ths[i] = e.threshold()
		}
		c.raw = raw
	}
	return c.entries, c.ths
}

// UpperIndex 是上界选档：ths 升序，返回第一个 t <= ths[i] 的下标；高于全部返回最后一档；空为 -1。
func UpperIndex(t int64, ths []int64) int {
	if len(ths) == 0 {
		return -1
	}
	for i, th := range ths {
		if t <= th {
			return i
		}
	}
	return len(ths) - 1
}

// UpperHyst 在 UpperIndex 上加降温回差：cur 为上一轮所在档的温度（0 表示无记录）。
// 升温越过档温立即进下一档；目标档比当前档更松时，按 t+hyst 再判一次，取两者中更紧的，但不超过当前档。
func UpperHyst(t, hyst, cur int64, ths []int64) int {
	b := UpperIndex(t, ths)
	if b < 0 || hyst <= 0 || cur == 0 {
		return b
	}
	m := -1
	for i, th := range ths {
		if th == cur {
			m = i
			break
		}
	}
	if m < 0 || b >= m {
		return b
	}
	b2 := UpperIndex(t+hyst, ths)
	if b2 > m {
		b2 = m
	}
	if b2 > b {
		b = b2
	}
	return b
}

func simpleEntries(curve string) []Entry {
	var out []Entry
	for _, e := range strings.Fields(curve) {
		th, vl := e, e
		if i := strings.IndexByte(e, ':'); i >= 0 {
			th, vl = e[:i], e[i+1:]
		}
		t, ok1 := digits(th)
		v, ok2 := digits(vl)
		if !ok1 || !ok2 {
			continue
		}
		out = append(out, Entry{t, v})
	}
	return out
}

// RT 是运行曲线一档：V0 性能核上限，V6 Prime 核上限；V6Set 为 false 表示跟随性能核同档位。
type RT struct {
	Th    int64
	V0    int64
	V6    int64
	V6Set bool
}

// LookupRT 等价于 curve_lookup_rt。单值条目为 0 时跳过（不当作不限制，也不触发交还）。
func LookupRT(t int64, curve string) (RT, bool) {
	return LookupRTEntries(t, rtEntries(curve))
}

// LookupRTEntries 在已解析的运行曲线条目中查表（语义同 LookupRT）。
func LookupRTEntries(t int64, ents []RT) (RT, bool) {
	var hit RT
	ok := false
	for _, e := range ents {
		if t >= e.Th {
			hit, ok = e, true
		}
	}
	return hit, ok
}

// RTEntries 按书写顺序解析运行曲线的合法条目（供调用方缓存，避免每轮重复解析）。
func RTEntries(curve string) []RT { return rtEntries(curve) }

// RTSorted 是运行曲线的合法条目（规则同 rtEntries），按温度升序、同温度保留最后书写的一条。
func RTSorted(curve string) []RT { return sorted(rtEntries(curve)) }

func rtEntries(curve string) []RT {
	var out []RT
	for _, e := range strings.Fields(curve) {
		th, rest := e, e
		if i := strings.IndexByte(e, ':'); i >= 0 {
			th, rest = e[:i], e[i+1:]
		}
		t, ok := digits(th)
		if !ok {
			continue
		}
		v0s, v6s := rest, ""
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			v0s, v6s = rest[:i], rest[i+1:]
		}
		v0, ok := digits(v0s)
		if !ok {
			continue
		}
		r := RT{Th: t, V0: v0}
		if v6s != "" {
			if v6, ok := digits(v6s); ok {
				r.V6, r.V6Set = v6, true
			}
		}
		if !r.V6Set && v0 == 0 {
			continue
		}
		out = append(out, r)
	}
	return out
}

// Thresholds 列出曲线里阈值合法的条目阈值（按书写顺序），供回差判定；与 tj_curve_eval 一致，
// 只要求阈值是数字，不看值是否合法。
func Thresholds(curve string) []int64 {
	var out []int64
	for _, e := range strings.Fields(curve) {
		th := e
		if i := strings.IndexByte(e, ':'); i >= 0 {
			th = e[:i]
		}
		if t, ok := digits(th); ok {
			out = append(out, t)
		}
	}
	return out
}

// HystThreshold 是 tj_curve_eval 的回差规则：cur 为上一轮记住的档阈值（0 表示无）。
// 升温立即进更严的档；目标档比当前档更松时，按 t+hyst 再判一次，取两者中更紧的，但不超过当前档。
// 返回这一轮应按哪个阈值评估曲线（0 表示不命中任何档）。
func HystThreshold(t, hyst, cur int64, ths []int64) int64 {
	var hitTh, hystTh int64
	for _, th := range ths {
		if t >= th {
			hitTh = th
		}
		if t+hyst >= th {
			hystTh = th
		}
	}
	if hitTh < cur && hystTh > hitTh {
		if hystTh <= cur {
			hitTh = hystTh
		} else {
			hitTh = cur
		}
	}
	return hitTh
}

// ParseTable 把标定表文本（空白分隔、降序频率）解析成整数表。
func ParseTable(s string) []int64 {
	var out []int64
	for _, f := range strings.Fields(s) {
		n, err := strconv.ParseInt(f, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, n)
	}
	return out
}

// StateOfFreq 等价于 sof_v：目标频率换冷却设备 state（表降序；取第一个 <= 目标的序号；
// 目标高于表首则 0；都高于目标则最后一档）。空表返回 -1（shell 下算术出错后的结果）。
func StateOfFreq(target int64, table []int64) int {
	if len(table) == 0 {
		return -1
	}
	if target >= table[0] {
		return 0
	}
	for i, f := range table {
		if f <= target {
			return i
		}
	}
	return len(table) - 1
}

func digits(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}
