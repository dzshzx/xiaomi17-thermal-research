package nodes

import (
	"os"
)

// Write 等价于 shell 的 `echo "$v" > path`：写入值加换行；打不开或写失败返回 error。
// sysfs 忽略末尾换行，普通文件（离线测试）则与 shell 写出的字节一致。
func Write(path, v string) error {
	if path == "" {
		return os.ErrNotExist
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	var werr error
	if len(v) < 128 {
		var buf [128]byte
		n := copy(buf[:], v)
		buf[n] = '\n'
		_, werr = f.Write(buf[:n+1])
	} else {
		_, werr = f.WriteString(v + "\n")
	}
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// WriteCheck 写入后重新读取，读出值等于写入值才返回 true（写失败也返回 false）。
func WriteCheck(path, v string) bool {
	if Write(path, v) != nil {
		return false
	}
	got, _ := ReadValue(path)
	return got == v
}

// Exists 等价于 `[ -e path ]`。
func Exists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// IsFile 等价于 `[ -f path ]`（跟随符号链接）。
func IsFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// IsDir 等价于 `[ -d path ]`。
func IsDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// Readable 等价于 `[ -r path ]`：按实际能否打开判断（root 下权限位不可靠）。
func Readable(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	f.Close()
	return true
}
