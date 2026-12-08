// Package nodes 读写 sysfs 节点并按 type 或 glob 发现编号不稳定的节点。
//
// 读取语义逐条照抄 shell 守护（run_core.sh 的 rtemp / rval / rclean）：
// 同一输入得到同一结果，连异常输入的处理也一致（v3.0.0 发布前与 shell 版逐轮对照核对过）。
package nodes

import (
	"bytes"
	"io"
	"os"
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
	var buf [256]byte
	b, err := readSmall(f, &buf)
	if err != nil {
		// 目录等读失败：shell 的 read 循环退出但重定向成功，随后 cat 失败得到空串
		return "", true
	}
	b = bytes.TrimRight(b, "\n")
	if len(b) == 0 {
		return "", true
	}
	return string(b), true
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
	var buf [256]byte
	b, err := readSmall(f, &buf)
	if err != nil {
		return 0, false
	}
	return parseTempBytes(b)
}

func parseTempBytes(b []byte) (int64, bool) {
	neg, digits, n := false, 0, int64(0)
	for _, c := range b {
		if c == ' ' || c == '\r' || c == '\n' {
			continue
		}
		if c == '-' && digits == 0 && !neg {
			neg = true
			continue
		}
		if c < '0' || c > '9' {
			return 0, false
		}
		digits++
		// 范围上限 200000，超过 7 位有效数字必越界；防 int64 溢出同时省去大数处理
		if n <= 200000 {
			n = n*10 + int64(c-'0')
		}
	}
	if digits == 0 {
		return 0, false
	}
	if neg {
		n = -n
	}
	if n < -40000 || n > 200000 {
		return 0, false
	}
	return n, true
}

// ReadFirstLine 等价于 `read -r _v < 文件`：只取第一行并去掉首尾空格与制表符；
// 打不开、读失败或第一行没有换行结尾（read 返回失败）时 ok 为 false。
func ReadFirstLine(path string) (string, bool) {
	if path == "" {
		return "", false
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	var buf [128]byte
	b, err := readLineBytes(f, &buf)
	if err != nil {
		return "", false
	}
	return string(bytes.Trim(b, " \t")), true
}

// ReadLineUint 读取第一行（需以换行结尾、去首尾空格与制表符）并解析为非负整数；
// 空串、负数或含其他字符返回 false。
func ReadLineUint(path string) (int64, bool) {
	if path == "" {
		return 0, false
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	var buf [128]byte
	b, err := readLineBytes(f, &buf)
	if err != nil {
		return 0, false
	}
	b = bytes.Trim(b, " \t")
	if len(b) == 0 {
		return 0, false
	}
	var n int64
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
		d := int64(c - '0')
		if n > (1<<63-1-d)/10 {
			return 0, false
		}
		n = n*10 + d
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

// readSmall 用栈缓冲读完小文件（sysfs 属性多为数字节），装满才回退堆分配续读。
func readSmall(f *os.File, buf *[256]byte) ([]byte, error) {
	n := 0
	for n < len(buf) {
		m, err := f.Read(buf[n:])
		n += m
		if err == io.EOF {
			return buf[:n], nil
		}
		if err != nil {
			return nil, err
		}
	}
	rest, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	out := make([]byte, n+len(rest))
	copy(out, buf[:n])
	copy(out[n:], rest)
	return out, nil
}

// readLineBytes 读出首个 '\n' 之前的字节（不含 '\n'）；没读到 '\n' 返回 os.ErrInvalid。
func readLineBytes(f *os.File, buf *[128]byte) ([]byte, error) {
	n := 0
	for n < len(buf) {
		m, err := f.Read(buf[n:])
		if m > 0 {
			if idx := bytes.IndexByte(buf[n:n+m], '\n'); idx >= 0 {
				return buf[:n+idx], nil
			}
			n += m
		}
		if err == io.EOF {
			return nil, os.ErrInvalid
		}
		if err != nil {
			return nil, err
		}
	}
	rest, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	idx := bytes.IndexByte(rest, '\n')
	if idx < 0 {
		return nil, os.ErrInvalid
	}
	out := make([]byte, n+idx)
	copy(out, buf[:n])
	copy(out[n:], rest[:idx])
	return out, nil
}
