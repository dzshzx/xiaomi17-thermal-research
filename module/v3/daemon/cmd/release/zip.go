package main

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// runFiles 是 module/v3 里随包发布的运行文件，按包内顺序；守护二进制排在它们之后。新增运行文件须加在这里
// （zip_test.go 用 git ls-files 独立推出期望清单，漏加会变红）。
var runFiles = []string{
	"module.prop", "service.sh", "action.sh", "uninstall.sh",
	"ctl.sh", "clean.sh", "customize.sh", "config.default.conf",
	"freq_table.conf", "gpu_freq_table.conf", "system.prop",
	"webroot/index.html", "webroot/coui.css", "webroot/app.css", "webroot/pure.js", "webroot/icons.js", "webroot/kit.js",
	"webroot/app.js", "webroot/charts.js", "webroot/pages.js", "webroot/sheets.js", "webroot/main.js",
}

const daemonBinary = "xtcd"

// payloadDirs 是配置层载荷在包内的目录，按包内顺序：完整载荷在前，其余变体都要求同时有完整载荷。
// 载荷是 xtctool dyntj-strip（tools/）的输出（含 manifest.json），默认取 module/v3 下的同名目录。
var payloadDirs = []string{"thermal", "thermal-nogpu", "thermal-nochg", "thermal-nogpu-nochg"}

var suffixRule = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)

// 包内每个条目的修改时间固定，同一源码打出相同的包。
const (
	zipDate = (2026-1980)<<9 | 10<<5 | 5
	zipTime = 12 << 11
)

type entry struct {
	name string
	perm uint32
	data []byte
}

// pack 把 module/v3 打成 module/release/xiaomi17_charge_thermal_v<版本>[_<标记>].zip。给了 --version 时，包里
// module.prop 的 version 与 versionCode 换成这个版本与按公式算出的 versionCode（仓库里的文件不动），写好后从
// 包里读回核对；没给时照搬仓库里的 module.prop（开发占位版本）。
// build 重新构建 xtcd（--no-build 时不调用）；打包前核对 xtcd 是 arm64 静态 ELF 并打印它的 SHA-256，
// 逐文件核对载荷与 manifest 的 output_sha256，不一致即中止。
func pack(root string, args []string, stdout io.Writer, build func() error) error {
	flags := flag.NewFlagSet("release zip", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	payloads := map[string]*string{}
	for _, name := range payloadDirs {
		payloads[name] = flags.String(strings.Replace(name, "thermal", "thermal-payload", 1), "", "")
	}
	suffix := flags.String("suffix", "", "")
	release := flags.String("version", "", "")
	noBuild := flags.Bool("no-build", false, "")
	if err := flags.Parse(args); err != nil {
		return usageError(err.Error() + "\n" + usage)
	}
	if flags.NArg() > 0 {
		return usageError("多余的参数: " + strings.Join(flags.Args(), " ") + "\n" + usage)
	}
	src := filepath.Join(root, "module", "v3")
	version, stamped, err := packVersion(src, *release)
	if err != nil {
		return err
	}
	name := "xiaomi17_charge_thermal_v" + version
	if *suffix != "" {
		if !suffixRule.MatchString(*suffix) {
			return errors.New("suffix 只允许字母数字点和短横线")
		}
		name += "_" + *suffix
	}
	extra, err := payloadEntries(root, src, payloads)
	if err != nil {
		return err
	}
	if !*noBuild {
		if err := build(); err != nil {
			return err
		}
	}
	entries, err := moduleEntries(src, stdout)
	if err != nil {
		return err
	}
	if stamped != nil {
		replaceData(entries, "module.prop", stamped)
	}
	entries = append(entries, extra...)
	packed, err := writeZip(entries)
	if err != nil {
		return err
	}
	out := filepath.Join(root, "module", "release", name+".zip")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(out, packed, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "built: %s (%d bytes, %d files)\n", out, len(packed), len(entries))
	for _, e := range entries {
		fmt.Fprintf(stdout, "  %-24s %6d\n", e.name, len(e.data))
	}
	if stamped == nil {
		return nil
	}
	return readBack(out, version, stdout)
}

// readBack 从写好的包里读回 module.prop，核对版本与 versionCode 是 --version 给的那一版。
func readBack(out, version string, stdout io.Writer) error {
	v, err := parseVersion(version)
	if err != nil {
		return err
	}
	if err := checkStamped(out, v); err != nil {
		return err
	}
	code, err := v.code()
	fmt.Fprintf(stdout, "OK: 包里 module.prop 是 version=%s versionCode=%d\n", v.tag(), code)
	return err
}

// packVersion 定包的版本：给了 release 时是它，并返回写好版本的 module.prop；没给时取仓库里 module.prop 的
// version，第二个返回值为 nil。
func packVersion(src, release string) (string, []byte, error) {
	if release == "" {
		version, err := moduleVersion(src)
		return version, nil, err
	}
	v, err := parseVersion(release)
	if err != nil {
		return "", nil, usageError(err.Error())
	}
	prop, err := os.ReadFile(filepath.Join(src, "module.prop"))
	if err != nil {
		return "", nil, err
	}
	stamped, err := stamp(prop, v)
	return v.String(), stamped, err
}

// moduleVersion 取 module.prop 的 version，去掉开头的 v；没有这一行时是 0.0.0。
func moduleVersion(src string) (string, error) {
	prop, err := os.ReadFile(filepath.Join(src, "module.prop"))
	if err != nil {
		return "", err
	}
	if version := property(prop, "version"); version != "" {
		return strings.TrimLeft(version, "v"), nil
	}
	return "0.0.0", nil
}

// replaceData 把名为 name 的条目内容换成 data。
func replaceData(entries []entry, name string, data []byte) {
	for i := range entries {
		if entries[i].name == name {
			entries[i].data = data
		}
	}
}

// moduleEntries 读守护二进制与运行文件：.sh 与 xtcd 是 755，其余 644。
func moduleEntries(src string, stdout io.Writer) ([]entry, error) {
	path := filepath.Join(src, daemonBinary)
	daemon, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("缺少文件: " + daemonBinary + "（先运行 scripts/build_daemon.sh）")
	}
	if err := checkDaemon(daemon, path); err != nil {
		return nil, err
	}
	digest := sha256.Sum256(daemon)
	fmt.Fprintln(stdout, "xtcd sha256: "+hex.EncodeToString(digest[:]))
	entries := make([]entry, 0, len(runFiles)+1)
	for _, name := range runFiles {
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return nil, errors.New("缺少文件: " + name)
		}
		perm := uint32(0o644)
		if strings.HasSuffix(name, ".sh") {
			perm = 0o755
		}
		entries = append(entries, entry{name, perm, data})
	}
	return append(entries, entry{daemonBinary, 0o755, daemon}), nil
}

