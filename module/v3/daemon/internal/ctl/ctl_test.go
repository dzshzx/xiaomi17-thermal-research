package ctl

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// fixture 建临时 XTC_DATA、XTC_MODDIR 与假 sysroot（含空的假 /proc，不会看到真实进程）。
func fixture(t *testing.T) paths.Env {
	t.Helper()
	d := t.TempDir()
	e := paths.Env{Sysroot: filepath.Join(d, "sr"), Data: filepath.Join(d, "data"), ModDir: filepath.Join(d, "mod")}
	for _, p := range []string{e.Data, e.ModDir, e.Sys(paths.Proc)} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, e.ModFile("module.prop"), "id=xiaomi17_charge_thermal\nversion=v3.0.0\nversionCode=3000\n")
	write(t, e.ModFile("freq_table.conf"), "F0=3628800 3302400 2745600\nF6=4608000 3859200\n")
	write(t, e.ModFile("gpu_freq_table.conf"), "G0=1200000000 900000000\n")
	return e
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func run(e paths.Env, args ...string) (string, string, int) {
	var o, er bytes.Buffer
	rc := Run(e, args, &o, &er)
	return o.String(), er.String(), rc
}

func confPath(e paths.Env) string { return e.DataFile("config.conf") }

// 原用例「ctl set 拒绝换行与非法配置项名」
func TestSetRejectsNewlineAndBadKey(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), "FUSE_TEMP=480\n")
	_, _, a := run(e, "set", "FUSE_TEMP", "10\nTDIE_FUSE=900")
	_, _, b := run(e, "set", "fuse x", "1")
	_, _, c := run(e, "enable", "yes")
	if a != 1 || b != 1 || c != 1 || read(t, confPath(e)) != "FUSE_TEMP=480\n" {
		t.Fatalf("rc=%d%d%d conf=%q", a, b, c, read(t, confPath(e)))
	}
	if o, _, _ := run(e, "set", "fuse x", "1"); o != "配置项名只能是大写字母、数字和下划线\n" {
		t.Fatalf("文案 %q", o)
	}
	if o, _, _ := run(e, "enable", "yes"); o != "用法: enable <0|1>\n" {
		t.Fatalf("文案 %q", o)
	}
}

// set 只给配置项不给值时打印用法、不写入；配置项名与值都非法时先报配置项名
func TestSetMissingValueAndCheckOrder(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), "FUSE_TEMP=480\n")
	if o, _, rc := run(e, "set", "FUSE_TEMP"); rc != 1 || o != usageText || read(t, confPath(e)) != "FUSE_TEMP=480\n" {
		t.Fatalf("缺值 rc=%d out=%q conf=%q", rc, o, read(t, confPath(e)))
	}
	if o, _, rc := run(e, "set", "fuse x", "a$b"); rc != 1 || o != "配置项名只能是大写字母、数字和下划线\n" {
		t.Fatalf("先报配置项名 rc=%d out=%q", rc, o)
	}
}

// 原用例「ctl set 保留无换行的最后一行」
func TestSetKeepsLastLineWithoutNewline(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), "FUSE_TEMP=480\nCHARGE_HYST=20")
	o, _, rc := run(e, "set", "FUSE_TEMP", "500")
	if rc != 0 || o != "OK FUSE_TEMP=500\n" || read(t, confPath(e)) != "FUSE_TEMP=500\nCHARGE_HYST=20\n" {
		t.Fatalf("rc=%d out=%q conf=%q", rc, o, read(t, confPath(e)))
	}
}

// 原用例「ctl set 与守护按同一配置项名规则（带空格的同名配置项）」：同名配置项全部改写
func TestSetRewritesAllSameNameKeys(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), "FUSE_TEMP=480\nFUSE_TEMP =500\n")
	a, _, _ := run(e, "get", "FUSE_TEMP")
	run(e, "set", "FUSE_TEMP", "490")
	d := conf.Load(confPath(e)).FuseTemp
	b, _, _ := run(e, "get", "FUSE_TEMP")
	if a != "500\n" || d != 490 || b != "490\n" || read(t, confPath(e)) != "FUSE_TEMP=490\nFUSE_TEMP=490\n" {
		t.Fatalf("get=%q daemon=%d get2=%q conf=%q", a, d, b, read(t, confPath(e)))
	}
}

