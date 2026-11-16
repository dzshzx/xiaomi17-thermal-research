package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// gitInit 把假仓库变成 git 仓库，提交现有文件；git 配置与身份都隔离，不读本机的全局与系统配置。
func (tr tree) gitInit() {
	tr.t.Helper()
	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid",
	} {
		tr.t.Setenv(key, value)
	}
	tr.git("init", "-q", "-b", "main")
	tr.commit("feat: 第一版")
}

// git 在假仓库里运行 git，返回去掉首尾空白的标准输出。
func (tr tree) git(args ...string) string {
	tr.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", tr.root}, args...)...).CombinedOutput()
	if err != nil {
		tr.t.Fatalf("git %s：%v：%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit 提交工作区的全部改动，返回短哈希。
func (tr tree) commit(subject string) string {
	tr.t.Helper()
	tr.git("add", "-A")
	tr.git("commit", "-q", "--allow-empty", "-m", subject)
	return tr.git("rev-parse", "--short", "HEAD")
}

func TestOnlyPureTagsCountAndTheHighestWins(t *testing.T) {
	cases := []struct {
		name string
		tags []string
		want string
	}{
		{"按数值比，不按字典序", []string{"v3.0.8", "v3.0.10", "v3.0.9"}, "3.0.10"},
		{"大版本优先", []string{"v9.9.9", "v10.0.0", "v2.0.14"}, "10.0.0"},
		{"带后缀、缺段、前导零、不带 v 的都不算", []string{"v3.0.8", "v3.0.9-rc1", "v3.1", "v3.01.0", "3.2.0", "v3.0.9.1", "xv3.3.0"}, "3.0.8"},
		{"前后空白不影响", []string{" v1.0.0\n"}, "1.0.0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, found := highest(c.tags)
			if !found || got.String() != c.want {
				t.Errorf("得到 %v（%v），应为 %s", got, found, c.want)
			}
		})
	}
	if _, found := highest([]string{"v1.0", "release-1"}); found {
		t.Error("没有纯 vX.Y.Z tag 时应报告没有基线")
	}
}

func TestBumpRaisesOneLevel(t *testing.T) {
	base := semver{3, 2, 8}
	for kind, want := range map[string]string{"patch": "3.2.9", "minor": "3.3.0", "major": "4.0.0"} {
		if got, err := base.bump(kind); err != nil || got.String() != want {
			t.Errorf("%s：得到 %v（%v），应为 %s", kind, got, err, want)
		}
	}
	if _, err := base.bump("Patch"); err == nil {
		t.Error("不认识的档位应报错")
	}
}

// versionCode 与历次发布一致，并且随版本单调递增。
func TestVersionCodeMatchesHistoryAndKeepsIncreasing(t *testing.T) {
	for tag, want := range map[string]int{"v2.0.0": 2000, "v2.0.13": 2013, "v2.0.14": 2014, "v3.0.0": 3000, "v3.0.8": 3008, "v3.1.0": 3100, "v4.0.0": 4000} {
		v, _ := parseTag(tag)
		if got, err := v.code(); err != nil || got != want {
			t.Errorf("%s 的 versionCode 是 %d（%v），应为 %d", tag, got, err, want)
		}
	}
	// 公式允许的范围内按版本从小到大走一遍（v2.0.0 到 v5.9.99），versionCode 每一步都变大
	last := 0
	for major := 2; major <= 5; major++ {
		for minor := range 10 {
			for patch := range 100 {
				v := semver{major, minor, patch}
				code, err := v.code()
				if err != nil || code <= last {
					t.Fatalf("%s 的 versionCode %d（%v）不大于上一版的 %d", v.tag(), code, err, last)
				}
				last = code
			}
		}
	}
	for _, v := range []semver{{3, 0, 100}, {3, 10, 0}} {
		if _, err := v.code(); err == nil || !strings.Contains(err.Error(), "超出 versionCode 公式的范围") {
			t.Errorf("%s 应被拒绝：%v", v.tag(), err)
		}
	}
}

func TestVersionCommandPrintsTheNextRelease(t *testing.T) {
	tr := newTree(t)
	tr.gitInit()
	for _, tag := range []string{"v2.0.14", "v3.0.8", "v3.0.10-rc1", "v3.1"} {
		tr.git("tag", tag)
	}
	tr.commit("fix: 下一处")
	if got, want := tr.ok("version"), "previous=v3.0.8\nversion=3.0.9\ntag=v3.0.9\nversion_code=3009\nhead_tag=\n"; got != want {
		t.Errorf("默认 patch：得到 %q，应为 %q", got, want)
	}
	if got := tr.ok("version", "--bump", "minor"); !strings.HasPrefix(got, "previous=v3.0.8\nversion=3.1.0\ntag=v3.1.0\nversion_code=3100\n") {
		t.Errorf("minor：%q", got)
	}
}

// HEAD 已带纯 tag（上次打了 tag 但没发完）：沿用这个版本、不再升档，基线是比它低的最高纯 tag；
// 是否已经发布由发版工作流查 Release 决定。
func TestVersionCommandResumesTheTagOnHead(t *testing.T) {
	tr := newTree(t)
	tr.gitInit()
	tr.git("tag", "v3.0.8")
	tr.commit("fix: 下一处")
	tr.git("tag", "-a", "-m", "v3.0.9", "v3.0.9")
	tr.git("tag", "v3.0.9-rc1")
	want := "previous=v3.0.8\nversion=3.0.9\ntag=v3.0.9\nversion_code=3009\nhead_tag=v3.0.9\n"
	for _, kind := range []string{"patch", "major"} {
		if got := tr.ok("version", "--bump", kind); got != want {
			t.Errorf("%s：得到 %q，应为 %q", kind, got, want)
		}
	}
	// 别的提交上有更高的 tag 也不影响：基线只取低于 HEAD 版本的
	tr.git("tag", "v9.0.0", "HEAD~1")
	if got := tr.ok("version"); got != want {
		t.Errorf("有更高的 tag：%q", got)
	}
	// 第一版就停在 HEAD 上：没有基线
	first := newTree(t)
	first.gitInit()
	first.git("tag", "v0.0.1")
	if got := first.ok("version"); got != "previous=\nversion=0.0.1\ntag=v0.0.1\nversion_code=1\nhead_tag=v0.0.1\n" {
		t.Errorf("第一版续跑：%q", got)
	}
	if code, _, stderr := first.run("version", "--bump", "huge"); code != 2 {
		t.Errorf("续跑时档位照样校验：退出 %d，%q", code, stderr)
	}
}

func TestVersionCommandWithoutTagsStartsFromZero(t *testing.T) {
	tr := newTree(t)
	tr.gitInit()
	if got := tr.ok("version"); got != "previous=\nversion=0.0.1\ntag=v0.0.1\nversion_code=1\nhead_tag=\n" {
		t.Errorf("没有 tag：%q", got)
	}
}

func TestVersionCommandRefusals(t *testing.T) {
	tr := newTree(t)
	for _, args := range [][]string{{"--bump", "huge"}, {"--bump"}, {"extra"}} {
		if code, stdout, stderr := tr.run(append([]string{"version"}, args...)...); code != 2 || stdout != "" {
			t.Errorf("release version %v：退出 %d，标准输出 %q，标准错误 %q", args, code, stdout, stderr)
		}
	}
	// 不是 git 仓库
	if code, _, stderr := tr.run("version"); code != 1 || !strings.Contains(stderr, "git tag") {
		t.Errorf("不是 git 仓库：退出 %d，%q", code, stderr)
	}
}

// --version 只改包里的 module.prop 与文件名，仓库里的 module.prop 不动。
func TestPackWithVersionStampsThePackageOnly(t *testing.T) {
	tr := newTree(t)
	tr.write("module/v3/module.prop", "id=x\nversion=v0.0.0-dev\nversionCode=0\n")
	out := tr.ok("zip", "--no-build", "--version", "v3.0.9", "--suffix", "abc")
	name := "xiaomi17_charge_thermal_v3.0.9_abc.zip"
	if got := tr.zips(); len(got) != 1 || got[0] != name {
		t.Fatalf("产物是 %v，应为 %s", got, name)
	}
	for _, file := range tr.entries(name) {
		if file.Name == "module.prop" {
			if got := content(t, file); got != "id=x\nversion=v3.0.9\nversionCode=3009\n" {
				t.Errorf("包里的 module.prop 是 %q", got)
			}
		}
	}
	if !strings.Contains(out, "OK: 包里 module.prop 是 version=v3.0.9 versionCode=3009\n") {
		t.Errorf("没有打印读回结果：%q", out)
	}
	if raw, _ := os.ReadFile(tr.path("module/v3/module.prop")); string(raw) != "id=x\nversion=v0.0.0-dev\nversionCode=0\n" {
		t.Errorf("仓库里的 module.prop 被改成了 %q", raw)
	}
	for _, bad := range []string{"3.0", "3.0.9-rc1", "x"} {
		if code, _, stderr := tr.run("zip", "--no-build", "--version", bad); code != 2 || !strings.Contains(stderr, "版本须是 X.Y.Z") {
			t.Errorf("--version %s：退出 %d，%q", bad, code, stderr)
		}
	}
	tr.write("module/v3/module.prop", "id=x\n")
	if code, _, stderr := tr.run("zip", "--no-build", "--version", "3.0.9"); code != 1 || !strings.Contains(stderr, "module.prop 缺少 version 行") {
		t.Errorf("module.prop 没有版本行：退出 %d，%q", code, stderr)
	}
}
