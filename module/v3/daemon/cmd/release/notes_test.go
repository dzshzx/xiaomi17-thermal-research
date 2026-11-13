package main

import (
	"strings"
	"testing"
)

const changelog = `# 更新日志

说明文字。

## [v1.2.3] — 2026-11-13

### 修复

- 第一条
- 第二条

## [v1.2.2] — 2026-11-12（未发布）

- 上一版

## [v1.2] — 更早

- 最后一节

`

const tail = "\n\n---\n\n" +
	"**安装包**：`xiaomi17_charge_thermal_v@.zip`（KernelSU / Magisk 通用，管理器 → 模块 → 从存储安装）\n\n" +
	"**校验和**：见 `xiaomi17_charge_thermal_v@.zip.sha256`\n\n" +
	"**版本**：`versionCode=1203`\n"

func TestNotesAreTheVersionsSectionAndThePackageFacts(t *testing.T) {
	cases := []struct{ name, tag, changelog, body string }{
		{"带 v 的 tag", "v1.2.3", changelog, "### 修复\n\n- 第一条\n- 第二条"},
		{"不带 v 的 tag", "1.2.3", changelog, "### 修复\n\n- 第一条\n- 第二条"},
		{"中间一节", "v1.2.2", changelog, "- 上一版"},
		{"最后一节到文件末尾", "v1.2", changelog, "- 最后一节"},
		{"CRLF 换行", "v1.2.3", strings.ReplaceAll(changelog, "\n", "\r\n"), "### 修复\n\n- 第一条\n- 第二条"},
		{"下一节的标题不是版本号", "v0.2", changelog + "## [v0.2]\n\n- 这一节\n\n## [未发布]\n\n- 不属于这一节\n", "- 这一节"},
		{"空章节", "v0.1", changelog + "## [v0.1]\n## [v0.0]\n", ""},
		{"同名标题取第一个", "v1.2.3", changelog + "## [v1.2.3]\n\n- 重复\n", "### 修复\n\n- 第一条\n- 第二条"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			tr.write("CHANGELOG.md", c.changelog)
			want := c.body + strings.ReplaceAll(tail, "@", strings.TrimPrefix(c.tag, "v"))
			if got := tr.ok("notes", c.tag); got != want {
				t.Errorf("发布说明不符\n得到：%q\n期望：%q", got, want)
			}
		})
	}
}

func TestNotesReadTheRepositoryNotTheWorkingDirectory(t *testing.T) {
	tr := newTree(t)
	tr.write("CHANGELOG.md", changelog)
	tr.write("module/v3/daemon/CHANGELOG.md", "## [v1.2.2]\n\n- 不是这一份\n")
	code, stdout, stderr := tr.runIn("module/v3/daemon", "notes", "v1.2.2")
	if code != 0 || !strings.HasPrefix(stdout, "- 上一版\n") {
		t.Errorf("退出 %d，标准输出 %q，标准错误 %q", code, stdout, stderr)
	}
}

func TestNotesTakeTheFirstVersionCodeOfModuleProp(t *testing.T) {
	cases := []struct{ name, prop, want string }{
		{"前后有空白", "version=v1\n  versionCode= 77 \r\nversionCode=88\n", "versionCode= 77`\n"},
		{"空值的那行跳过", "versionCode=\nversionCode=88\n", "versionCode=88`\n"},
		{"没有这一行", "version=v1\nversionCodes=9\n", "versionCode=`\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			tr.write("CHANGELOG.md", changelog)
			tr.write("module/v3/module.prop", c.prop)
			if got := tr.ok("notes", "v1.2.3"); !strings.HasSuffix(got, "**版本**：`"+c.want) {
				t.Errorf("版本行不符：%q", got)
			}
		})
	}
}

func TestNotesRefusals(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		break_ func(tree)
		code   int
		stderr string
	}{
		{"没有这个版本", []string{"v9.9.9"}, nil, 1, "ERR: CHANGELOG.md 中找不到 v9.9.9 章节\n"},
		{"只是某个版本号的前缀", []string{"v1"}, nil, 1, "ERR: CHANGELOG.md 中找不到 v1 章节\n"},
		{"tag 按字面比，不当正则", []string{"v1.2.[23]"}, nil, 1, "ERR: CHANGELOG.md 中找不到 v1.2.[23] 章节\n"},
		{"标题不在行首", []string{"v0.5"}, func(tr tree) { tr.write("CHANGELOG.md", changelog+" ## [v0.5]\n") }, 1, "ERR: CHANGELOG.md 中找不到 v0.5 章节\n"},
		{"没给 tag", nil, nil, 2, "用法: release notes <tag>\n"},
		{"多给了参数", []string{"v1.2.3", "v1.2.2"}, nil, 2, "用法: release notes <tag>\n"},
		{"没有 CHANGELOG.md", []string{"v1.2.3"}, func(tr tree) { tr.remove("CHANGELOG.md") }, 1, "CHANGELOG.md"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			tr.write("CHANGELOG.md", changelog)
			if c.break_ != nil {
				c.break_(tr)
			}
			code, stdout, stderr := tr.run(append([]string{"notes"}, c.args...)...)
			if code != c.code || stdout != "" || !strings.Contains(stderr, c.stderr) {
				t.Errorf("退出 %d，标准输出 %q，标准错误 %q；期望退出 %d、标准错误含 %q", code, stdout, stderr, c.code, c.stderr)
			}
		})
	}
}
