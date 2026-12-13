// 设备脚本只在临时目录的模拟节点上执行。taskset 不运行任何负载、采样器或跟踪工具。
package scripttest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type device struct {
	t    *testing.T
	root string
}

func (d device) put(name, text string) {
	d.t.Helper()
	p := filepath.Join(d.root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		d.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text+"\n"), 0700); err != nil {
		d.t.Fatal(err)
	}
}

func (d device) expect(name, want string) {
	d.t.Helper()
	b, err := os.ReadFile(filepath.Join(d.root, name))
	if err != nil || strings.TrimSpace(string(b)) != want {
		d.t.Errorf("%s = %q，期望 %q，错误 %v", name, b, want, err)
	}
}

func (d device) script(script string) string {
	d.t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", script+".sh"))
	if err != nil {
		d.t.Fatal(err)
	}
	// 在副本里替换设备绝对路径，/dev/null 仍然使用宿主的空设备。
	replace := strings.NewReplacer("/sys/", d.root+"/sys/", "/data/", d.root+"/data/", "/dev/*/", d.root+"/dev/*/")
	return replace.Replace(string(src))
}

func (d device) run(script string, code int, env []string, args ...string) {
	d.t.Helper()
	d.put("run.sh", d.script(script))
	ctx, cancel := context.WithTimeout(d.t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", append([]string{"run.sh"}, args...)...)
	cmd.Dir = d.root
	cmd.Env = append([]string{"PATH=" + d.root + "/bin:" + os.Getenv("PATH")}, env...)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		d.t.Fatalf("%s 期望返回 %d，实际 %v：%s", script, code, err, out)
	}
}

const (
	policy   = "sys/devices/system/cpu/cpufreq/policy6/"
	thermal  = "sys/class/thermal/"
	battery  = "sys/class/power_supply/battery/temp"
	traceDir = "sys/kernel/tracing/instances/eta_lmh/"
)

func fixture(t *testing.T) device {
	d := device{t, t.TempDir()}
	d.put("bin/taskset", "#!/bin/sh\necho started >> ran")
	d.put("bin/sleep", "#!/bin/sh\nexit 0")
	d.put("bin/usleep", "#!/bin/sh\nkill -TERM \"$PPID\"")
	d.put(policy+"scaling_min_freq", "500")
	d.put(policy+"scaling_max_freq", "2000")
	d.put("sys/devices/virtual/thermal/thermal_message/dynamic_tj", "95000")
	d.put(thermal+"thermal_zone73/type", "cpu-0-0")
	d.put(thermal+"thermal_zone73/temp", "40000")
	d.put(thermal+"thermal_zone12/type", "cpu-1-0")
	d.put(thermal+"thermal_zone12/temp", "40000")
	d.put(battery, "340")
	d.put("sys/class/power_supply/usb/online", "0")
	d.put(traceDir+"tracing_on", "0")
	return d
}

func TestMatrix(t *testing.T) {
	for _, tc := range []struct {
		name, node, value string
		code              int
	}{
		{"正常", "", "", 0},
		{"后续步骤缺恢复值", policy + "scaling_min_freq", "", 1},
		{"冷却超时", thermal + "thermal_zone73/temp", "80000", 1},
		{"传感器失读", thermal + "thermal_zone12/temp", "bad", 1},
		{"缺少一簇", thermal + "thermal_zone12/type", "other", 1},
		{"电池失读", battery, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := fixture(t)
			if tc.node != "" {
				d.put(tc.node, tc.value)
			}
			d.run("lmh_matrix", tc.code, nil, "out", "first:0:idle:1 second:0:idle:1:1000", "62000", "2")
			if tc.code == 0 {
				d.expect("ran", "started\nstarted")
			} else if _, err := os.Stat(d.root + "/ran"); !os.IsNotExist(err) {
				t.Fatal("前置检查失败后仍启动了步骤")
			}
		})
	}
}

func TestStepCleanup(t *testing.T) {
	d := fixture(t)
	d.run("lmh_step", 130, []string{"FIXF=1000"}, "out", "step", "0", "idle", "1")
	d.expect(policy+"scaling_min_freq", "500")
	d.expect(policy+"scaling_max_freq", "2000")
	d.expect(traceDir+"tracing_on", "0")
	d.expect(traceDir+"set_event", "")
	d.put(battery, "bad")
	d.put(traceDir+"tracing_on", "untouched")
	d.run("lmh_step", 1, []string{"FIXF=1000"}, "out", "failed", "0", "idle", "1")
	d.expect(traceDir+"tracing_on", "untouched")
}