// 原用例「ctl 无参数显示用法」
func TestNoArgsShowsUsage(t *testing.T) {
	e := fixture(t)
	o, _, rc := run(e)
	if rc != 0 || !strings.HasPrefix(o, "用法: sh ctl.sh <命令>\n") || o != usageText {
		t.Fatalf("rc=%d out=%q", rc, o)
	}
	o, _, rc = run(e, "nope")
	if rc != 1 || !strings.HasPrefix(o, "未知命令: nope\n用法: sh ctl.sh <命令>\n") {
		t.Fatalf("rc=%d out=%q", rc, o)
	}
}

// 原用例「ctl set 拒绝反斜杠且不注入配置行」
func TestSetRejectsBackslash(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), "FUSE_TEMP=480\nRUNTIME_CURVE=420:1\n")
	o, _, rc := run(e, "set", "RUNTIME_CURVE", `420:1\nFUSE_TEMP=900`)
	if rc != 1 || o != "非法字符（含引号、$、反引号、反斜杠或换行）\n" || read(t, confPath(e)) != "FUSE_TEMP=480\nRUNTIME_CURVE=420:1\n" {
		t.Fatalf("rc=%d out=%q conf=%q", rc, o, read(t, confPath(e)))
	}
}

// 原用例「ctl set 原样保留含反斜杠的其余行」（经 fuse 写入）
func TestSetKeepsOtherLinesVerbatim(t *testing.T) {
	e := fixture(t)
	before := "# 说明 \\c 后面的字\nNOTE=a\\nb\nFUSE_TEMP=480\n# 尾行\n"
	write(t, confPath(e), before)
	o, _, rc := run(e, "fuse", "500")
	got := read(t, confPath(e))
	if rc != 0 || o != "OK 保险丝 电池=500 die=不变\n" || strings.Replace(got, "FUSE_TEMP=500", "FUSE_TEMP=480", 1) != before {
		t.Fatalf("rc=%d out=%q conf=%q", rc, o, got)
	}
}

// fuse 两步写入的文案：数值非法、第一步失败、第二步失败（错误走 stderr）
func TestFuseMessages(t *testing.T) {
	e := fixture(t)
	if _, er, rc := run(e, "fuse", "4x0"); rc != 1 || er != "数值非法（0.1°C 整数）\n" {
		t.Fatalf("rc=%d err=%q", rc, er)
	}
	if _, er, rc := run(e, "fuse", "480", "8a"); rc != 1 || er != "数值非法（0.1°C 整数）\n" {
		t.Fatalf("rc=%d err=%q", rc, er)
	}
	// 配置文件不存在：第一步失败
	if _, er, rc := run(e, "fuse", "480"); rc != 1 || er != "保存失败：电池上限没有写入\n" {
		t.Fatalf("rc=%d err=%q", rc, er)
	}
	write(t, confPath(e), "FUSE_TEMP=480\n")
	if o, _, rc := run(e, "fuse", "490", "800"); rc != 0 || o != "OK 保险丝 电池=490 die=800\n" || read(t, confPath(e)) != "FUSE_TEMP=490\nTDIE_FUSE=800\n" {
		t.Fatalf("rc=%d out=%q conf=%q", rc, o, read(t, confPath(e)))
	}
	if o, _, rc := run(e); rc != 0 || o == "" {
		t.Fatal("usage")
	}
	if o, _, rc := run(e, "fuse"); rc != 1 || o != usageText {
		t.Fatalf("rc=%d out=%q", rc, o)
	}
}

