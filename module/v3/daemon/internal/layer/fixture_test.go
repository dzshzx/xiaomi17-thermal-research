package layer

// 离线测试样本：照 scripts/test_tj_layer.py 的 fixture() / prelude() / tail() 搭建。
// 临时目录代替 /odm/etc、/data/vendor/thermal/config、thermal_message/dynamic_tj 与 thermal zone；
// `setprop`、`pidof`、`chattr`、`restorecon`、`chown`、`sleep` 由 fakeSys 代替，绝不碰真实 sysfs。

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

type fakeLog struct{ lines []string }

func (f *fakeLog) Logf(format string, args ...any) {
	f.lines = append(f.lines, fmt.Sprintf(format, args...))
}

// errKilled 模拟 shell 测试里的 `kill -TERM $$`：在打桩命令里抛出，由 untilKill 接住。
var errKilled = errors.New("killed")

// fakeSys 对应 prelude 的打桩：setprop 往 restarts 记一行，pidof 输出 restarts 的行数。
type fakeSys struct {
	clock      *int64
	restarts   int    // restarts 文件的行数
	spOK       bool   // SPOK：setprop 让服务换 PID；false 对应 SPFAIL / SPCNT（服务不重启）
	spCalls    int    // SPCNT 的 sp 计数
	sleeps     int    // SPCNT 的 sl 计数
	onSetprop  func() // 在 setprop 里被结束（KILL）
	restorecon []string
	chattr     []string
	chown      []string
}

func (s *fakeSys) ThermaldPIDs() []int   { return []int{s.restarts} }
func (s *fakeSys) ThermaldToken() string { return itoa(int64(s.restarts)) }
func (s *fakeSys) Setprop(key, val string) error {
	s.spCalls++
	if s.onSetprop != nil {
		s.onSetprop()
	}
	if s.spOK {
		s.restarts++
	}
	return nil
}
func (s *fakeSys) Restorecon(dir string) { s.restorecon = append(s.restorecon, dir) }
func (s *fakeSys) SleepHalfSecond()      { s.sleeps++ }
func (s *fakeSys) Uptime() int64         { return *s.clock }
func (s *fakeSys) Chattr(p string)       { s.chattr = append(s.chattr, p) }
func (s *fakeSys) Chown(p string)        { s.chown = append(s.chown, p) }

type fx struct {
	t     *testing.T
	d     string
	l     *Layer
	sys   *fakeSys
	log   *fakeLog
	cfg   *conf.Config
	in    TJInputs
	clock int64
	stepS int64
}

func shaHex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func newFx(t *testing.T) *fx {
	t.Helper()
	batchFail = false
	d := t.TempDir()
	f := &fx{t: t, d: d, clock: 1000, stepS: 2}
	for _, sub := range []string{"mod/thermal", "odm", "dst", "data", "tm", "z/cpu", "z/gpu", "z/hw"} {
		f.mkdir(sub)
	}
	type pf struct{ name, src, out string }
	sets := map[string][]pf{
		"thermal":       {{"thermal-normal.conf", "stock-normal", "layer-normal"}, {"thermal-camera.conf", "stock-camera", "layer-camera"}},
		"thermal-nogpu": {{"thermal-normal.conf", "stock-normal", "layer-normal-nogpu"}, {"thermal-camera.conf", "stock-camera", "layer-camera"}},
		"thermal-nochg": {{"thermal-normal.conf", "stock-normal", "layer-normal-nochg"}, {"thermal-camera.conf", "stock-camera", "layer-camera"}},
		"thermal-nogpu-nochg": {{"thermal-normal.conf", "stock-normal", "layer-normal-nogpu-nochg"},
			{"thermal-camera.conf", "stock-camera", "layer-camera"}},
	}
	for set, files := range sets {
		f.mkdir("mod/" + set)
		var man strings.Builder
		for _, x := range files {
			f.write("odm/"+x.name, x.src)
			f.write("mod/"+set+"/"+x.name, x.out)
			fmt.Fprintf(&man, "%s %s %s\n", x.name, shaHex([]byte(x.src)), shaHex([]byte(x.out)))
		}
		f.write("mod/"+set+"/manifest.txt", man.String())
	}
	f.write("tm/dynamic_tj", "95000\n")
	f.write("z/cpu/temp", "60000\n")
	f.write("z/gpu/temp", "55000\n")
	f.write("z/hw/temp", "95000\n")
	f.write("z/gpu/trip_point_2_temp", "95000\n")
	cfg := conf.Defaults()
	f.cfg = &cfg
	f.sys = &fakeSys{clock: &f.clock, spOK: true}
	f.log = &fakeLog{}
	f.in = TJInputs{Enable: true}
	f.newLayer()
	return f
}