// checkDaemon：xtcd 须是 arm64 静态可执行 ELF（EI_CLASS=64 位，e_type=EXEC，e_machine=AArch64）。
func checkDaemon(daemon []byte, path string) error {
	if len(daemon) < 20 || string(daemon[:4]) != "\x7fELF" || daemon[4] != 2 {
		return errors.New("xtcd 不是 64 位 ELF: " + path)
	}
	kind, machine := binary.LittleEndian.Uint16(daemon[16:]), binary.LittleEndian.Uint16(daemon[18:])
	if kind != 2 || machine != 183 {
		return fmt.Errorf("xtcd 不是 arm64 静态可执行文件（e_type=%d e_machine=%d）: %s", kind, machine, path)
	}
	return nil
}

// payloadEntries 收集各载荷目录的文件，再给每个目录接一份 manifest.txt。chosen 里为空的取 module/v3 下的同名
// 目录（不存在就不带这一份），相对路径按仓根解析。
func payloadEntries(root, src string, chosen map[string]*string) ([]entry, error) {
	var files, manifests []entry
	full := false
	for _, name := range payloadDirs {
		dir := *chosen[name]
		switch {
		case dir == "" && isDir(filepath.Join(src, name)):
			dir = filepath.Join(src, name)
		case dir == "":
			continue
		case !filepath.IsAbs(dir):
			dir = filepath.Join(root, dir)
		}
		if name != payloadDirs[0] && !full {
			return nil, errors.New("--" + strings.Replace(name, "thermal", "thermal-payload", 1) + " 需要同时提供 --thermal-payload")
		}
		payload, manifest, err := readPayload(dir, name)
		if err != nil {
			return nil, err
		}
		full = true
		files = append(files, payload...)
		manifests = append(manifests, entry{name + "/manifest.txt", 0o644, manifest})
	}
	return append(files, manifests...), nil
}

