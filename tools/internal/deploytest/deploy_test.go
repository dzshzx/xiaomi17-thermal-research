package deploytest

// The tests run the real scripts/deploy_inplace.sh in sh (TEST_SHELL picks
// another shell) against a temporary module directory and work directory
// (XTC_DEPLOY_MOD / XTC_DEPLOY_WORK). `busybox unzip` is this test binary
// itself, `cp` and `chmod` are wrapped only to inject faults (corrupted
// copy, failed copy); the real cp and cmp do the work. ctl.sh inside the
// test ZIP only records "restart". XTC_DATA and XTC_MODDIR point into the
// temporary tree, so nothing reaches a real module or daemon.

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var script = func() string { p, _ := filepath.Abs("../../../scripts/deploy_inplace.sh"); return p }()

const unzipEnv = "XTC_TEST_BUSYBOX_UNZIP"

// TestMain doubles as `busybox unzip -q -o ZIP -d DIR` for the script.
func TestMain(m *testing.M) {
	if os.Getenv(unzipEnv) == "1" {
		if err := unzip(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "unzip:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func unzip(args []string) error {
	var z, d string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-d" && i+1 < len(args):
			d = args[i+1]
			i++
		case strings.HasPrefix(a, "-"):
		default:
			z = a
		}
	}
	r, err := zip.OpenReader(z)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		p := filepath.Join(d, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(p, filepath.Clean(d)+string(filepath.Separator)) {
			return fmt.Errorf("entry outside the target: %s", f.Name)
		}
		if strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := extract(f, p); err != nil {
			return err
		}
	}
	return nil
}