// 原用例「ctl get 跳过模板空配置项取覆盖值」「只有注释与空白的值视为空」「同名多处取最后一个非空值」「全部为空输出空」
func TestGetRules(t *testing.T) {
	for _, tc := range []struct{ conf, want string }{
		{"FUSE_TEMP=500\n# 默认模板\nFUSE_TEMP=\n", "500"},
		{"FUSE_TEMP = 500  # 覆盖\nFUSE_TEMP=   # 留空\n#FUSE_TEMP=470\n", "500"},
		{"FUSE_TEMP=500\nFUSE_TEMP=490\n", "490"},
	} {
		e := fixture(t)
		write(t, confPath(e), tc.conf)
		o, _, _ := run(e, "get", "FUSE_TEMP")
		d := conf.Load(confPath(e)).FuseTemp
		if o != tc.want+"\n" || strconv.Itoa(int(d)) != tc.want {
			t.Fatalf("conf=%q get=%q daemon=%d", tc.conf, o, d)
		}
	}
	e := fixture(t)
	write(t, confPath(e), "FUSE_TEMP=\nCHARGE_CURVE= 400:8000  450:5000 \n")
	a, _, _ := run(e, "get", "FUSE_TEMP")
	b, _, rc := run(e, "get", "CHARGE_CURVE")
	if a != "" || b != "400:8000  450:5000\n" || rc != 0 {
		t.Fatalf("a=%q b=%q rc=%d", a, b, rc)
	}
	if o, _, rc := run(e, "get"); rc != 1 || o != usageText {
		t.Fatalf("get 无参数 rc=%d", rc)
	}
}

const applyConf = "ENABLE=1\nCHARGE_CURVE=420:18400   # old\nFUSE_TEMP=\nFUSE_TEMP=485\n"

// 原用例「ctl apply 任一项非法整批不写」
func TestApplyRejectsWholeBatch(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), applyConf)
	o, _, rc := run(e, "apply", "CHARGE_CURVE=200:18400", "TJ_TARGET=200000")
	g, _, _ := run(e, "get", "CHARGE_CURVE")
	if rc != 1 || o != "范围 80000..105000\n" || g != "420:18400\n" || read(t, confPath(e)) != applyConf {
		t.Fatalf("rc=%d out=%q get=%q", rc, o, g)
	}
}

// 原用例「ctl apply 拒绝未知配置项与重复配置项」
func TestApplyRejectsUnknownAndDuplicate(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), applyConf)
	o1, _, a := run(e, "apply", "FOO=1")
	o2, _, b := run(e, "apply", "FUSE_TEMP=490", "FUSE_TEMP=491")
	g, _, _ := run(e, "get", "FUSE_TEMP")
	if a != 1 || b != 1 || g != "485\n" || o1 != "未知配置项 FOO\n" || o2 != "重复的配置项 FUSE_TEMP\n" {
		t.Fatalf("rc=%d%d get=%q o1=%q o2=%q", a, b, g, o1, o2)
	}
	if o, _, rc := run(e, "apply", "FUSE_TEMP"); rc != 1 || o != "参数格式应为 KEY=VALUE：FUSE_TEMP\n" {
		t.Fatalf("rc=%d out=%q", rc, o)
	}
}

// 原用例「ctl apply 拒绝注入字符与空充电曲线」
func TestApplyRejectsInjectionAndEmptyCharge(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), applyConf)
	o1, _, a := run(e, "apply", "CHARGE_CURVE=200:18400;rm")
	o2, _, b := run(e, "apply", "CHARGE_CURVE=")
	o3, _, c := run(e, "apply", "ENABLE=2")
	o4, _, d := run(e, "apply", "FUSE_TEMP=4$0")
	if a != 1 || b != 1 || c != 1 || d != 1 || read(t, confPath(e)) != applyConf {
		t.Fatalf("rc=%d%d%d%d", a, b, c, d)
	}
	if o1 != "曲线格式非法（应为 数字:数字，空格分隔）\n" || o2 != "充电曲线至少需要一档\n" || o3 != "ENABLE 只能是 0 或 1\n" ||
		o4 != "FUSE_TEMP 含非法字符（引号、$、反引号、反斜杠或换行）\n" {
		t.Fatalf("%q %q %q %q", o1, o2, o3, o4)
	}
}

