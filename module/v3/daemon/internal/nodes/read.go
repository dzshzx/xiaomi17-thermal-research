// Package nodes 读写 sysfs 节点并按 type 或 glob 发现编号不稳定的节点。
//
// 读取语义逐条照抄 shell 守护（run_core.sh 的 rtemp / rval / rclean）：
// 同一输入得到同一结果，连异常输入的处理也一致（v3.0.0 发布前与 shell 版逐轮对拍过）。
package nodes

import (
	"io"
	"os"
	"strconv"
	"strings"
)

// ReadValue 等价于 shell 的 rval：返回文件内容去掉末尾全部换行（命令替换语义）。
// 打不开文件返回 false；空文件或目录返回 ("", true)。
func ReadValue(path string) (string, bool) {
	if path == "" {
		return "", false
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	b, err := readAll(f)
	if err != nil {
		// 目录等读失败：shell 的 read 循环退出但重定向成功，随后 cat 失败得到空串
		return "", true
	}
	return strings.TrimRight(string(b), "\n"), true
}

// ReadClean 等价于 rclean：rval 的结果再去掉空格、CR 与换行；总是有返回值。
func ReadClean(path string) string {
	v, _ := ReadValue(path)
	return cleanWS(v)
}

func cleanWS(v string) string {
	if !strings.ContainsAny(v, " \r\n") {
		return v
	}
	return strings.NewReplacer(" ", "", "\r", "", "\n", "").Replace(v)
}

// ReadTemp 等价于 rtemp：合法整数读数（可带前导负号，范围 -40000..200000）才返回 true。
// 多行内容先把各行拼起来，再去掉空格、CR、换行；其他非数字字符、空串、单独的负号、负号不在首位都算无效。
// 超出 int64 的数字按无效处理（shell 下各家算术宽度不同，真实节点不会出现）。
func ReadTemp(path string) (int64, bool) {
	if path == "" {
		return 0, false
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	b, err := readAll(f)
	if err != nil {
		return 0, false
	}
	v := strings.ReplaceAll(string(b), "\n", "")
	v = cleanWS(v)
	if v == "" || v == "-" {
		return 0, false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c == '-' && i == 0 {
			continue
		}
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < -40000 || n > 200000 {
		return 0, false
	}
	return n, true
}

// ReadTempOpt 把 ReadTemp 的结果表示成「空或整数」：读不到为 nil。
func ReadTempOpt(path string) *int64 {
	n, ok := ReadTemp(path)
	if !ok {
		return nil
	}
	return &n
}

// ReadInt 读 ReadValue 的结果并解析成整数；空串或非数字返回 false。
func ReadInt(path string) (int64, bool) {
	v, ok := ReadValue(path)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func readAll(f *os.File) ([]byte, error) { return io.ReadAll(f) }
