package ctl

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// snapshot 一次打印守护存活、版本、状态、配置哈希、配置文件里的原始值（cf.*，conf.ReadRaw 的结果，
// 缺项或空值打印为空，不做回落）与频率表（WebUI 用）。生效值由页面按 internal/conf 的回落规则自己算，
// 两边按 internal/conf/testdata/effective_cases.json 核对。
func (c *ctx) snapshot() {
	if p, ok := findDaemon(c.e); ok {
		c.println("meta.alive=1")
		c.println("meta.pid=" + strconv.Itoa(p))
	} else {
		c.println("meta.alive=0")
		c.println("meta.pid=")
	}
	c.println("meta.version=" + propValue(c.e.ModFile("module.prop"), "version"))
	c.println("meta.now=" + strconv.FormatInt(time.Now().Unix(), 10))
	sha := ""
	var raw conf.Raw
	if b, err := os.ReadFile(c.confFile()); err == nil {
		s := sha256.Sum256(b)
		sha = hex.EncodeToString(s[:])
		raw = conf.ParseRaw(b)
	}
	c.println("meta.conf_sha=" + sha)
	if b, err := os.ReadFile(c.stateFile()); err == nil {
		for _, line := range splitLines(b) {
			if strings.Contains(line, "=") {
				c.println("st." + line)
			}
		}
	}
	for _, k := range conf.Keys {
		c.println("cf." + k + "=" + raw.Get(k))
	}
	// 与 shell 的 `sh ctl.sh freqs | tr '\n' ' '` 相同：每档后跟一个空格
	joined := func(fs []string) string {
		var sb strings.Builder
		for _, f := range fs {
			sb.WriteString(f)
			sb.WriteByte(' ')
		}
		return sb.String()
	}
	ftb, _ := os.ReadFile(c.e.ModFile("freq_table.conf"))
	c.println("fq.f0=" + joined(strings.Fields(c.freqs0From(ftb))))
	c.println("fq.f6=" + joined(strings.Fields(c.freqs6From(ftb))))
	c.println("fq.boost=" + joined(c.boostFreqs()))
	c.println("fq.gpu=" + joined(strings.Fields(c.gpuFreqs())))
}

// freqs0 是运行曲线可选的频率档位来源（Hz，降序），供 WebUI 生成下拉选项。
// 来源与守护相同：freq_table.conf 的 F0，避免用户手输非法值；缺失时回退 sysfs 并按数值降序。
func (c *ctx) freqs0() string {
	b, _ := os.ReadFile(c.e.ModFile("freq_table.conf"))
	return c.freqs0From(b)
}

func (c *ctx) freqs0From(ftb []byte) string {
	if f := propValueBytes(ftb, "F0"); f != "" {
		return f
	}
	return strings.Join(sortDesc(readFile(c.e.Sys(paths.P0Avail))), " ")
}

// freqs6 是 Prime 核（policy6 / cpu-cluster1）可选频率档位，供 WebUI 第二列下拉使用。
func (c *ctx) freqs6() string {
	b, _ := os.ReadFile(c.e.ModFile("freq_table.conf"))
	return c.freqs6From(b)
}

func (c *ctx) freqs6From(ftb []byte) string {
	if f := propValueBytes(ftb, "F6"); f != "" {
		return f
	}
	return readFile(c.e.Sys(paths.P6BoostFq)) + " " + strings.Join(sortDesc(readFile(c.e.Sys(paths.P6Avail))), " ")
}

// boostFreqs 等价于 `cat scaling_boost_frequencies | tr ' ' '\n' | grep -v '^$'`。
func (c *ctx) boostFreqs() []string {
	var out []string
	out = append(out, strings.FieldsFunc(readFile(c.e.Sys(paths.P6BoostFq)), func(r rune) bool { return r == ' ' || r == '\n' })...)
	return out
}

// gpuFreqs 与守护同源：gpu_freq_table.conf 的 G0（state 0 = 最高频，降序），缺失回退 sysfs。
func (c *ctx) gpuFreqs() string {
	if g := propValue(c.e.ModFile("gpu_freq_table.conf"), "G0"); g != "" {
		return g
	}
	return readFile(c.e.Sys(paths.GPUAvail))
}

func readFile(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

// sortDesc 等价于 `tr ' ' '\n' | sort -rn`（空段丢弃，与随后的分词结果一致）：按前导数字降序，
// 非数字按 0；数值相同时按 sort 的兜底规则逆序比较整行字节。
func sortDesc(s string) []string {
	fs := strings.Fields(s)
	num := func(x string) int64 {
		i := 0
		for i < len(x) && x[i] >= '0' && x[i] <= '9' {
			i++
		}
		n, _ := strconv.ParseInt(x[:i], 10, 64)
		return n
	}
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := num(fs[i]), num(fs[j])
		if a != b {
			return a > b
		}
		return fs[i] > fs[j]
	})
	return fs
}