// 原用例「ctl apply 多项一次写入并读取核对；同名配置项全部改写、注释行保留」
func TestApplyMultiKeyAtomic(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), "# 头注释\n"+applyConf)
	o, _, rc := run(e, "apply", "CHARGE_CURVE=200:18400 430:18400", "CHARGE_HYST=40", "FUSE_TEMP=490", "GPU_CURVE=")
	c := conf.Load(confPath(e))
	want := "# 头注释\nENABLE=1\nCHARGE_CURVE=200:18400 430:18400\nFUSE_TEMP=490\nFUSE_TEMP=490\nCHARGE_HYST=40\nGPU_CURVE=\n"
	if rc != 0 || o != "OK 4 项已写入\n" || c.ChargeCurve != "200:18400 430:18400" || c.ChargeHyst != 40 || c.FuseTemp != 490 || c.GPUCurve != "" ||
		read(t, confPath(e)) != want {
		t.Fatalf("rc=%d out=%q conf=%q", rc, o, read(t, confPath(e)))
	}
	if _, err := os.Stat(confPath(e) + ".tmp." + strconv.Itoa(os.Getpid())); err == nil {
		t.Fatal("临时文件残留")
	}
}

// 原用例「ctl apply 配置缺失或无参数失败」
func TestApplyMissingConfOrNoArgs(t *testing.T) {
	e := fixture(t)
	o1, _, a := run(e, "apply", "ENABLE=1")
	write(t, confPath(e), "ENABLE=1\n")
	o2, _, b := run(e, "apply")
	if a != 1 || b != 1 || o1 != "配置文件不存在\n" || o2 != "用法: apply KEY=VALUE ...\n" {
		t.Fatalf("rc=%d%d %q %q", a, b, o1, o2)
	}
}

// 原用例「ctl defaults 与守护 load_conf 内置默认逐项一致」：v3 为 32 项
func TestDefaultsMatchDaemon(t *testing.T) {
	e := fixture(t)
	o, _, rc := run(e, "defaults")
	want := strings.Join(conf.Load(filepath.Join(e.Data, "nonexist.conf")).Values(), "\n") + "\n"
	lines := strings.Split(strings.TrimSuffix(o, "\n"), "\n")
	if rc != 0 || o != want || len(lines) != 32 {
		t.Fatalf("rc=%d n=%d\n%s", rc, len(lines), o)
	}
}

// 原用例「ctl snapshot 一次给出存活、哈希、状态、生效配置与频率表」
func TestSnapshot(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), applyConf)
	write(t, e.DataFile("state.txt"), "ts=1\nmode=ARMED\nconf_sha=x\n")
	write(t, e.Sys(paths.P6BoostFq), "4608000 4512000\n")
	o, _, rc := run(e, "snapshot")
	count := func(p string) int {
		n := 0
		for _, l := range strings.Split(o, "\n") {
			if strings.HasPrefix(l, p) {
				n++
			}
		}
		return n
	}
	field := func(k string) string {
		for _, l := range strings.Split(o, "\n") {
			if v, ok := strings.CutPrefix(l, k+"="); ok {
				return v
			}
		}
		return "<none>"
	}
	sum := sha256.Sum256([]byte(applyConf))
	if rc != 0 || field("meta.alive") != "0" || field("meta.pid") != "" || count("st.") != 3 || count("cf.") != 32 || count("fq.") != 4 ||
		field("cf.FUSE_TEMP") != "485" || field("meta.conf_sha") != hex.EncodeToString(sum[:]) || field("meta.version") != "v3.0.0" {
		t.Fatalf("snapshot:\n%s", o)
	}
	if field("fq.f0") != "3628800 3302400 2745600 " || field("fq.f6") != "4608000 3859200 " ||
		field("fq.boost") != "4608000 4512000 " || field("fq.gpu") != "1200000000 900000000 " || field("cf.GPU_CURVE") != "" {
		t.Fatalf("snapshot fq:\n%s", o)
	}
}

