// Package cli 提供 xtctool 各子命令共用的参数解析、路径处理与 JSON 输出辅助函数。
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// ErrUsage 标记用法错误；遇到该错误时命令以退出码 2 退出。
var ErrUsage = errors.New("usage")

// Args 保存解析后的命令参数：按顺序排列的位置参数，以及各类选项。
type Args struct {
	Pos    []string
	Values map[string]string
	Flags  map[string]bool
}

// Parse 将 args 拆分为位置参数与选项。valued 列出需要取值的选项（支持 `--name value` 或
// `--name=value`）；flags 列出无值开关选项；want 为期望的位置参数精确数量。
func Parse(args []string, want int, valued, flags []string) (Args, error) {
	a := Args{Values: map[string]string{}, Flags: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		s := args[i]
		if !strings.HasPrefix(s, "--") {
			a.Pos = append(a.Pos, s)
			continue
		}
		name, val, hasVal := strings.Cut(s[2:], "=")
		switch {
		case slices.Contains(flags, name) && !hasVal:
			a.Flags[name] = true
		case slices.Contains(valued, name) && hasVal:
			a.Values[name] = val
		case slices.Contains(valued, name) && i+1 < len(args):
			i++
			a.Values[name] = args[i]
		default:
			return a, fmt.Errorf("%w: unrecognized or incomplete option %s", ErrUsage, s)
		}
	}
	if len(a.Pos) != want {
		return a, fmt.Errorf("%w: expected %d arguments, got %d", ErrUsage, want, len(a.Pos))
	}
	return a, nil
}

// Resolve 将 path 转为绝对路径并解析其最长已存在前缀中的符号链接，因此也适用于尚未创建的路径。
func Resolve(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rest := ""
	cur := abs
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest), nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// Within 判断 dst 是否就是 dir 或位于 dir 之下。
func Within(dst, dir string) bool {
	return dst == dir || strings.HasPrefix(dst, strings.TrimSuffix(dir, "/")+"/")
}

// Exists 判断 path 是否存在（悬空符号链接也算存在）。
func Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Glob 返回 dir 下匹配 pattern 的文件名（按字典序排列）。
func Glob(dir, pattern string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(globEscape(dir), pattern))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	sort.Strings(names)
	return names, nil
}

func globEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)
	return r.Replace(s)
}

// WriteNew 创建尚不存在的 dir 及其父目录，然后按 order 顺序写入各文件。
func WriteNew(dir string, files map[string][]byte, order []string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	for _, name := range order {
		if err := os.WriteFile(filepath.Join(dir, name), files[name], 0o644); err != nil {
			return err
		}
	}
	return nil
}

// HelpError 携带帮助文本，命令将其打印到标准输出后以退出码 0 退出。
type HelpError struct{ Text string }

func (e HelpError) Error() string { return e.Text }

// Help 将帮助文本包装为 HelpError。
func Help(text string) error { return HelpError{text} }

// FindUp 从工作目录逐级向上查找第一个存在的 dir/rel；这些工具需在仓库工作区目录内运行。
func FindUp(rel string) (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		p := filepath.Join(dir, rel)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("%s not found above the working directory: run inside the repository checkout", rel)
		}
		dir = parent
	}
}

// WriteJSON 将 v 编码为 JSON 并追加换行，每层缩进为 indent（"" 表示单行输出），不转义 `<`、`>` 和 `&`。
func WriteJSON(w io.Writer, v any, indent string) error {
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false)
	e.SetIndent("", indent)
	return e.Encode(v)
}

// WriteJSONFile 使用 WriteJSON 将 v 写入 path。
func WriteJSONFile(path string, v any, indent string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = WriteJSON(f, v, indent)
	return errors.Join(err, f.Close())
}