func TestCalibrationCleanup(t *testing.T) {
	d := fixture(t)
	const vote = "dev/random/other/business-votable/curr_max/"
	d.put(vote+"status", "effective=test")
	d.put(vote+"force_active", "0")
	d.put(vote+"force_val", "1700")
	d.put("sys/class/power_supply/usb/online", "1")
	d.put("bin/sleep", "#!/bin/sh\nif [ \"$1\" = 12 ]; then kill -TERM \"$PPID\"; fi")
	d.run("calib_forceval", 130, nil)
	d.expect(vote+"force_active", "0")
	d.expect(vote+"force_val", "1700")
	d.put(thermal+"thermal_message/cpu_nolimit_temp", "42000")
	d.put(thermal+"cooling_device88/type", "cpu-cluster0")
	d.put(thermal+"cooling_device88/cur_state", "3")
	d.put(thermal+"cooling_device88/max_state", "9")
	d.put("bin/sleep", "#!/bin/sh\nif [ \"$1\" = 0.3 ]; then kill -TERM \"$PPID\"; fi")
	d.run("cdef_map", 130, nil)
	d.expect(thermal+"cooling_device88/cur_state", "3")
	d.expect(thermal+"thermal_message/cpu_nolimit_temp", "42000")
}

func TestVoteAppearsAfterStart(t *testing.T) {
	d := fixture(t)
	d.put("bin/dmesg", "#!/bin/sh\nexit 0")
	d.put("bin/pidof", "#!/bin/sh\nexit 0")
	d.put("data/local/tmp/eta/charge_ring_observe.sh", "exit 0")
	d.put("bin/sleep", `#!/bin/sh
if [ -d dev ]; then
  touch out/STOP
else
  mkdir -p dev/test/new/business-votable/curr_max
  echo 'effective=TEST type=Min v=31' > dev/test/new/business-votable/curr_max/status
fi`)
	d.run("charge_only_observe", 0, nil, "out", "60")
	if _, err := os.Stat(d.root + "/out/votables.log"); !os.IsNotExist(err) {
		t.Fatal("台账不存在时不应枚举根目录")
	}
	b, err := os.ReadFile(d.root + "/out/samples.csv")
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if err != nil || len(lines) != 3 || strings.Contains(lines[1], "TEST:31") || !strings.Contains(lines[2], "TEST:31") {
		t.Fatalf("晚挂载台账未恢复采样，%v %s", err, b)
	}
}

func TestGuardStopsBeforeFirstWrite(t *testing.T) {
	d := fixture(t)
	for i, zone := range []string{"thermal_zone40", "thermal_zone50"} {
		dir := thermal + zone
		d.put(dir+"/type", []string{"cpu-hw-trip-0", "cpu-hw-trip-1"}[i])
		d.put(dir+"/trip_point_0_temp", "95000")
	}
	d.put("data/local/tmp/eta/trip_kprobe.sh", "echo invoked > probe")
	d.put(battery, "bad")
	d.run("trip_guard_observe", 1, nil, "out", "1", "100000")
	if _, err := os.Stat(d.root + "/probe"); !os.IsNotExist(err) {
		t.Fatal("电池温度失读时不应启动跟踪")
	}
	d.put(battery, "340")
	d.put("bin/pidof", "#!/bin/sh\nexit 0")
	d.put("data/local/tmp/eta/trip_kprobe.sh", `case "$1" in
 start) echo bad > sys/class/power_supply/battery/temp
        echo 90000 > sys/class/thermal/thermal_zone40/trip_point_0_temp;;
 stop) echo stopped > probe;;
esac`)
	d.run("trip_guard_observe", 1, nil, "out", "1", "100000")
	d.expect("probe", "stopped")
	d.expect(thermal+"thermal_zone40/trip_point_0_temp", "90000")
}

func TestGPUInterruptedBeforeLoad(t *testing.T) {
	d := fixture(t)
	d.put("sys/class/kgsl/mock/gpuclk", "1000000")
	d.put(thermal+"cooling_device71/type", "gpu")
	d.put(thermal+"cooling_device71/cur_state", "5")
	d.put("bin/sleep", "#!/bin/sh\nkill -TERM \"$PPID\"")
	d.put("bin/pkill", "#!/bin/sh\ntouch global-kill")
	d.run("gpu_load", 130, nil, "-o", "out", "-c", "2", "-n", "0", "-r", "0", "-s", "0")
	d.expect(thermal+"cooling_device71/cur_state", "5")
	if _, err := os.Stat(d.root + "/global-kill"); !os.IsNotExist(err) {
		t.Fatal("不应按名称清理进程")
	}
}

