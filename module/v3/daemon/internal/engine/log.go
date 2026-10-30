package engine

import (
	"bytes"
	"fmt"
	"os"
)

// 日志只由本守护追加；logDirty 表示写过日志，下一轮才检查大小（对应 LOG_DIRTY）。
const (
	logMaxBytes  = 131072
	logKeepLines = 400
)

func (e *Engine) stamp() string { return e.now().Format("2006-01-02 15:04:05") }

// appendLog 追加一行原文；打不开或写失败静默忽略（shell 的 2>/dev/null）。
func (e *Engine) appendLog(line string) {
	f, err := os.OpenFile(e.logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	f.WriteString(line + "\n")
	f.Close()
}

// Logf 等价于 shell 的 log：`YYYY-mm-dd HH:MM:SS [run] 文案`；同时实现 layer.Logger。
func (e *Engine) Logf(format string, args ...any) {
	e.appendLog(e.stamp() + " [run] " + fmt.Sprintf(format, args...))
	e.logDirty = true
}

func (e *Engine) log(msg string) { e.Logf("%s", msg) }

// trimLog 等价于主循环开头的大小检查：超过 131072 字节只保留最后 400 行（tail -n 400 > tmp && mv）。
func (e *Engine) trimLog() {
	if !e.logDirty {
		return
	}
	e.logDirty = false
	st, err := os.Stat(e.logPath)
	if err != nil || st.Size() <= logMaxBytes {
		return
	}
	b, err := os.ReadFile(e.logPath)
	if err != nil {
		return
	}
	tmp := e.logPath + ".tmp"
	if os.WriteFile(tmp, tailLines(b, logKeepLines), 0o644) != nil {
		return
	}
	os.Rename(tmp, e.logPath)
}

// tailLines 等价于 tail -n n：末尾没有换行的残行也算一行。
func tailLines(b []byte, n int) []byte {
	end := len(b)
	if end > 0 && b[end-1] == '\n' {
		end--
	}
	i := end
	for c := 0; c < n; c++ {
		j := bytes.LastIndexByte(b[:i], '\n')
		if j < 0 {
			return b
		}
		if c == n-1 {
			return b[j+1:]
		}
		i = j
	}
	return b
}
