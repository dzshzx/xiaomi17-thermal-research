package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// notes 打印一个版本的发布说明：CHANGELOG.md 里该版本的章节，后面接安装包名、校验和文件名与 versionCode。
// 本地 release.sh 与发布工作流共用。
func notes(root string, args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return usageError("用法: release notes <tag>")
	}
	tag := args[0]
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	changelog, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		return err
	}
	body, found := section(lines(changelog), tag)
	if !found {
		return fmt.Errorf("ERR: CHANGELOG.md 中找不到 %s 章节", tag)
	}
	prop, err := os.ReadFile(filepath.Join(root, "module", "v3", "module.prop"))
	if err != nil {
		return err
	}
	zipName := "xiaomi17_charge_thermal_" + tag + ".zip"
	out := strings.TrimSpace(body) + "\n\n---\n\n" +
		"**安装包**：`" + zipName + "`（KernelSU / Magisk 通用，管理器 → 模块 → 从存储安装）\n\n" +
		"**校验和**：见 `" + zipName + ".sha256`\n\n" +
		"**版本**：`versionCode=" + property(prop, "versionCode") + "`"
	_, err = fmt.Fprintln(stdout, out)
	return err
}

// section 取 `## [tag]` 标题之后、下一个 `## [` 标题之前的各行。
func section(all []string, tag string) (string, bool) {
	for i, line := range all {
		if !strings.HasPrefix(line, "## ["+tag+"]") {
			continue
		}
		rest := all[i+1:]
		for end, line := range rest {
			if strings.HasPrefix(line, "## [") {
				rest = rest[:end]
				break
			}
		}
		return strings.Join(rest, "\n"), true
	}
	return "", false
}

// property 取 module.prop 里第一条非空的 `key=值`；没有时为空串。
func property(prop []byte, key string) string {
	for _, line := range lines(prop) {
		value, isKey := strings.CutPrefix(strings.TrimSpace(line), key+"=")
		if isKey && value != "" {
			return value
		}
	}
	return ""
}

func lines(text []byte) []string {
	return strings.Split(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n")
}
