package main

import (
	"strings"
	"testing"
)

// tail 是发布说明里安装包信息的一段，@ 换成版本。
func tail(version, code string) string {
	return "\n\n---\n\n" +
		"**安装包**：`xiaomi17_charge_thermal_v" + version + ".zip`（KernelSU / Magisk 通用，管理器 → 模块 → 从存储安装）\n\n" +
		"**校验和**：见 `xiaomi17_charge_thermal_v" + version + ".zip.sha256`\n\n" +
		"**版本**：`versionCode=" + code + "`\n"
}

// 正文列出上一版以来改到 module/v3/ 的提交，不列只改别处的提交与合并提交。
func TestNotesListTheCommitsThatTouchTheModule(t *testing.T) {
	tr := newTree(t)
	tr.gitInit()
	tr.git("tag", "-a", "-m", "v3.0.8", "v3.0.8")
	tr.write("docs/a.md", "说明\n")
	tr.commit("docs: 只改文档")
	tr.write("module/v3/service.sh", "changed\n")
	fix := tr.commit("fix(daemon): 修一处")
	tr.write("module/v3/webroot/main.js", "changed\n")
	ui := tr.commit("feat(webui): 加一项")
	head := tr.git("rev-parse", "HEAD")
	want := "source_commit: `" + head + "`\n\n上一版 v3.0.8 以来改到模块源码（module/v3/）的提交：\n\n" +
		"- feat(webui): 加一项（" + ui + "）\n- fix(daemon): 修一处（" + fix + "）" + tail("3.0.9", "3009")
	if got := tr.ok("notes", "--since", "v3.0.8", "v3.0.9"); got != want {
		t.Errorf("发布说明不符\n得到：%q\n期望：%q", got, want)
	}
	// 不带 v 也行；在子目录里运行读的是仓根
	if code, got, stderr := tr.runIn("module/v3/daemon", "notes", "--since", "v3.0.8", "3.0.9"); code != 0 || got != want {
		t.Errorf("子目录里运行：退出 %d，%q，%q", code, got, stderr)
	}
	// 没有 --since 时列出全部改到模块的提交（第一版的提交也算）
	if got := tr.ok("notes", "v0.0.1"); !strings.Contains(got, "历来改到模块源码（module/v3/）的提交：\n\n- feat(webui)") ||
		!strings.Contains(got, "- feat: 第一版（") || strings.Contains(got, "只改文档") {
		t.Errorf("没有 --since：%q", got)
	}
}

func TestNotesSayWhenTheModuleIsUnchanged(t *testing.T) {
	tr := newTree(t)
	tr.gitInit()
	tr.git("tag", "v3.0.8")
	tr.write("docs/a.md", "说明\n")
	tr.commit("docs: 只改文档")
	got := tr.ok("notes", "--since", "v3.0.8", "v3.0.9")
	if !strings.Contains(got, "\n\n上一版 v3.0.8 以来没有改到模块源码（module/v3/）的提交。"+tail("3.0.9", "3009")) {
		t.Errorf("发布说明不符：%q", got)
	}
}

func TestNotesRefusals(t *testing.T) {
	tr := newTree(t)
	tr.gitInit()
	cases := []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"没给 tag", nil, 2, "用法: release notes"},
		{"多给了参数", []string{"v1.2.3", "v1.2.2"}, 2, "用法: release notes"},
		{"tag 不是纯 vX.Y.Z", []string{"v1.2"}, 2, "版本须是 X.Y.Z"},
		{"超出 versionCode 公式", []string{"v1.2.100"}, 1, "超出 versionCode 公式的范围"},
		{"上一版 tag 不存在", []string{"--since", "v9.9.9", "v9.9.10"}, 1, "git log"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, stderr := tr.run(append([]string{"notes"}, c.args...)...)
			if code != c.code || stdout != "" || !strings.Contains(stderr, c.stderr) {
				t.Errorf("退出 %d，标准输出 %q，标准错误 %q；期望退出 %d、标准错误含 %q", code, stdout, stderr, c.code, c.stderr)
			}
		})
	}
}