func TestLoadHelpers(t *testing.T) {
	d := fixture(t)
	const work = "data/local/tmp/thermal_work/"
	const gpu = thermal + "cooling_device12/cur_state"
	d.put(thermal+"cooling_device12/type", "gpu")
	d.put(thermal+"cooling_device6/type", "gpu")
	d.put(gpu, "4")
	d.put("sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq", "1000")
	d.put(work+"load_cpu.sh", "exit 0")
	d.run("perf_probe", 1, nil)
	d.expect(gpu, "4")
	d.expect(policy+"scaling_max_freq", "2000")
	d.put(work+"load_common.sh", d.script("load_common"))
	d.run("perf_probe", 1, nil)
	d.expect(gpu, "4")
	d.expect(policy+"scaling_max_freq", "2000")
	// 只替换忙循环，走真实的启动确认、停止请求和占用记录清理。
	manager := d.script("load_cpu")
	const spin = `( while [ ! -f "$STOP" ] && [ -d "/proc/$$" ]; do :; done ) &`
	if !strings.Contains(manager, spin) {
		t.Fatal("找不到负载循环，拒绝启动")
	}
	d.put(work+"load_cpu.sh", strings.Replace(manager, spin, "/bin/sleep 3 &", 1))
	d.put("bin/sleep", `#!/bin/sh
if [ "$1" = 0.1 ] || [ "$1" = 2 ]; then exec /bin/sleep 0.01; fi
cat sys/class/thermal/cooling_device12/cur_state > selected
kill -TERM "$PPID"`)
	d.run("perf_probe", 3, nil)
	d.expect("selected", "0")
	if _, err := os.Stat(d.root + "/" + work + "load.pids"); !os.IsNotExist(err) {
		t.Fatal("管理器未清理占用标记")
	}
	d.expect(gpu, "4")
	d.expect(policy+"scaling_max_freq", "2000")
}

func TestStepRequiresCoreSensor(t *testing.T) {
	d := fixture(t)
	d.put(thermal+"thermal_zone12/type", "cpullc-1-0")
	d.put(traceDir+"tracing_on", "untouched")
	d.run("lmh_step", 1, nil, "out", "cache", "0", "idle", "1")
	d.expect(traceDir+"tracing_on", "untouched")
}

func TestStepAbortBeforeEnforce(t *testing.T) {
	d := fixture(t)
	// 初检后、首次写入前模拟系统调低上限，并使第二次检查失败。
	d.put("bin/sed", `#!/bin/sh
echo 1600 > sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq
echo bad > sys/class/power_supply/battery/temp`)
	d.run("lmh_step", 1, []string{"FIXF=1000"}, "out", "abort", "0", "idle", "1")
	d.expect(policy+"scaling_max_freq", "1600")
	d.expect(traceDir+"tracing_on", "0")
}

func TestStopDoesNotReleaseLiveManager(t *testing.T) {
	d := fixture(t)
	const work = "data/local/tmp/thermal_work/"
	// 测试进程模拟仍在执行退出清理的管理器。停止命令只许写停止请求。
	owner := strconv.Itoa(os.Getpid())
	d.put(work+"load.pids", owner)
	d.run("load_cpu", 1, nil, "stop")
	d.expect(work+"load.pids", owner)
	d.expect(work+"load.stop."+owner, "")
	d.put(work+"load.pids", "999999999")
	d.run("load_cpu", 0, nil, "stop")
	if _, err := os.Stat(d.root + "/" + work + "load.pids"); !os.IsNotExist(err) {
		t.Fatal("未清理失效的管理器记录")
	}
}

func TestRecorderIgnoresSignal(t *testing.T) {
	d := fixture(t)
	d.put("sys/class/kgsl/mock/gpuclk", "1000000")
	d.put(thermal+"cooling_device71/type", "gpu")
	d.put(thermal+"cooling_device71/cur_state", "5")
	// 模拟录屏进程忽略 TERM，等待它就绪后再让脚本退出。
	d.put("bin/screenrecord", `#!/bin/sh
trap '' TERM
echo "$$" > recorder
exec /bin/sleep 3`)
	d.put("bin/sleep", `#!/bin/sh
case "$1" in
 3) while [ ! -s recorder ]; do /bin/sleep 0.01; done; kill -TERM "$PPID";;
 0.1) cat sys/class/thermal/cooling_device71/cur_state > restored;;
esac`)
	d.run("gpu_load", 130, nil, "-o", "out", "-c", "2", "-n", "0", "-r", "1", "-s", "0")
	d.expect("restored", "5")
	b, err := os.ReadFile(d.root + "/recorder")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/proc/" + strings.TrimSpace(string(b))); !os.IsNotExist(err) {
		t.Fatal("录屏替身未回收")
	}
}
