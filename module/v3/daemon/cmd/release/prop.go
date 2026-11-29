package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// module.prop 的读写：取一行的值、给发布包写版本、重新读取包里写好的版本。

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

// stamp 把 module.prop 的 version 与 versionCode 两行换成 v 的值，其余各行原样保留；缺任何一行都报错。
func stamp(prop []byte, v semver) ([]byte, error) {
	code, err := v.code()
	if err != nil {
		return nil, err
	}
	values := map[string]string{"version": v.tag(), "versionCode": strconv.Itoa(code)}
	all := lines(prop)
	for i, line := range all {
		key, _, isProp := strings.Cut(strings.TrimSpace(line), "=")
		if value, wanted := values[key]; isProp && wanted {
			all[i] = key + "=" + value
			delete(values, key)
		}
	}
	for _, key := range []string{"version", "versionCode"} {
		if _, missing := values[key]; missing {
			return nil, errors.New("module.prop 缺少 " + key + " 行")
		}
	}
	return []byte(strings.Join(all, "\n")), nil
}

// checkStamped 从写好的包里重新读取 module.prop，核对 version 与 versionCode 正是 v 与按公式算出的值。
func checkStamped(zipPath string, v semver) error {
	code, err := v.code()
	if err != nil {
		return err
	}
	prop, err := packedFile(zipPath, "module.prop")
	if err != nil {
		return err
	}
	want := map[string]string{"version": v.tag(), "versionCode": strconv.Itoa(code)}
	for _, key := range []string{"version", "versionCode"} {
		if got := property(prop, key); got != want[key] {
			return fmt.Errorf("%s 里 module.prop 的 %s 是 %q，应为 %s", zipPath, key, got, want[key])
		}
	}
	return nil
}

// packedFile 读包里名为 name 的条目。
func packedFile(zipPath, name string) ([]byte, error) {
	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	file, err := archive.Open(name)
	if err != nil {
		return nil, fmt.Errorf("%s 里读不到 %s: %w", zipPath, name, err)
	}
	defer file.Close()
	return io.ReadAll(file)
}
