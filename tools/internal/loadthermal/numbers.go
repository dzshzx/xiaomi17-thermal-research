package loadthermal

import (
	"math"
	"math/big"
	"slices"
	"strconv"
)

// 汇总结果均按下列规则进行舍入、求均值与取中位数；data/load-thermal 下归档的汇总数据
// 也采用完全相同的计算规则。

// round 按精确二进制值将 x 舍入到 n 位小数，采用四舍六入五成双（奇进偶舍）：
// 2.675 的二进制表示略小于 2.675，因此舍入为 2.67；0.125 为精确值，因此舍入为 0.12。
func round(x float64, n int) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	f, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', n, 64), 64)
	return f
}

// mean 对 xs 的精确和除以元素个数，最后再舍入为 float64（例如 0.1、0.2 与 0.3 的均值精确为 0.2）。
func mean(xs []float64) float64 {
	sum := new(big.Rat)
	for _, x := range xs {
		sum.Add(sum, new(big.Rat).SetFloat64(x))
	}
	sum.Quo(sum, new(big.Rat).SetInt64(int64(len(xs))))
	f, _ := sum.Float64()
	return f
}

// median 返回 xs 的中位数；元素个数为偶数时返回中间两数的平均值。
func median(xs []float64) float64 {
	s := slices.Clone(xs)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