// newLayer 建一个全新的 Layer（prelude + tail 的初始状态）。
func (f *fx) newLayer() {
	e := paths.Env{Data: f.p("data"), ModDir: f.p("mod"), LayerDst: f.p("dst"), LayerOdm: f.p("odm"), LayerPeer: f.p("peer")}
	f.l = New(e, f.log, f.sys, f.cfg)
	f.l.DynTJPath = f.p("tm/dynamic_tj")
	f.l.tj.zones = []string{f.p("z/cpu/temp"), f.p("z/gpu/temp")}
}

// newDaemon 对应 NEWD：模拟新守护进程，内存状态全部丢失，只剩数据目录，再重新读取待恢复。
func (f *fx) newDaemon() {
	f.newLayer()
	f.l.PendLoad()
}

func (f *fx) p(rel string) string { return filepath.Join(f.d, rel) }
func (f *fx) mkdir(rel string) {
	if err := os.MkdirAll(f.p(rel), 0o755); err != nil {
		f.t.Fatal(err)
	}
}
func (f *fx) write(rel, s string) {
	if err := os.WriteFile(f.p(rel), []byte(s), 0o644); err != nil {
		f.t.Fatal(err)
	}
}
func (f *fx) rm(rel string) {
	if err := os.Remove(f.p(rel)); err != nil {
		f.t.Fatal(err)
	}
}
func (f *fx) rmrf(rel string) { _ = os.RemoveAll(f.p(rel)) }
func (f *fx) mv(a, b string) {
	if err := os.Rename(f.p(a), f.p(b)); err != nil {
		f.t.Fatal(err)
	}
}

// cat 等价于 $(cat 文件)：去掉末尾换行。
func (f *fx) cat(rel string) string {
	b, _ := os.ReadFile(f.p(rel))
	return strings.TrimRight(string(b), "\n")
}
func (f *fx) exists(rel string) bool { _, err := os.Stat(f.p(rel)); return err == nil }
func (f *fx) yn(rel string) string {
	if isFile(f.p(rel)) {
		return "y"
	}
	return "n"
}

// manY 等价于 $([ -f man ] && echo y)；manYN 等价于 ... && echo y || echo n。
func (f *fx) manY() string {
	if isFile(f.p("data/layer.manifest")) {
		return "y"
	}
	return ""
}
func (f *fx) manYN() string { return f.yn("data/layer.manifest") }

// ls 等价于 ls（不含隐藏名），lsA 等价于 ls -A。
func (f *fx) ls() []string {
	var out []string
	for _, n := range f.lsA() {
		if !strings.HasPrefix(n, ".") {
			out = append(out, n)
		}
	}
	return out
}
func (f *fx) lsA() []string {
	ents, _ := os.ReadDir(f.p("dst"))
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}
func (f *fx) n() int      { return len(f.ls()) }
func (f *fx) nA() int     { return len(f.lsA()) }
func (f *fx) r() int      { return f.sys.restarts }
func (f *fx) dtj() string { return f.cat("tm/dynamic_tj") }

// pf 对应 PF：layer.pending 的内容，不存在为 none。
func (f *fx) pf() string {
	if !f.exists("data/layer.pending") {
		return "none"
	}
	return f.cat("data/layer.pending")
}

func (f *fx) sync(want int, set ...string) {
	s := ""
	if len(set) > 0 {
		s = set[0]
	}
	f.l.Sync(want == 1, s)
}
func (f *fx) tick(want int, set string) { f.l.Tick(want == 1, set) }
func (f *fx) ticks(k, want int, set string) {
	for i := 0; i < k; i++ {
		f.tick(want, set)
	}
}

// step 对应 tail 的 step：假时钟前进 stepS 秒再跑一轮 TJStep。
func (f *fx) step() {
	f.clock += f.stepS
	f.l.TJStep(f.in)
}
func (f *fx) steps(k int) {
	for i := 0; i < k; i++ {
		f.step()
	}
}

