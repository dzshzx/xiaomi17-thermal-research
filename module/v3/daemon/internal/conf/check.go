package conf

import (
	"errors"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/curve"
)

// Check 是写入前校验（ctl apply / set）：非法时返回与 v2 ctl.sh 相同措辞的原因。
func Check(key, value string) error {
	if key == "" || strings.ContainsFunc(key, func(r rune) bool { return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') }) {
		return errors.New("配置项名只能是大写字母、数字和下划线")
	}
	if !IsKey(key) {
		return errors.New("未知配置项 " + key)
	}
	if strings.ContainsAny(value, "\"$`\\\n\r") {
		return errors.New(key + " 含非法字符（引号、$、反引号、反斜杠或换行）")
	}
	return checkValue(key, value)
}

// checkValue 按键校验值：开关只能是 0/1，曲线按字符集，芯片阈值按范围，其余为非负整数。
func checkValue(key, value string) error {
	switch key {
	case "ENABLE", "RUNTIME_ENABLE", "BOOST_ENABLE", "CHARGE_ENABLE", "CHARGE_CLAMP", "REARM_ENABLE",
		"TJ_LAYER", "GPU_STOCK_OFF", "GPU_ENABLE", "CHG_STOCK_OFF", "FUSE_CPU_KEEP":
		if value != "0" && value != "1" {
			return errors.New(key + " 只能是 0 或 1")
		}
	case "RUNTIME_CURVE":
		if value == "" || !curveChars(value, true) {
			return errors.New("曲线格式非法（应为 数字:数字 或 数字:数字/数字，空格分隔）")
		}
	case "TJ_CURVE":
		if !curveChars(value, true) {
			return errors.New("曲线格式非法（应为 数字:数字 或 数字:数字/数字，空格分隔）")
		}
	case "CHARGE_CURVE", "GPU_CURVE":
		if !curveChars(value, false) {
			return errors.New("曲线格式非法（应为 数字:数字，空格分隔）")
		}
		if key == "CHARGE_CURVE" && len(curve.Sorted(value)) == 0 {
			return errors.New("充电曲线至少需要一档")
		}
	case "TJ_TARGET":
		n, ok := parseUint(value)
		if !ok {
			return errors.New("数值非法（m°C 整数）")
		}
		if !(n >= 80000 && n <= 105000) {
			return errors.New("范围 80000..105000")
		}
	case "TJ_GUARD":
		n, ok := parseUint(value)
		if !ok {
			return errors.New("数值非法（m°C 整数）")
		}
		if !(n > 80000 && n <= 115000) {
			return errors.New("范围 80001..115000")
		}
	default:
		if _, ok := parseUint(value); !ok {
			return errors.New(key + " 数值非法（非负整数）")
		}
	}
	return nil
}

// IsKey 判断是否为已知配置项。
func IsKey(key string) bool {
	for _, k := range Keys {
		if k == key {
			return true
		}
	}
	return false
}

func curveChars(v string, slash bool) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c >= '0' && c <= '9' || c == ':' || c == ' ' || (slash && c == '/') {
			continue
		}
		return false
	}
	return true
}