// 频率表缺失时回退 sysfs：freqs 按数值降序，freqs6 先 boost 档再可用档降序，gpfreqs 原样
func TestFreqsFallback(t *testing.T) {
	e := fixture(t)
	os.Remove(e.ModFile("freq_table.conf"))
	os.Remove(e.ModFile("gpu_freq_table.conf"))
	write(t, e.Sys(paths.P0Avail), "960000 3628800 2745600 \n")
	write(t, e.Sys(paths.P6Avail), "1017600 4396800\n")
	write(t, e.Sys(paths.P6BoostFq), "4608000 4512000\n")
	write(t, e.Sys(paths.GPUAvail), "900 1200\n")
	for _, tc := range []struct{ cmd, want string }{
		{"freqs", "3628800\n2745600\n960000\n"},
		{"freqs6", "4608000\n4512000\n4396800\n1017600\n"},
		{"boostfreqs", "4608000\n4512000\n"},
		{"gpfreqs", "900\n1200\n"},
	} {
		if o, _, rc := run(e, tc.cmd); rc != 0 || o != tc.want {
			t.Fatalf("%s rc=%d out=%q", tc.cmd, rc, o)
		}
	}
	os.Remove(e.Sys(paths.P6BoostFq))
	if o, _, rc := run(e, "boostfreqs"); rc != 1 || o != "" {
		t.Fatalf("boostfreqs 缺失 rc=%d out=%q", rc, o)
	}
}

// 各开关与单值命令的文案与写入
func TestToggleAndValueCommands(t *testing.T) {
	e := fixture(t)
	if _, _, rc := run(e, "rt-on"); rc != 1 {
		t.Fatal("配置缺失时开关应失败")
	}
	write(t, confPath(e), "ENABLE=1\n")
	for _, tc := range []struct {
		args []string
		out  string
		rc   int
	}{
		{[]string{"rt-off"}, "OK 运行温控已关闭\n", 0},
		{[]string{"ch-on"}, "OK 充电温控已开启\n", 0},
		{[]string{"gpu-on"}, "OK GPU 曲线已启用\n", 0},
		{[]string{"gpu-off"}, "OK GPU 曲线已关闭\n", 0},
		{[]string{"boost-off"}, "OK boost 已关闭（守护 2 秒内生效）\n", 0},
		{[]string{"tj-off"}, "OK 已交还原厂（守护下一轮撤下配置层）\n", 0},
		{[]string{"gpu-stock-on"}, "OK 原厂 GPU 限频将恢复（守护下一轮切换配置层）\n", 0},
		{[]string{"enable", "0"}, "OK ENABLE=0\n", 0},
		{[]string{"rt-curve", "420:1/2 460:3"}, "OK 运行曲线=420:1/2 460:3\n", 0},
		{[]string{"ch-curve", "420:1/2"}, "曲线格式非法（应为 数字:数字，空格分隔）\n", 1},
		{[]string{"gpu-curve", "420:900000000"}, "OK GPU 曲线=420:900000000\n", 0},
		{[]string{"tj-target", "0100000"}, "OK TJ_TARGET=0100000\n", 0},
		{[]string{"tj-target", "79999"}, "范围 80000..105000\n", 1},
		{[]string{"tj-guard", "80000"}, "范围 80001..115000\n", 1},
		{[]string{"tj-guard", "99999999999999999999999"}, "范围 80001..115000\n", 1},
		{[]string{"tj-guard", "1e5"}, "数值非法（m°C 整数）\n", 1},
		{[]string{"tj-guard", "110000"}, "OK TJ_GUARD=110000\n", 0},
	} {
		if o, _, rc := run(e, tc.args...); rc != tc.rc || o != tc.out {
			t.Fatalf("%v rc=%d out=%q", tc.args, rc, o)
		}
	}
	want := "ENABLE=0\nRUNTIME_ENABLE=0\nCHARGE_ENABLE=1\nGPU_ENABLE=0\nBOOST_ENABLE=0\nTJ_LAYER=0\nGPU_STOCK_OFF=0\nRUNTIME_CURVE=420:1/2 460:3\nGPU_CURVE=420:900000000\nTJ_TARGET=0100000\nTJ_GUARD=110000\n"
	if got := read(t, confPath(e)); got != want {
		t.Fatalf("conf=%q", got)
	}
}