// fs 打桩：在真实操作外包一层，返回可修改的副本。
func (f *fx) ops() *fsOps {
	if f.l.fs == nil {
		o := realFS
		f.l.fs = &o
	}
	return f.l.fs
}

// failRm 对应 `rm() { case "$*" in *<子串>*) return 1;; ... }`。
func (f *fx) failRm(sub string) {
	f.ops().remove = func(p string) error {
		if strings.Contains(p, sub) {
			return errors.New("rm stub")
		}
		return removeFile(p)
	}
}

// failMv 对应 `mv() { case "$*" in *<子串>*) return 1;; ... }`。
func (f *fx) failMv(sub string) {
	f.ops().rename = func(a, b string) error {
		if strings.Contains(a+" "+b, sub) {
			return errors.New("mv stub")
		}
		return os.Rename(a, b)
	}
}

// cpLimit 对应 CPLIM（`ulimit -f 4` 下的 cp）：超过 lim 字节的文件只写前 lim 字节并失败；lim<0 不限。
func (f *fx) cpLimit(lim *int) {
	f.ops().copy = func(src, dst string) error {
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if *lim >= 0 && len(b) > *lim {
			_ = os.WriteFile(dst, b[:*lim], 0o644)
			return errors.New("file size limit exceeded")
		}
		return os.WriteFile(dst, b, 0o644)
	}
}

// big 对应 BIG：thermal/thermal-normal.conf 换成 32KiB，并更新清单里的载荷哈希。
func (f *fx) big() {
	b := strings.Repeat("a", 32768)
	f.write("mod/thermal/thermal-normal.conf", b)
	f.rehash("thermal")
}

// rehash 按模块目录里的实际文件重算一套清单的载荷哈希（原厂哈希不变）。
func (f *fx) rehash(set string) {
	var out strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(f.cat("mod/"+set+"/manifest.txt")), "\n") {
		v := strings.Fields(line)
		b, _ := os.ReadFile(f.p("mod/" + set + "/" + v[0]))
		fmt.Fprintf(&out, "%s %s %s\n", v[0], v[1], shaHex(b))
	}
	f.write("mod/"+set+"/manifest.txt", out.String())
}

// newpay 对应 newpay(files)：改写 thermal 与 thermal-nogpu 两套载荷中指定文件的输出字节与清单哈希。
func (f *fx) newpay(files ...string) {
	for _, n := range files {
		f.write("mod/thermal/"+n, "v2-"+n)
		f.write("mod/thermal-nogpu/"+n, "v2-"+n+"-nogpu")
	}
	f.rehash("thermal")
	f.rehash("thermal-nogpu")
}

// dtjBad / dtjOK 对应 DTJBAD / DTJOK：dynamic_tj 换成目录（写不进），再换回来。
func (f *fx) dtjBad() { f.mv("tm/dynamic_tj", "tm/dt.real"); f.mkdir("tm/dynamic_tj") }
func (f *fx) dtjOK()  { f.rm("tm/dynamic_tj"); f.mv("tm/dt.real", "tm/dynamic_tj") }

// spcnt 对应 SPCNT：setprop 只计数、服务不换 PID；sleep 计数（清零两个计数）。
func (f *fx) spcnt() { f.sys.spOK = false; f.sys.spCalls = 0; f.sys.sleeps = 0 }

// untilKill 运行 fn，被打桩命令「结束」时返回 true。
func untilKill(fn func()) (killed bool) {
	defer func() {
		if r := recover(); r != nil {
			if r == errKilled {
				killed = true
				return
			}
			panic(r)
		}
	}()
	fn()
	return false
}

// onTerm 对应 on_term：先撤掉 rm/mv 打桩跑真实退出清理并记下待恢复，再以新守护身份同步一次。
func (f *fx) onTerm(want int, set string) string {
	f.l.fs = nil
	f.l.ExitCleanup()
	a := "pf=" + f.pf()
	f.newDaemon()
	f.sys.onSetprop = nil
	f.sys.spOK = true
	r0 := f.r()
	f.tick(want, set)
	return fmt.Sprintf("%s | %s td=%s +%d pf=%s", a, f.l.State, b01(f.l.ReloadPending), f.r()-r0, f.pf())
}

func kill() { panic(errKilled) }