// readPayload 按 dir/manifest.json 读一份载荷，逐文件核对 output_sha256；manifest.txt 每个文件一行
// `文件名 源哈希 产物哈希`。
func readPayload(dir, prefix string) ([]entry, []byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, nil, err
	}
	var manifest struct {
		Files []struct {
			Name   string `json:"name"`
			Source string `json:"source_sha256"`
			Output string `json:"output_sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", filepath.Join(dir, "manifest.json"), err)
	}
	var entries []entry
	var listing bytes.Buffer
	for _, file := range manifest.Files {
		if file.Name != filepath.Base(file.Name) || file.Name == ".." {
			return nil, nil, fmt.Errorf("载荷 manifest 的文件名须是不带目录的文件名: %q", file.Name)
		}
		path := filepath.Join(dir, file.Name)
		if !isFile(path) {
			return nil, nil, errors.New("载荷缺少文件: " + file.Name)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		if digest := sha256.Sum256(data); hex.EncodeToString(digest[:]) != file.Output {
			return nil, nil, errors.New("载荷哈希与 manifest 不符: " + path)
		}
		entries = append(entries, entry{prefix + "/" + file.Name, 0o644, data})
		fmt.Fprintf(&listing, "%s %s %s\n", file.Name, file.Source, file.Output)
	}
	return entries, listing.Bytes(), nil
}

// writeZip 按 ZIP 格式写出各条目：每条一个本地文件头接 deflate 数据，随后是中央目录与结尾记录。
// 条目头的取值与历次发布的包相同：解压所需版本 2.0、无标志位、无扩展字段与数据描述符、固定时间；中央目录里
// 制作方记为 Unix 2.0，外部属性高 16 位是权限、低 16 位是 0x8000。不写 zip64：模块包远小于 4GB，条目数满
// 65535 即拒绝（这个值在结尾记录里另有含义）。
func writeZip(entries []entry) ([]byte, error) {
	if len(entries) >= 0xffff {
		return nil, fmt.Errorf("条目数 %d 超出 ZIP 的上限", len(entries))
	}
	var out, directory bytes.Buffer
	var compressor deflater
	le := binary.LittleEndian
	for _, e := range entries {
		packed, err := compressor.deflate(e.data)
		if err != nil {
			return nil, err
		}
		// 两种条目头共有的一段：解压所需版本、标志位、压缩方法、时间、日期、CRC、压缩后与原始大小、文件名与扩展字段长度
		shared := make([]byte, 26)
		le.PutUint16(shared[0:], 20)
		le.PutUint16(shared[4:], 8)
		le.PutUint16(shared[6:], zipTime)
		le.PutUint16(shared[8:], zipDate)
		le.PutUint32(shared[10:], crc32.ChecksumIEEE(e.data))
		le.PutUint32(shared[14:], uint32(len(packed)))
		le.PutUint32(shared[18:], uint32(len(e.data)))
		le.PutUint16(shared[22:], uint16(len(e.name)))

		// 中央目录条目：制作方，共有段，注释长度、起始盘号、内部属性（都为 0），外部属性，本地文件头的偏移
		central := make([]byte, 46)
		copy(central, "PK\x01\x02")
		le.PutUint16(central[4:], 3<<8|20)
		copy(central[6:], shared)
		le.PutUint32(central[38:], e.perm<<16|0x8000)
		le.PutUint32(central[42:], uint32(out.Len()))
		directory.Write(central)
		directory.WriteString(e.name)

		out.WriteString("PK\x03\x04")
		out.Write(shared)
		out.WriteString(e.name)
		out.Write(packed)
	}
	// 结尾记录：盘号、中央目录所在盘号（都为 0），本盘与总条目数，中央目录的大小与偏移，注释长度 0
	end := make([]byte, 22)
	copy(end, "PK\x05\x06")
	le.PutUint16(end[8:], uint16(len(entries)))
	le.PutUint16(end[10:], uint16(len(entries)))
	le.PutUint32(end[12:], uint32(directory.Len()))
	le.PutUint32(end[16:], uint32(out.Len()))
	out.Write(directory.Bytes())
	out.Write(end)
	return out.Bytes(), nil
}

// deflater 用同一个压缩器逐条压缩（最高压缩级别）。
type deflater struct {
	packed bytes.Buffer
	writer *flate.Writer
}

func (d *deflater) deflate(data []byte) ([]byte, error) {
	d.packed.Reset()
	if d.writer == nil {
		writer, err := flate.NewWriter(&d.packed, flate.BestCompression)
		if err != nil {
			return nil, err
		}
		d.writer = writer
	}
	d.writer.Reset(&d.packed)
	if _, err := d.writer.Write(data); err != nil {
		return nil, err
	}
	if err := d.writer.Close(); err != nil {
		return nil, err
	}
	return d.packed.Bytes(), nil
}
