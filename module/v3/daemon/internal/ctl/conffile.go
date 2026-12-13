package ctl

import (
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
)

// splitLines 等价于 `while IFS= read -r line || [ -n "$line" ]`：按换行拆行，
// 最后一行没有换行也保留；行内的 \r 等字符原样保留。
func splitLines(b []byte) []string {
	s := string(b)
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// lineKey 等价于 ctl.sh 的 line_key：配置项名按守护同样去首尾空白（如 "FUSE_TEMP =500"）；不是 键=值 的行为空。
func lineKey(line string) string {
	i := strings.IndexByte(line, '=')
	if i < 0 {
		return ""
	}
	return strings.Trim(line[:i], " \t\r")
}

// confGet 读生效值：与 get 同一规则（# 行跳过、配置项名去空白、值剥行尾注释、空值不覆盖、同名取最后一个非空值），
// 规则实现在 conf.ReadRaw，与守护 load_conf 同源。
func (c *ctx) confGet(key string) string { return conf.ReadRaw(c.confFile()).Get(key) }

// writeConf 把行原样写回（相当于 printf '%s\n'）：先写 config.conf.tmp.<pid> 再改名替换。
// 配置行一律原样写回：dash、mksh 的 echo 会解释 \n、\c 等转义，会把值拆成新的配置行或截断注释后面的内容。
// 返回失败阶段：1 临时文件建不出，2 写入失败，3 改名失败；0 成功。
func (c *ctx) writeConf(lines []string) int {
	tmp := c.confFile() + ".tmp." + strconv.Itoa(os.Getpid())
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return 1
	}
	var sb strings.Builder
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	_, werr := f.WriteString(sb.String())
	cerr := f.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp)
		return 2
	}
	if err := os.Rename(tmp, c.confFile()); err != nil {
		os.Remove(tmp)
		return 3
	}
	return 0
}

// hasLine 等价于 `grep -qxF -- "$want" "$CONF"`：某一整行与 want 完全相同。
func (c *ctx) hasLine(want string) bool {
	b, err := os.ReadFile(c.confFile())
	if err != nil {
		return false
	}
	for _, l := range splitLines(b) {
		if l == want {
			return true
		}
	}
	return false
}

// 配置保存会替换文件本身，锁独立文件才能串行完成读取、改写和读回。
func (c *ctx) lockConfig() (*os.File, error) {
	f, err := os.OpenFile(c.confFile()+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// setKV 等价于 ctl.sh 的 set_kv：写入并读取核对；任何一步失败返回 false，配置保持原样。
// 同名配置项全部写同一值，避免写一处、守护读另一处；没有该项时追加到末尾。
func (c *ctx) setKV(k, v string) bool {
	lock, err := c.lockConfig()
	if err != nil {
		return false
	}
	defer lock.Close()
	if !isFile(c.confFile()) {
		return false
	}
	b, err := os.ReadFile(c.confFile())
	if err != nil {
		return false
	}
	var out []string
	found := false
	for _, line := range splitLines(b) {
		if lineKey(line) == k {
			out = append(out, k+"="+v)
			found = true
		} else {
			out = append(out, line)
		}
	}
	if !found {
		out = append(out, k+"="+v)
	}
	if c.writeConf(out) != 0 {
		return false
	}
	return c.hasLine(k + "=" + v)
}

// setKVMulti 等价于 ctl.sh 的 set_kv_multi：全部校验通过后一次改写文件，任何一步失败配置保持原样。
// 失败时返回要打印的原因。
func (c *ctx) setKVMulti(args []string) (string, bool) {
	lock, err := c.lockConfig()
	if err != nil {
		return "配置文件锁定失败", false
	}
	defer lock.Close()
	if !isFile(c.confFile()) {
		return "配置文件不存在", false
	}
	if len(args) == 0 {
		return "用法: apply KEY=VALUE ...", false
	}
	seen := map[string]bool{}
	for _, a := range args {
		k, v, ok := strings.Cut(a, "=")
		if !ok {
			return "参数格式应为 KEY=VALUE：" + a, false
		}
		if err := conf.Check(k, v); err != nil {
			return err.Error(), false
		}
		if seen[k] {
			return "重复的配置项 " + k, false
		}
		seen[k] = true
	}
	b, err := os.ReadFile(c.confFile())
	if err != nil {
		// shell 的 while 读不到文件时重定向失败，整块按写入失败处理
		return "写入失败", false
	}
	orig := splitLines(b)
	var out []string
	for _, line := range orig {
		hit := ""
		if lk := lineKey(line); lk != "" {
			for _, a := range args {
				if k, _, _ := strings.Cut(a, "="); k == lk {
					hit = a
					break
				}
			}
		}
		if hit != "" {
			out = append(out, hit)
		} else {
			out = append(out, line)
		}
	}
	// 追加判断照 shell 用原文件做 grep -qE "^[[:space:]]*KEY[[:space:]]*="
	for _, a := range args {
		k, _, _ := strings.Cut(a, "=")
		if !anyKeyLine(orig, k) {
			out = append(out, a)
		}
	}
	switch c.writeConf(out) {
	case 1:
		return "无法写入临时文件", false
	case 2:
		return "写入失败", false
	case 3:
		return "替换配置文件失败", false
	}
	return c.verifyLines(args)
}

func (c *ctx) verifyLines(args []string) (string, bool) {
	rb, err := os.ReadFile(c.confFile())
	if err != nil {
		return "读回不一致：" + args[0], false
	}
	have := map[string]bool{}
	for _, l := range splitLines(rb) {
		have[l] = true
	}
	for _, a := range args {
		if !have[a] {
			return "读回不一致：" + a, false
		}
	}
	return "", true
}

const posixSpace = " \t\n\v\f\r"

// anyKeyLine 等价于 grep -qE "^[[:space:]]*$k[[:space:]]*="（k 已校验只含 [A-Z0-9_]，无正则元字符）。
func anyKeyLine(lines []string, k string) bool {
	for _, l := range lines {
		rest, ok := strings.CutPrefix(strings.TrimLeft(l, posixSpace), k)
		if ok && strings.HasPrefix(strings.TrimLeft(rest, posixSpace), "=") {
			return true
		}
	}
	return false
}
