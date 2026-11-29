// release 是发布用的构建工具，只在开发机与 CI 上运行，不进模块包。
//
//	子命令 `release version [--bump patch|minor|major]`
//	    按最高的纯 vX.Y.Z tag 升一档，打印这次的版本、tag 与 versionCode；HEAD 已带纯 tag 时沿用它（version.go）
//	子命令 `release zip [--version X.Y.Z] [--suffix 标记] [--no-build] [--thermal-payload 目录] [--thermal-payload-nogpu 目录]`
//	    `[--thermal-payload-nochg 目录] [--thermal-payload-nogpu-nochg 目录]`
//	    把 module/v3 打成 KernelSU/Magisk 可刷入的 zip，产物在 module/release/；--version 把版本与 versionCode
//	    写进包里的 module.prop 并从写好的包里回读核对，不给时是仓库里的开发占位版本（zip.go、prop.go）
//	子命令 `release notes [--since 上一版tag] <tag>`
//	    生成该版本的发布说明（源提交、上一版以来改到 module/v3/ 的提交、安装包信息），写到标准输出（notes.go）
//
// 在仓库里任何目录都能运行：`go -C module/v3/daemon run ./cmd/release zip`。仓根取当前目录往上第一个
// 含 module/v3/module.prop 的目录；命令行里的相对路径按仓根解析。
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

const usage = "用法: release version [--bump patch|minor|major] | release zip [--version X.Y.Z] [--suffix 标记] [--no-build] [--thermal-payload 目录 ...] | release notes [--since 上一版tag] <tag>"

// usageError 是命令行写法的错误，退出码 2；其余错误退出码 1。
type usageError string

func (e usageError) Error() string { return string(e) }

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(run(dir, os.Args[1:], os.Stdout, os.Stderr))
}

func run(dir string, args []string, stdout, stderr io.Writer) int {
	err := dispatch(dir, args, stdout, stderr)
	if err == nil {
		return 0
	}
	fmt.Fprintln(stderr, err)
	if errors.As(err, new(usageError)) {
		return 2
	}
	return 1
}

func dispatch(dir string, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError(usage)
	}
	root, err := repoRoot(dir)
	if err != nil {
		return err
	}
	switch args[0] {
	case "zip":
		return pack(root, args[1:], stdout, func() error { return buildDaemon(root, stderr) })
	case "version":
		return next(root, args[1:], stdout)
	case "notes":
		return notes(root, args[1:], stdout)
	}
	return usageError(usage)
}

// repoRoot 从 dir 往上找含 module/v3/module.prop 的目录。
func repoRoot(dir string) (string, error) {
	for at := dir; ; at = filepath.Dir(at) {
		if isFile(filepath.Join(at, "module", "v3", "module.prop")) {
			return at, nil
		}
		if at == filepath.Dir(at) {
			return "", fmt.Errorf("%s 不在仓库里：往上找不到 module/v3/module.prop", dir)
		}
	}
}

// buildDaemon 重新构建 xtcd，避免把过期二进制打进包；构建脚本的标准输出不显示。
func buildDaemon(root string, stderr io.Writer) error {
	build := exec.Command("bash", filepath.Join(root, "scripts", "build_daemon.sh"))
	build.Stderr = stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("scripts/build_daemon.sh 失败: %w", err)
	}
	return nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
