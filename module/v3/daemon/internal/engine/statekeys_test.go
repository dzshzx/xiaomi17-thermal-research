package engine

import (
	"slices"
	"testing"
)

// scripts/ 下的观察脚本在手机上按键名读 state.txt：键被改名或删掉时它们只会静默读成空值或 NA。
// 脚本改了读取的键要同步改这里。
func TestStateKeysReadByScripts(t *testing.T) {
	used := map[string][]string{
		"lmh_monitor.sh":    {"body"},
		"stale_observe.sh":  {"ts_epoch", "layer", "layer_reload"},
		"module_observe.sh": {"ts", "mode", "rt_active", "rt_desc", "gpu_active", "ch_mode", "trip_src", "trip", "body"},
	}
	keys := StateKeys()
	for script, ks := range used {
		for _, k := range ks {
			if !slices.Contains(keys, k) {
				t.Errorf("scripts/%s 读取的 state.txt 键 %q 不在 stateKeys 里", script, k)
			}
		}
	}
}
