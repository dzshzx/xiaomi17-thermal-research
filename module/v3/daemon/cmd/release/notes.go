package main

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// shipped 是随包发布的源码目录：发布说明列出改到它的提交。
const shipped = "module/v3"

// notes 打印一个版本的发布说明（GitHub Release 正文）：源提交、上一版以来改到 module/v3/ 的提交标题，
// 后面接安装包名、校验和文件名与 versionCode。版本说明只在这里生成，仓库里没有逐版的更新日志要预写或补写。
func notes(root string, args []string, stdout io.Writer) error {
	const use = "用法: release notes [--since 上一版tag] <tag>"
	flags := flag.NewFlagSet("release notes", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	since := flags.String("since", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 {
		return usageError(use)
	}
	v, err := parseVersion(flags.Arg(0))
	if err != nil {
		return usageError(err.Error())
	}
	code, err := v.code()
	if err != nil {
		return err
	}
	head, err := git(root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	span := "HEAD"
	if *since != "" {
		span = *since + "..HEAD"
	}
	log, err := git(root, "log", "--no-merges", "--format=- %s（%h）", span, "--", shipped)
	if err != nil {
		return err
	}
	zipName := "xiaomi17_charge_thermal_" + v.tag() + ".zip"
	out := "source_commit: `" + strings.TrimSpace(head) + "`\n\n" +
		changes(*since, strings.TrimSpace(log)) + "\n\n---\n\n" +
		"**安装包**：`" + zipName + "`（KernelSU / Magisk 通用，管理器 → 模块 → 从存储安装）\n\n" +
		"**校验和**：见 `" + zipName + ".sha256`\n\n" +
		"**版本**：`versionCode=" + fmt.Sprint(code) + "`"
	_, err = fmt.Fprintln(stdout, out)
	return err
}

// changes 是正文里的改动一节。
func changes(since, log string) string {
	from := "上一版 " + since + " 以来"
	if since == "" {
		from = "历来"
	}
	if log == "" {
		return from + "没有改到模块源码（" + shipped + "/）的提交。"
	}
	return from + "改到模块源码（" + shipped + "/）的提交：\n\n" + log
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
