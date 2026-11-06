package conf

// 安装钩子 module/v3/customize.sh 与默认配置合同：首装写入 config.default.conf，读出来的充电曲线与保险丝
// 是约定值（40/45/48°C 三档边界）；升级保留已有配置字节。原 scripts/test_safety.py 的三项安装器用例
// （随 shell 版 v2 删除迁到这里）。

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/curve"
)

const modSrc = "../../.."

// install 在临时模块目录与数据目录上执行真实 customize.sh，返回输出与数据目录。
func install(t *testing.T, existing string) (string, string) {
	t.Helper()
	d := t.TempDir()
	mod, data := filepath.Join(d, "mod"), filepath.Join(d, "data")
	if err := os.MkdirAll(mod, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"customize.sh", "config.default.conf", "clean.sh"} {
		b, err := os.ReadFile(filepath.Join(modSrc, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(mod, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if existing != "" {
		os.MkdirAll(data, 0o755)
		os.WriteFile(filepath.Join(data, "config.conf"), []byte(existing), 0o600)
	}
	b, _ := os.ReadFile(filepath.Join(mod, "customize.sh"))
	const line = "DATA=/data/adb/xiaomi_charge_thermal\n"
	if !bytes.Contains(b, []byte(line)) {
		t.Fatal("customize.sh 不再含 " + line)
	}
	script := strings.Replace(string(b), line, "DATA='"+data+"'\n", 1)
	// 替换后不许再有真实设备路径：脚本新增的绝对路径会在测试里真的写到宿主机
	if m := regexp.MustCompile(`(^|[\s"'=(:<>|])/(sys|proc|data|system|odm|vendor|dev/[^n\s]|dev/n[^u])[^\s"';)]*`).FindString(script); m != "" {
		t.Fatalf("customize.sh 有未替换的设备路径 %q", m)
	}
	cmd := exec.Command("sh")
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(os.Environ(), "MODPATH="+mod)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("customize.sh: %v\n%s", err, out)
	}
	return string(out), data
}

func TestInstallFreshWritesDefaults(t *testing.T) {
	out, data := install(t, "")
	if want := "- 已写入默认配置\n- Xiaomi 17 温控模块文件已就位\n"; out != want {
		t.Errorf("output %q, want %q", out, want)
	}
	got, _ := os.ReadFile(filepath.Join(data, "config.conf"))
	tmpl, _ := os.ReadFile(filepath.Join(modSrc, "config.default.conf"))
	if !bytes.Equal(got, tmpl) {
		t.Error("首装的 config.conf 应与 config.default.conf 逐字节相同")
	}
	c := Load(filepath.Join(data, "config.conf"))
	if s := fmt.Sprintf("curve=<%s> fuse=%d tdie=%d enable=%d/%d", c.ChargeCurve, c.FuseTemp, c.TdieFuse, c.Enable, c.ChargeEnable); s != "curve=<400:8000 450:5000 480:0> fuse=480 tdie=850 enable=1/1" {
		t.Errorf("默认配置合同: %s", s)
	}
	// 40/45/48°C 边界：低于首档放行，480:0 交还原厂
	var o []string
	for _, temp := range []int64{399, 400, 449, 450, 479, 480} {
		v, hit := curve.Lookup(temp, c.ChargeCurve)
		switch {
		case !hit:
			o = append(o, fmt.Sprintf("%d:bypass", temp))
		case v == 0:
			o = append(o, fmt.Sprintf("%d:original", temp))
		default:
			o = append(o, fmt.Sprintf("%d:limit:%d", temp, v))
		}
	}
	if s := strings.Join(o, " "); s != "399:bypass 400:limit:8000 449:limit:8000 450:limit:5000 479:limit:5000 480:original" {
		t.Errorf("bands: %s", s)
	}
}

func TestInstallUpgradeKeepsConfig(t *testing.T) {
	const old = "CHARGE_CURVE=400:18400\n"
	out, data := install(t, old)
	if want := "- 检测到已有配置，保留不动\n- Xiaomi 17 温控模块文件已就位\n"; out != want {
		t.Errorf("output %q, want %q", out, want)
	}
	if got, _ := os.ReadFile(filepath.Join(data, "config.conf")); string(got) != old {
		t.Errorf("升级后配置变成 %q", got)
	}
}
