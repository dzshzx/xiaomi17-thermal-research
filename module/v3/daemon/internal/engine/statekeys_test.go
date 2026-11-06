package engine

import (
	"slices"
	"testing"
)

// state.txt 的前 61 个键与 v2（shell 版，v2.0.14）逐个相同、顺序相同：WebUI 与外部读者按键名解析，
// 从 v2 原地升级后旧页面也要能读。清单取自 2026-11-06 删除前的 module/v2/run.sh 状态生成段。
func TestStateKeysKeepV2Prefix(t *testing.T) {
	v2 := []string{
		"ts", "ts_epoch", "mode", "body", "dirs", "sensors", "rt_enable", "rt_active", "rt_desc",
		"trip_src", "nolimit", "cdev0", "cdev1", "gpu_enable", "gpu_active", "gpu_desc", "gpu_cdev",
		"gpu_max", "p0_max", "p0_min", "p6_max", "p6_min", "ch_enable", "ch_mode", "ch_band", "batt",
		"tdie", "usb", "ch_effective", "usb_uv", "usb_ua", "bat_ua", "cp_vbus", "cp_ibus", "wtr",
		"wctrl", "conf_sha", "boost_enable", "boost", "sconfig", "trip", "layer", "layer_set",
		"layer_reload", "gpu_stock_off", "chg_stock_off", "fuse_cpu_keep", "tj_cpu", "tjc_th",
		"tj_layer", "tj_target", "tj_state", "tj_sensor", "tj_max", "tj_guard", "dyntj", "hwtrip",
		"gpu_trip", "nolimit_bind", "trip_bad", "trip_fixes",
	}
	if len(v2) != 61 {
		t.Fatalf("v2 清单应为 61 个键，实为 %d", len(v2))
	}
	if got := StateKeys(); len(got) < len(v2) || !slices.Equal(got[:len(v2)], v2) {
		t.Errorf("state.txt 前 %d 个键与 v2 不同：\n got %v\nwant %v", len(v2), got[:min(len(got), len(v2))], v2)
	}
}