func extract(f *zip.File, p string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

var (
	oldFiles = map[string]string{"module.prop": "version=old\n", "xtcd": "echo old-run\n", "ctl.sh": "echo \"$1\" >> \"$XTC_TEST_LOG\"\n",
		"thermal/a.conf": "old-a\n", "thermal/stale.conf": "stale\n", "thermal/manifest.txt": "a.conf x y\nstale.conf x z\n"}
	newFiles = map[string]string{"module.prop": "id=xiaomi17_charge_thermal\nversion=new\n", "xtcd": "echo new-run\n",
		"ctl.sh":         "echo \"$1\" >> \"$XTC_TEST_LOG\"\n[ -z \"$XTC_RESTART_FAIL\" ]\n",
		"thermal/a.conf": "new-a\n", "thermal/manifest.txt": "a.conf x w\n", "newfile.txt": "added\n",
		"customize.sh": "echo install-only\n", "META-INF/com/google/android/updater-script": "#MAGISK\n"}
)

const busybox = `#!/bin/sh
[ "$1" = unzip ] || exit 127
shift
exec env ` + unzipEnv + `=1 "$XTC_TEST_BINARY" "$@"
`

// cpWrap injects faults only into copies that write the module directory:
// corrupt = rewrite the target bytes after the copy; fail = do not copy and
// return 1; etxtbsy = every direct write of xtcd in the module directory
// fails (the kernel refuses to overwrite a running program), a copy to a
// temporary name followed by mv is not affected. once = inject one time
// (the rollback copies work); always = inject every time (rollback fails
// too). For the backup directory: backup_fail = the backup copy fails;
// backup_corrupt = the backup copy succeeds but differs from the module.
const cpWrap = `#!/bin/sh
eval "dst=\${$#}"
if [ "$XTC_FAULT" = etxtbsy ]; then
  case "$dst" in "$XTC_MOD"/xtcd) echo "cp: $dst: Text file busy" >&2; exit 1;; esac
  exec "$REAL_CP" "$@"
fi
case "$dst" in "$XTC_WORK"/module-backup-*)
  if [ "$XTC_FAULT" = backup_fail ]; then echo "cp: injected failure" >&2; exit 1; fi
  if [ "$XTC_FAULT" = backup_corrupt ]; then "$REAL_CP" "$@" || exit $?; echo corrupted >> "$dst/module.prop"; exit 0; fi;;
esac
case "$dst" in "$XTC_MOD"/*"$XTC_FAULT_FILE")
  if [ "$XTC_FAULT_WHEN" = always ] || [ ! -e "$XTC_FLAG" ]; then
    : > "$XTC_FLAG"
    [ -n "$XTC_RM_BACKUP" ] && rm -rf "$XTC_WORK"/module-backup-*
    if [ "$XTC_FAULT" = fail ]; then echo "cp: injected failure" >&2; exit 1; fi
    "$REAL_CP" "$@" || exit $?
    echo corrupted >> "$dst"; exit 0
  fi;;
esac
exec "$REAL_CP" "$@"
`

const chmodWrap = `#!/bin/sh
eval "dst=\${$#}"
case "$dst" in "$XTC_MOD"/*"$XTC_CHMOD_FAIL") [ -n "$XTC_CHMOD_FAIL" ] && [ ! -e "$XTC_FLAG.chmod" ] && { : > "$XTC_FLAG.chmod"; echo "chmod: injected failure" >&2; exit 1; };; esac
exec "$REAL_CHMOD" "$@"
`

// tree is every regular file under d by relative path.
func tree(t *testing.T, d string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(d, p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for k, v := range files {
		p := filepath.Join(dir, k)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// writeZip writes the candidate ZIP; prefix nests it one directory deep and
// prop replaces module.prop.
func writeZip(t *testing.T, path, prefix, prop string) {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, k := range slices.Sorted(maps.Keys(newFiles)) {
		v := newFiles[k]
		if k == "module.prop" && prop != "" {
			v = prop
		}
		f, err := w.Create(prefix + k)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(v))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

type params struct {
	fault, faultFile, when, sha, chmodFail, restartFail, rmBackup string
	nested, otherID, v2                                           bool
}

type result struct {
	rc                                   int
	wiped, sameAsBefore, sameAsNew, bkOK bool
	restarted, backups, leftovers        int
	out                                  string
}

func lookPath(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func environ(t *testing.T, dir, mod, work, bin string, p params) []string {
	faultFile := "/nonexistent"
	if p.fault != "" {
		faultFile = p.faultFile
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return append(os.Environ(),
		"PATH="+bin+":"+os.Getenv("PATH"), "REAL_CP="+lookPath(t, "cp"), "REAL_CHMOD="+lookPath(t, "chmod"),
		"XTC_TEST_BINARY="+self, "XTC_DEPLOY_MOD="+mod, "XTC_DEPLOY_WORK="+work, "XTC_MOD="+mod, "XTC_WORK="+work,
		"XTC_MODDIR="+mod, "XTC_DATA="+filepath.Join(dir, "data"),
		"XTC_TEST_LOG="+filepath.Join(dir, "ctl.log"), "XTC_FLAG="+filepath.Join(dir, "flag"),
		"XTC_CHMOD_FAIL="+p.chmodFail, "XTC_RESTART_FAIL="+p.restartFail, "XTC_RM_BACKUP="+p.rmBackup,
		"XTC_FAULT="+p.fault, "XTC_FAULT_FILE="+faultFile, "XTC_FAULT_WHEN="+p.when)
}

func prefixed(t *testing.T, dir, prefix string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			out = append(out, e.Name())
		}
	}
	return out
}

func run(t *testing.T, p params) result {
	t.Helper()
	dir := t.TempDir()
	mod, work, bin, z := filepath.Join(dir, "mod"), filepath.Join(dir, "work"), filepath.Join(dir, "bin"), filepath.Join(dir, "cand.zip")
	for _, d := range []string{mod, work, bin} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFiles(t, mod, oldFiles)
	for name, body := range map[string]string{"busybox": busybox, "cp": cpWrap, "chmod": chmodWrap} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prefix, prop := "", ""
	if p.nested { // packed one directory too deep
		prefix = "xiaomi17_charge_thermal/"
	}
	if p.otherID { // xtcd at the root, but module.prop belongs to another module: only the id stops it
		prop = "id=other\nversion=new\n"
	}
	writeZip(t, z, prefix, prop)
	if p.v2 { // the module directory is still a v2 shell-daemon install
		writeFiles(t, mod, map[string]string{"run.sh": "echo v2-run\n"})
	}
	if p.when == "" {
		p.when = "once"
	}
	before := tree(t, mod)
	digest := p.sha
	if digest == "" {
		b, _ := os.ReadFile(z)
		s := sha256.Sum256(b)
		digest = hex.EncodeToString(s[:])
	}
	shell := os.Getenv("TEST_SHELL")
	if shell == "" {
		shell = "sh"
	}
	cmd := exec.Command(shell, script, z, digest)
	cmd.Env = environ(t, dir, mod, work, bin, p)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	rc := 0
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		rc = ee.ExitCode()
	}
	return observe(t, dir, mod, work, before, rc, out.String())
}

// observe reads the module directory, the restart record, the backups and
// the temporary directories after the deploy script ran.
func observe(t *testing.T, dir, mod, work string, before map[string]string, rc int, out string) result {
	after := tree(t, mod)
	restarts := 0
	if b, err := os.ReadFile(filepath.Join(dir, "ctl.log")); err == nil {
		for _, w := range strings.Fields(string(b)) {
			if w == "restart" {
				restarts++
			}
		}
	}
	expected := map[string]string{}
	for k, v := range newFiles {
		if !strings.HasPrefix(k, "META-INF/") && k != "customize.sh" {
			expected[k] = v
		}
	}
	backups := prefixed(t, work, "module-backup-")
	slices.Sort(backups)
	return result{
		rc: rc, wiped: len(after) == 0, restarted: restarts, out: out,
		sameAsBefore: maps.Equal(after, before), sameAsNew: maps.Equal(after, expected),
		backups: len(backups), bkOK: len(backups) > 0 && maps.Equal(tree(t, filepath.Join(work, backups[0])), before),
		leftovers: len(prefixed(t, work, "unz-")),
	}
}

// expect lists the observed fields a case checks; nil fields are not checked.
type expect struct {
	rc, restarted, backups, leftovers    *int
	sameAsBefore, sameAsNew, bkOK, wiped *bool
	say                                  string
}

func i(n int) *int   { return &n }
func b(v bool) *bool { return &v }

func (e expect) check(t *testing.T, got result) {
	t.Helper()
	for _, c := range []struct {
		name string
		want *int
		got  int
	}{{"rc", e.rc, got.rc}, {"restarted", e.restarted, got.restarted}, {"backups", e.backups, got.backups}, {"leftovers", e.leftovers, got.leftovers}} {
		if c.want != nil && *c.want != c.got {
			t.Errorf("%s = %d, want %d", c.name, c.got, *c.want)
		}
	}
	for _, c := range []struct {
		name string
		want *bool
		got  bool
	}{{"same_as_before", e.sameAsBefore, got.sameAsBefore}, {"same_as_new", e.sameAsNew, got.sameAsNew}, {"backup_ok", e.bkOK, got.bkOK}, {"wiped", e.wiped, got.wiped}} {
		if c.want != nil && *c.want != c.got {
			t.Errorf("%s = %v, want %v", c.name, c.got, *c.want)
		}
	}
	if e.say != "" && !strings.Contains(got.out, e.say) {
		t.Errorf("output lacks %q", e.say)
	}
	if t.Failed() {
		t.Logf("output:\n%s", got.out)
	}
}

func TestDeployInplace(t *testing.T) {
	cases := []struct {
		name string
		p    params
		e    expect
	}{
		{"正常部署", params{}, expect{rc: i(0), restarted: i(1), sameAsNew: b(true), backups: i(1), bkOK: b(true), leftovers: i(0)}},
		{"哈希不符不动模块", params{sha: strings.Repeat("0", 64)}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), backups: i(0)}},
		{"复制后字节不符：回滚且不重启", params{fault: "corrupt", faultFile: "ctl.sh"}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), backups: i(1), bkOK: b(true), say: "已回滚"}},
		{"复制失败：回滚且不重启", params{fault: "fail", faultFile: "ctl.sh"}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), backups: i(1), bkOK: b(true), say: "已回滚"}},
		{"载荷文件复制后不符：回滚", params{fault: "corrupt", faultFile: "thermal/a.conf"}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true)}},
		{"回滚也失败：报告失败、保留备份、不重启", params{fault: "corrupt", faultFile: "ctl.sh", when: "always"}, expect{rc: i(2), restarted: i(0), backups: i(1), bkOK: b(true), say: "回滚未确认"}},
		{"权限设置失败：回滚且不重启", params{chmodFail: "xtcd"}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), backups: i(1), say: "已回滚"}},
		{"文件已更新但守护重启失败：单独退出码", params{restartFail: "1"}, expect{rc: i(3), restarted: i(1), sameAsNew: b(true), backups: i(1), say: "文件已更新"}},
		{"ZIP 多套一层目录：不部署不重启", params{nested: true}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), backups: i(0), leftovers: i(0), say: "ZIP 结构不对"}},
		{"ZIP 根目录是其他模块（id=other）：不部署不重启", params{otherID: true}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), backups: i(0), leftovers: i(0), say: "ZIP 结构不对"}},
		{"模块目录是 v2 安装：不部署不重启", params{v2: true}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), backups: i(0), leftovers: i(0), say: "不支持原地升级"}},
		{"回滚时备份已不在：不删光模块目录", params{fault: "fail", faultFile: "ctl.sh", rmBackup: "1"}, expect{rc: i(2), restarted: i(0), wiped: b(false), say: "回滚未确认"}},
		{"xtcd 写临时名失败：报复制失败并回滚", params{fault: "fail", faultFile: ".xtcd.new"}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), backups: i(1), bkOK: b(true), say: "复制 xtcd 失败"}},
		{"备份复制失败：不动模块", params{fault: "backup_fail", faultFile: "/nonexistent"}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), backups: i(0), leftovers: i(0), say: "备份未确认"}},
		{"备份内容与模块目录不一致：不动模块", params{fault: "backup_corrupt", faultFile: "/nonexistent"}, expect{rc: i(1), restarted: i(0), sameAsBefore: b(true), bkOK: b(false), leftovers: i(0), say: "备份未确认"}},
		{"正在运行的 xtcd 不能原地覆盖：经临时名替换后部署成功", params{fault: "etxtbsy", faultFile: "ctl.sh", when: "always"}, expect{rc: i(0), restarted: i(1), sameAsNew: b(true), backups: i(1), leftovers: i(0)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.e.check(t, run(t, c.p)) })
	}
}
