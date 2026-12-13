package nodes

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

func write(t *testing.T, dir, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// 输入清单取自 scripts/test_daemon_overhead.py 的 values/TEMPS：期望值按 shell 的 rtemp / rval 推导。
func TestReadTemp(t *testing.T) {
	d := t.TempDir()
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"0", 0, true}, {"1", 1, true}, {"-1", -1, true}, {"35000\n", 35000, true},
		{"-40000", -40000, true}, {"200000", 200000, true}, {"", 0, false}, {" ", 0, false},
		{"\t123", 0, false}, {"a\nb\n", 0, false}, {"123\n456", 123456, true}, {"\n123\n\n", 123, true},
		{"12\r\n", 12, true}, {"-n", 0, false}, {"--", 0, false}, {"000001", 1, true}, {"-0", 0, true},
		{"+123", 0, false}, {"-40001", 0, false}, {"200001", 0, false}, {"1-2", 0, false}, {"-", 0, false},
		{"4-", 0, false}, {"-5", -5, true}, {" 450 \r\n", 450, true}, {"45\n0\n", 450, true},
		{"00450", 450, true}, {"\t-5\t", 0, false}, {"2147483648", 0, false}, {"18446744073709551616", 0, false},
		{"51623\n", 51623, true}, {"a\x00b", 0, false},
	}
	for i, c := range cases {
		p := write(t, d, "v"+strconv.Itoa(i), []byte(c.in))
		got, ok := ReadTemp(p)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("ReadTemp(%q) = %d,%v want %d,%v", c.in, got, ok, c.want, c.ok)
		}
	}
	if _, ok := ReadTemp(filepath.Join(d, "missing")); ok {
		t.Error("missing file must be invalid")
	}
	if _, ok := ReadTemp(d); ok {
		t.Error("directory must be invalid")
	}
	if _, ok := ReadTemp(""); ok {
		t.Error("empty path must be invalid")
	}
}

func TestReadValue(t *testing.T) {
	d := t.TempDir()
	cases := []struct{ in, want string }{
		{"0", "0"}, {"35000\n", "35000"}, {"", ""}, {" ", " "}, {"a\nb\n", "a\nb"}, {"123\n\n456\n", "123\n\n456"},
		{"12\r\n", "12\r"}, {"-n", "-n"}, {"12\\34", "12\\34"}, {"\r\n", "\r"}, {"\n", ""}, {"a\tb", "a\tb"},
		{"汉字", "汉字"}, {"name=value\nnext=value", "name=value\nnext=value"},
	}
	for i, c := range cases {
		p := write(t, d, "v"+strconv.Itoa(i), []byte(c.in))
		got, ok := ReadValue(p)
		if !ok || got != c.want {
			t.Errorf("ReadValue(%q) = %q,%v want %q", c.in, got, ok, c.want)
		}
	}
	if _, ok := ReadValue(filepath.Join(d, "missing")); ok {
		t.Error("missing file must fail")
	}
	if v, ok := ReadValue(d); !ok || v != "" {
		t.Errorf("directory = %q,%v want \"\",true", v, ok)
	}
	if got := ReadClean(write(t, d, "c", []byte(" 1 2\r\n"))); got != "12" {
		t.Errorf("ReadClean = %q", got)
	}
}

func TestWriteCheckAndDiscover(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "n")
	if !WriteCheck(p, "7") {
		t.Fatal("WriteCheck")
	}
	if b, _ := os.ReadFile(p); string(b) != "7\n" {
		t.Errorf("Write bytes = %q", b)
	}
	if Write("", "1") == nil {
		t.Error("empty path must fail")
	}
	e := paths.Env{Sysroot: d}
	mk := func(rel, typ string) {
		dir := filepath.Join(d, rel)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, dir, "type", []byte(typ+"\n"))
	}
	mk("sys/class/thermal/thermal_zone10", "battery")
	mk("sys/class/thermal/thermal_zone2", "quiet_therm")
	mk("sys/class/thermal/thermal_zone3", "quiet_therm")
	mk("sys/class/thermal/cooling_device31", "cpu-cluster0")
	mk("sys/class/thermal/cooling_device4", "cpu-cluster0")
	zones := ZoneTypes(e)
	if got := zones.FindTemp("quiet_therm"); got != filepath.Join(d, "sys/class/thermal/thermal_zone2/temp") {
		t.Errorf("FindTemp = %q", got)
	}
	if got := zones.FindTemp("none"); got != "" {
		t.Errorf("FindTemp none = %q", got)
	}
	if got := Cdevs(e)["cpu-cluster0"]; got != filepath.Join(d, "sys/class/thermal/cooling_device31") {
		t.Errorf("Cdevs = %q", got)
	}
	v := filepath.Join(d, "dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max")
	if err := os.MkdirAll(v, 0o755); err != nil {
		t.Fatal(err)
	}
	if FindVote(e) != "" {
		t.Error("vote without status must not match")
	}
	write(t, v, "status", []byte("x"))
	if FindVote(e) != v {
		t.Errorf("FindVote = %q", FindVote(e))
	}
	os.MkdirAll(filepath.Join(d, "proc"), 0o755)
	write(t, filepath.Join(d, "proc"), "uptime", []byte("1234.56 7890.12\n"))
	if Uptime(e) != 1234 {
		t.Errorf("Uptime = %d", Uptime(e))
	}
}