func TestStatusListLogVersionClean(t *testing.T) {
	e := fixture(t)
	for _, tc := range []struct{ cmd, out string }{
		{"status", "no state yet\n"}, {"list", "no config\n"}, {"log", "no log\n"},
		{"clean", "无遗留文件\n"}, {"alive", "dead\n"}, {"version", "version=v3.0.0\nversionCode=3000\n"},
	} {
		if o, _, rc := run(e, tc.cmd); rc != 0 || o != tc.out {
			t.Fatalf("%s rc=%d out=%q", tc.cmd, rc, o)
		}
	}
	write(t, e.DataFile("state.txt"), "mode=ARMED\n")
	write(t, confPath(e), "ENABLE=1")
	var log strings.Builder
	for i := 1; i <= 40; i++ {
		log.WriteString("line" + strconv.Itoa(i) + "\n")
	}
	write(t, e.DataFile("engine.log"), log.String())
	write(t, e.ModFile("run.sh"), "")
	write(t, e.ModFile("status.sh"), "")
	os.Remove(e.ModFile("module.prop"))
	for _, tc := range []struct {
		args []string
		out  string
	}{
		{[]string{"status"}, "mode=ARMED\n"},
		{[]string{"list"}, "ENABLE=1"},
		{[]string{"log", "2"}, "line39\nline40\n"},
		{[]string{"log", "x"}, "no log\n"},
		{[]string{"clean"}, "已清理:cleaned: status.sh run.sh\n"},
		{[]string{"version"}, "version=unknown\nversionCode=0\n"},
	} {
		if o, _, rc := run(e, tc.args...); rc != 0 || o != tc.out {
			t.Fatalf("%v rc=%d out=%q", tc.args, rc, o)
		}
	}
	if o, _, _ := run(e, "log"); !strings.HasPrefix(o, "line11\n") || strings.Count(o, "\n") != 30 {
		t.Fatalf("log 默认 30 行: %q", o)
	}
	if _, err := os.Stat(e.ModFile("run.sh")); err == nil {
		t.Fatal("run.sh 未清理")
	}
}

func TestTailLines(t *testing.T) {
	for _, tc := range []struct{ in, n, want string }{
		{"a\nb\nc", "2", "b\nc"}, {"a\nb\n", "5", "a\nb\n"}, {"a\nb\nc\n", "+2", "b\nc\n"}, {"a\nb\n", "0", ""}, {"a\nb\n", "-1", "b\n"},
	} {
		if got, ok := tailLines([]byte(tc.in), tc.n); !ok || got != tc.want {
			t.Fatalf("%q %s => %q", tc.in, tc.n, got)
		}
	}
}

func TestRejectEmptyChargeBands(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), applyConf)
	for _, args := range [][]string{{"set", "CHARGE_CURVE", "400:"}, {"ch-curve", "400:"}, {"apply", "ENABLE=0", "CHARGE_CURVE=400:"}} {
		if _, _, rc := run(e, args...); rc == 0 || read(t, confPath(e)) != applyConf {
			t.Errorf("非法曲线被接受 %v", args)
		}
	}
}

func TestConfigLockFailure(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), applyConf)
	if err := os.Mkdir(confPath(e)+".lock", 0700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"set", "ENABLE", "0"}, {"apply", "ENABLE=0"}} {
		if _, _, rc := run(e, args...); rc == 0 || read(t, confPath(e)) != applyConf {
			t.Errorf("无法加锁时仍然写入 %v", args)
		}
	}
}

func TestConcurrentConfigWriters(t *testing.T) {
	e := fixture(t)
	write(t, confPath(e), applyConf)
	start := make(chan struct{})
	done := make(chan int)
	for _, args := range [][]string{{"set", "ENABLE", "0"}, {"apply", "FUSE_TEMP=490"}} {
		go func() {
			<-start
			_, _, rc := run(e, args...)
			done <- rc
		}()
	}
	close(start)
	for range 2 {
		if rc := <-done; rc != 0 {
			t.Errorf("保存返回 %d", rc)
		}
	}
	raw := conf.ReadRaw(confPath(e))
	if raw.Get("ENABLE") != "0" || raw.Get("FUSE_TEMP") != "490" {
		t.Fatalf("并发修改丢失 %s", read(t, confPath(e)))
	}
}
