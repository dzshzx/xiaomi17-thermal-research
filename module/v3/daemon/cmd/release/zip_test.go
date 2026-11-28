package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// tracked 是 git 里 module/v3 的运行文件：去掉 Go 源码 daemon/ 与 AGENTS.md。module/v3 里以后若放别的
// 非运行文件，要同步加进这里的排除规则。
func tracked(t *testing.T) (string, []string) {
	t.Helper()
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse 失败：%v", err)
	}
	root := strings.TrimSpace(string(top))
	listed, err := exec.Command("git", "-C", root, "ls-files", "-z", "module/v3").Output()
	if err != nil {
		t.Fatalf("git ls-files 失败：%v", err)
	}
	var rels []string
	for _, path := range strings.Split(string(listed), "\x00") {
		rel := strings.TrimPrefix(path, "module/v3/")
		if path != "" && !strings.HasPrefix(rel, "daemon/") && rel != "AGENTS.md" {
			rels = append(rels, rel)
		}
	}
	return root, rels
}

// 包里必须正好是 module/v3 的全部运行文件。期望清单不读打包器自己的 runFiles，而是从 git ls-files 独立
// 推出：载荷目录的 manifest.json 换成 manifest.txt，另加 xtcd。新增运行文件忘了加进 runFiles，或从清单里
// 删掉了还在用的文件（gpu_freq_table.conf 曾因漏打包出过缺陷），这里都会失败。
func TestThePackageHoldsExactlyTheTrackedRunFiles(t *testing.T) {
	root, rels := tracked(t)
	tr := tree{t, t.TempDir()}
	want := []string{daemonBinary}
	for _, rel := range rels {
		raw, err := os.ReadFile(filepath.Join(root, "module", "v3", rel))
		if err != nil {
			t.Fatal(err)
		}
		tr.write("module/v3/"+rel, string(raw))
		if strings.HasPrefix(rel, "thermal") && strings.HasSuffix(rel, "/manifest.json") {
			rel = strings.TrimSuffix(rel, "manifest.json") + "manifest.txt"
		}
		want = append(want, rel)
	}
	tr.write("module/v3/"+daemonBinary, string(stubDaemon(2, 2, 183)))
	tr.ok("zip", "--no-build", "--suffix", "test")

	if got := tr.zips(); len(got) != 1 {
		t.Fatalf("应产出一个 ZIP：%v", got)
	}
	files := tr.entries(tr.zips()[0])
	got := names(files)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("ZIP 条目不是 module/v3 的运行文件\n得到 %d 个：%v\n期望 %d 个：%v", len(got), got, len(want), want)
	}
	for _, file := range files {
		perm := uint32(0o644)
		if strings.HasSuffix(file.Name, ".sh") || file.Name == daemonBinary {
			perm = 0o755
		}
		if file.ExternalAttrs>>16&0o777 != perm {
			t.Errorf("%s 的权限是 %o，应为 %o", file.Name, file.ExternalAttrs>>16&0o777, perm)
		}
		if file.Name == "gpu_freq_table.conf" {
			source, _ := os.ReadFile(filepath.Join(root, "module", "v3", "gpu_freq_table.conf"))
			if content(t, file) != string(source) {
				t.Error("gpu_freq_table.conf 内容与源不同")
			}
		}
	}

	// 源目录缺运行文件时必须拒绝打包，而不是静默少打
	tr.remove("module/v3/gpu_freq_table.conf")
	code, _, stderr := tr.run("zip", "--no-build", "--suffix", "missing")
	if code != 1 || !strings.Contains(stderr, "gpu_freq_table.conf") || len(tr.zips()) != 1 {
		t.Errorf("缺文件时应拒绝打包：退出 %d，%q，产物 %v", code, stderr, tr.zips())
	}
}

// 条目顺序、条目头与内容：运行文件、xtcd、各载荷的文件、各载荷的 manifest.txt。条目头与历次发布的包相同：
// deflate、制作方 Unix 2.0、无标志位、无扩展字段、固定时间，外部属性高 16 位是权限、低 16 位是 0x8000。
func TestEntriesComeInOrderWithTheReleasedHeaders(t *testing.T) {
	tr := newTree(t)
	tr.payload("module/v3/thermal", "a.conf", "b.conf")
	tr.payload("module/v3/thermal-nogpu", "a.conf")
	tr.payload("module/v3/thermal-nochg", "c.conf")
	tr.payload("module/v3/thermal-nogpu-nochg", "a.conf", "d.conf")
	tr.ok("zip", "--no-build")

	want := slices.Concat(runFiles, []string{
		"xtcd",
		"thermal/a.conf", "thermal/b.conf", "thermal-nogpu/a.conf", "thermal-nochg/c.conf",
		"thermal-nogpu-nochg/a.conf", "thermal-nogpu-nochg/d.conf",
		"thermal/manifest.txt", "thermal-nogpu/manifest.txt", "thermal-nochg/manifest.txt", "thermal-nogpu-nochg/manifest.txt",
	})
	files := tr.entries("xiaomi17_charge_thermal_v1.2.3.zip")
	if got := names(files); !slices.Equal(got, want) {
		t.Fatalf("条目顺序不符\n得到：%v\n期望：%v", got, want)
	}
	for _, file := range files {
		perm := uint32(0o644)
		if strings.HasSuffix(file.Name, ".sh") || file.Name == "xtcd" {
			perm = 0o755
		}
		header := file.FileHeader
		got := fmt.Sprint(header.Method, header.CreatorVersion, header.ReaderVersion, header.Flags, header.Modified.UTC().Format(time.DateTime),
			header.ExternalAttrs, len(header.Extra), header.Comment)
		if want := fmt.Sprint(zip.Deflate, 3<<8|20, 20, 0, "2026-10-05 12:00:00", perm<<16|0x8000, 0, ""); got != want {
			t.Errorf("%s 的条目头是 %s，应为 %s", file.Name, got, want)
		}
		if offset, err := file.DataOffset(); err != nil || offset <= 0 {
			t.Errorf("%s 的本地文件头读不出：%v", file.Name, err)
		}
	}
	byName := map[string]string{}
	for _, file := range files {
		byName[file.Name] = content(t, file)
	}
	for name, want := range map[string]string{
		"service.sh":                       "content of service.sh\n",
		"webroot/main.js":                  "content of webroot/main.js\n",
		"module.prop":                      "id=x\nversion=v1.2.3\nversionCode=1203\n",
		"xtcd":                             string(stubDaemon(2, 2, 183)),
		"thermal-nogpu/a.conf":             "payload module/v3/thermal-nogpu/a.conf\n",
		"thermal/manifest.txt":             "a.conf source-of-a.conf " + sha("payload module/v3/thermal/a.conf\n") + "\nb.conf source-of-b.conf " + sha("payload module/v3/thermal/b.conf\n") + "\n",
		"thermal-nochg/manifest.txt":       "c.conf source-of-c.conf " + sha("payload module/v3/thermal-nochg/c.conf\n") + "\n",
		"thermal-nogpu-nochg/manifest.txt": "a.conf source-of-a.conf " + sha("payload module/v3/thermal-nogpu-nochg/a.conf\n") + "\nd.conf source-of-d.conf " + sha("payload module/v3/thermal-nogpu-nochg/d.conf\n") + "\n",
	} {
		if byName[name] != want {
			t.Errorf("%s 的内容是 %q，应为 %q", name, byName[name], want)
		}
	}
}

// 同一棵树打两次，包逐字节相同；本地文件头不带数据描述符，条目数据紧跟文件名。
func TestTheSameSourcePacksToTheSameBytes(t *testing.T) {
	tr := newTree(t)
	tr.payload("module/v3/thermal", "a.conf")
	tr.ok("zip", "--no-build")
	first, err := os.ReadFile(tr.path("module/release/xiaomi17_charge_thermal_v1.2.3.zip"))
	if err != nil {
		t.Fatal(err)
	}
	tr.ok("zip", "--no-build")
	second, _ := os.ReadFile(tr.path("module/release/xiaomi17_charge_thermal_v1.2.3.zip"))
	if !bytes.Equal(first, second) {
		t.Error("两次打包的字节不同")
	}
	// 发布流程靠「同一提交在本机、手机与托管机上打出的包逐字节相同」来比对资产。这个哈希在每台机器的门禁里
	// 都算一遍；换 Go 版本后这里变红，说明压缩结果随工具链变了，核对后更新哈希。
	if got, want := sha(string(first)), "a3644d63802031c550712fd9f5327c07eb86f31c393d19e553a7af32ecab18ba"; got != want {
		t.Errorf("包的 SHA-256 是 %s，应为 %s", got, want)
	}
	// 第一个条目的本地文件头：签名、解压所需版本 2.0、标志位 0、deflate、时间、日期
	if want := []byte{'P', 'K', 3, 4, 20, 0, 0, 0, 8, 0, 0x00, 0x60, 0x45, 0x5d}; !bytes.HasPrefix(first, want) {
		t.Errorf("本地文件头是 % x，应以 % x 开头", first[:14], want)
	}
	if nameLen, extraLen := first[26], first[28]; int(nameLen) != len(runFiles[0]) || extraLen != 0 {
		t.Errorf("本地文件头的文件名长 %d、扩展字段长 %d", nameLen, extraLen)
	}
	// 条目一个紧接一个：每条的压缩数据之后就是下一条的本地文件头，最后一条之后是中央目录
	files := tr.entries("xiaomi17_charge_thermal_v1.2.3.zip")
	next := int64(0)
	for _, file := range files {
		offset, err := file.DataOffset()
		if err != nil || offset != next+30+int64(len(file.Name)) {
			t.Fatalf("%s 的数据从 %d 开始，上一条结束于 %d：%v", file.Name, offset, next, err)
		}
		next = offset + int64(file.CompressedSize64)
	}
	if !bytes.HasPrefix(first[next:], []byte{'P', 'K', 1, 2}) {
		t.Errorf("最后一条之后不是中央目录：% x", first[next:next+4])
	}
}

func TestPackPrintsTheDaemonDigestThenTheListing(t *testing.T) {
	tr := newTree(t)
	tr.payload("module/v3/thermal", "a-rather-long-payload-file-name.conf")
	stdout := tr.ok("zip", "--no-build", "--suffix", "v3-abc.1")
	out := tr.path("module/release/xiaomi17_charge_thermal_v1.2.3_v3-abc.1.zip")
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "xtcd sha256: " + sha(string(stubDaemon(2, 2, 183))) + "\n" +
		fmt.Sprintf("built: %s (%d bytes, %d files)\n", out, info.Size(), len(runFiles)+3) +
		"  module.prop                  37\n" +
		"  service.sh                   22\n"
	if !strings.HasPrefix(stdout, want) {
		t.Errorf("输出开头不符\n得到：%q\n期望：%q", stdout[:min(len(stdout), len(want))], want)
	}
	if want := "  xtcd                         64\n" +
		"  thermal/a-rather-long-payload-file-name.conf     63\n" +
		"  thermal/manifest.txt        149\n"; !strings.HasSuffix(stdout, want) {
		t.Errorf("输出结尾不符：%q", stdout[len(stdout)-min(len(stdout), 200):])
	}
}

func TestTheVersionComesFromModuleProp(t *testing.T) {
	cases := []struct{ name, prop, want string }{
		{"去掉开头的 v", "version=v2.0.1\n", "v2.0.1"},
		{"开头几个 v 都去掉", "version=vv2.0\n", "v2.0"},
		{"没有 v", "version=2.0\n", "v2.0"},
		{"前后空白与 CRLF", "id=x \r\n  version=v2.1 \r\n", "v2.1"},
		{"versionCode 不算 version", "versionCode=9\nversion=v2.2\n", "v2.2"},
		{"取第一条", "version=v1\nversion=v2\n", "v1"},
		{"没有这一行", "id=x\n", "v0.0.0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			tr.write("module/v3/module.prop", c.prop)
			tr.ok("zip", "--no-build")
			if got, want := tr.zips(), []string{"xiaomi17_charge_thermal_" + c.want + ".zip"}; !slices.Equal(got, want) {
				t.Errorf("产物是 %v，应为 %v", got, want)
			}
		})
	}
}

// 载荷默认取 module/v3 下的同名目录；命令行给的目录优先，相对路径按仓根解析，与在哪个目录运行无关。
func TestPayloadDirectories(t *testing.T) {
	t.Run("没有载荷目录时只打运行文件", func(t *testing.T) {
		tr := newTree(t)
		tr.write("module/v3/thermal", "同名的普通文件不算载荷目录")
		tr.ok("zip", "--no-build")
		if got := len(tr.entries("xiaomi17_charge_thermal_v1.2.3.zip")); got != len(runFiles)+1 {
			t.Errorf("条目数 %d", got)
		}
	})
	t.Run("命令行给的目录优先于模块目录", func(t *testing.T) {
		tr := newTree(t)
		tr.payload("module/v3/thermal", "module.conf")
		tr.payload("module/v3/thermal-nochg", "module.conf")
		tr.payload("candidate/full", "candidate.conf")
		tr.payload("candidate/nogpu", "nogpu.conf")
		code, _, stderr := tr.runIn("module/v3/daemon", "zip", "--no-build", "--thermal-payload", "candidate/full",
			"--thermal-payload-nogpu="+tr.path("candidate/nogpu"))
		if code != 0 {
			t.Fatal(stderr)
		}
		got := names(tr.entries("xiaomi17_charge_thermal_v1.2.3.zip"))[len(runFiles)+1:]
		want := []string{"thermal/candidate.conf", "thermal-nogpu/nogpu.conf", "thermal-nochg/module.conf",
			"thermal/manifest.txt", "thermal-nogpu/manifest.txt", "thermal-nochg/manifest.txt"}
		if !slices.Equal(got, want) {
			t.Errorf("载荷条目是 %v，应为 %v", got, want)
		}
	})
	t.Run("空的完整载荷也算提供了", func(t *testing.T) {
		tr := newTree(t)
		tr.payload("module/v3/thermal")
		tr.payload("module/v3/thermal-nogpu", "a.conf")
		tr.ok("zip", "--no-build")
	})
}

// 重新构建 xtcd：默认在读 xtcd 之前调用一次构建脚本，--no-build 不调用；构建脚本的标准输出不显示。
func TestPackRebuildsTheDaemonFirst(t *testing.T) {
	script := "echo building; echo rebuilt >> \"$(dirname \"$0\")/../built.log\"\nprintf 'not elf' > \"$(dirname \"$0\")/../module/v3/xtcd\"\n"
	t.Run("默认先构建", func(t *testing.T) {
		tr := newTree(t)
		tr.write("scripts/build_daemon.sh", script)
		code, stdout, stderr := tr.run("zip")
		log, _ := os.ReadFile(tr.path("built.log"))
		if code != 1 || !strings.HasPrefix(stderr, "xtcd 不是 64 位 ELF") || string(log) != "rebuilt\n" || stdout != "" {
			t.Errorf("退出 %d，标准输出 %q，标准错误 %q，构建记录 %q", code, stdout, stderr, log)
		}
	})
	t.Run("--no-build 不构建", func(t *testing.T) {
		tr := newTree(t)
		tr.write("scripts/build_daemon.sh", script)
		tr.ok("zip", "--no-build")
		if _, err := os.Stat(tr.path("built.log")); err == nil {
			t.Error("--no-build 时仍然构建了")
		}
	})
	t.Run("构建失败即中止", func(t *testing.T) {
		tr := newTree(t)
		tr.write("scripts/build_daemon.sh", "echo 工具链不对 >&2; exit 3\n")
		code, stdout, stderr := tr.run("zip")
		if code != 1 || stdout != "" || !strings.Contains(stderr, "工具链不对\nscripts/build_daemon.sh 失败") || len(tr.zips()) != 0 {
			t.Errorf("退出 %d，标准输出 %q，标准错误 %q，产物 %v", code, stdout, stderr, tr.zips())
		}
	})
	t.Run("载荷有问题时不构建", func(t *testing.T) {
		tr := newTree(t)
		tr.payload("module/v3/thermal", "a.conf")
		tr.write("module/v3/thermal/a.conf", "改过")
		err := pack(tr.root, nil, io.Discard, func() error { return errors.New("不该构建") })
		if err == nil || !strings.Contains(err.Error(), "载荷哈希与 manifest 不符") {
			t.Errorf("得到 %v", err)
		}
	})
}

type refusal struct {
	name   string
	args   []string
	break_ func(tree)
	code   int
	stderr string
}

func daemonIs(raw []byte) func(tree) {
	return func(tr tree) { tr.write("module/v3/xtcd", string(raw)) }
}

func refusals() []refusal {
	manifest := func(body string) func(tree) {
		return func(tr tree) { tr.write("module/v3/thermal/manifest.json", body) }
	}
	entry := func(name string) func(tree) {
		return func(tr tree) {
			tr.write("module/v3/outside.conf", "x")
			manifest(`{"files":[{"name":"` + name + `","source_sha256":"s","output_sha256":"` + sha("x") + `"}]}`)(tr)
		}
	}
	return []refusal{
		{"suffix 带下划线", []string{"--suffix", "a_b"}, nil, 1, "suffix 只允许字母数字点和短横线\n"},
		{"suffix 带斜杠", []string{"--suffix", "a/b"}, nil, 1, "suffix 只允许字母数字点和短横线\n"},
		{"suffix 以换行结尾", []string{"--suffix", "ab\n"}, nil, 1, "suffix 只允许字母数字点和短横线\n"},
		{"suffix 以非法字符开头", []string{"--suffix", "_ab"}, nil, 1, "suffix 只允许字母数字点和短横线\n"},
		{"载荷文件被改过", nil, func(tr tree) { tr.write("module/v3/thermal/a.conf", "改过") }, 1, "载荷哈希与 manifest 不符: "},
		{"载荷缺文件", nil, func(tr tree) { tr.remove("module/v3/thermal/a.conf") }, 1, "载荷缺少文件: a.conf\n"},
		{"载荷文件是目录", nil, func(tr tree) { tr.remove("module/v3/thermal/a.conf"); tr.write("module/v3/thermal/a.conf/x", "") }, 1, "载荷缺少文件: a.conf\n"},
		{"载荷目录没有 manifest.json", nil, func(tr tree) { tr.remove("module/v3/thermal/manifest.json") }, 1, "manifest.json"},
		{"manifest.json 不是 JSON", nil, manifest("{"), 1, "manifest.json: "},
		{"manifest 的文件名指到上级目录", nil, entry("../outside.conf"), 1, `载荷 manifest 的文件名须是不带目录的文件名: "../outside.conf"`},
		{"manifest 的文件名带子目录", nil, entry("sub/a.conf"), 1, "须是不带目录的文件名"},
		{"manifest 的文件名是 ..", nil, entry(".."), 1, "须是不带目录的文件名"},
		{"manifest 的文件名为空", nil, entry(""), 1, "须是不带目录的文件名"},
		{"变体目录在而完整载荷不在", nil, func(tr tree) { tr.remove("module/v3/thermal"); tr.payload("module/v3/thermal-nochg", "a.conf") }, 1,
			"--thermal-payload-nochg 需要同时提供 --thermal-payload\n"},
		{"命令行给的变体没有完整载荷", []string{"--thermal-payload-nogpu", "elsewhere"}, func(tr tree) {
			tr.payload("elsewhere", "a.conf")
			tr.remove("module/v3/thermal")
		}, 1, "--thermal-payload-nogpu 需要同时提供 --thermal-payload\n"},
		{"xtcd 不是 ELF", nil, daemonIs(append([]byte("\x7fELG"), stubDaemon(2, 2, 183)[4:]...)), 1, "xtcd 不是 64 位 ELF: "},
		{"xtcd 是 32 位", nil, daemonIs(stubDaemon(1, 2, 183)), 1, "xtcd 不是 64 位 ELF: "},
		{"xtcd 不足 20 字节", nil, daemonIs(stubDaemon(2, 2, 183)[:19]), 1, "xtcd 不是 64 位 ELF: "},
		{"xtcd 是 x86-64", nil, daemonIs(stubDaemon(2, 2, 62)), 1, "xtcd 不是 arm64 静态可执行文件（e_type=2 e_machine=62）: "},
		{"xtcd 是 PIE", nil, daemonIs(stubDaemon(2, 3, 183)), 1, "xtcd 不是 arm64 静态可执行文件（e_type=3 e_machine=183）: "},
		{"xtcd 的 e_type 高字节不为零", nil, daemonIs(stubDaemon(2, 0x102, 183)), 1, "（e_type=258 e_machine=183）"},
		{"xtcd 的 e_machine 高字节不为零", nil, daemonIs(stubDaemon(2, 2, 0x1b7)), 1, "（e_type=2 e_machine=439）"},
		{"没有 xtcd", nil, func(tr tree) { tr.remove("module/v3/xtcd") }, 1, "缺少文件: xtcd（先运行 scripts/build_daemon.sh）\n"},
		{"缺运行文件", nil, func(tr tree) { tr.remove("module/v3/webroot/main.js") }, 1, "缺少文件: webroot/main.js\n"},
		{"没有 module.prop 的 version 时仍缺文件", nil, func(tr tree) { tr.remove("module/v3/service.sh") }, 1, "缺少文件: service.sh\n"},
		{"多余的参数", []string{"extra"}, nil, 2, "多余的参数: extra\n" + usage + "\n"},
		{"不认识的选项", []string{"--output", "x"}, nil, 2, usage + "\n"},
	}
}

// 每种拒绝都不留产物；其中 xtcd 与缺文件的拒绝发生在构建之后、写包之前。
func TestPackRefusals(t *testing.T) {
	for _, c := range refusals() {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			tr.payload("module/v3/thermal", "a.conf")
			if c.break_ != nil {
				c.break_(tr)
			}
			code, stdout, stderr := tr.run(append([]string{"zip", "--no-build"}, c.args...)...)
			if code != c.code || !strings.Contains(stderr, c.stderr) || len(tr.zips()) != 0 {
				t.Errorf("退出 %d，标准错误 %q，产物 %v；期望退出 %d、标准错误含 %q、没有产物", code, stderr, tr.zips(), c.code, c.stderr)
			}
			if strings.Contains(stdout, "built:") {
				t.Errorf("被拒绝时不该报告产物：%q", stdout)
			}
		})
	}
}

// 20 字节的 ELF 头已经够判断，照常打包。
func TestATwentyByteDaemonHeaderIsEnough(t *testing.T) {
	tr := newTree(t)
	daemonIs(stubDaemon(2, 2, 183)[:20])(tr)
	tr.ok("zip", "--no-build")
}

func TestTheToolFindsTheRepositoryFromAnyDirectoryInIt(t *testing.T) {
	tr := newTree(t)
	tr.write("module/v3/daemon/cmd/release/keep", "")
	for _, rel := range []string{"", "module", "module/v3/daemon", "module/v3/daemon/cmd/release"} {
		tr.remove("module/release")
		if code, _, stderr := tr.runIn(rel, "zip", "--no-build"); code != 0 || len(tr.zips()) != 1 {
			t.Errorf("在 %q 下运行：退出 %d，%s", rel, code, stderr)
		}
	}
	outside := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := run(outside, []string{"zip", "--no-build"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "不在仓库里") {
		t.Errorf("仓库之外：退出 %d，%q", code, stderr.String())
	}
	// 只有 module/v3 目录、或 module.prop 是目录时，都不算仓根
	for _, made := range []string{"module/v3", "module/v3/module.prop"} {
		if err := os.MkdirAll(filepath.Join(outside, filepath.FromSlash(made)), 0o755); err != nil {
			t.Fatal(err)
		}
		stderr.Reset()
		if code := run(outside, []string{"zip", "--no-build"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "不在仓库里") {
			t.Errorf("只有 %s 目录：退出 %d，%q", made, code, stderr.String())
		}
	}
}

func TestUsage(t *testing.T) {
	tr := newTree(t)
	for _, args := range [][]string{nil, {"pack"}, {"--no-build"}} {
		code, stdout, stderr := tr.run(args...)
		if code != 2 || stdout != "" || stderr != usage+"\n" {
			t.Errorf("release %v：退出 %d，标准输出 %q，标准错误 %q", args, code, stdout, stderr)
		}
	}
	// 写法错误先于找仓根报出
	var stdout, stderr bytes.Buffer
	if code := run(t.TempDir(), nil, &stdout, &stderr); code != 2 {
		t.Errorf("仓库之外不带子命令：退出 %d", code)
	}
}

func TestAnUnwritableOutputDirectoryIsAnError(t *testing.T) {
	tr := newTree(t)
	tr.write("module/release", "")
	if code, stdout, stderr := tr.run("zip", "--no-build"); code != 1 || strings.Contains(stdout, "built:") || !strings.Contains(stderr, "module/release") {
		t.Errorf("退出 %d，标准输出 %q，标准错误 %q", code, stdout, stderr)
	}
	tr.remove("module/release")
	if err := os.MkdirAll(tr.path("module/release/xiaomi17_charge_thermal_v1.2.3.zip"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, stdout, _ := tr.run("zip", "--no-build"); code != 1 || strings.Contains(stdout, "built:") {
		t.Errorf("产物路径是目录：退出 %d，标准输出 %q", code, stdout)
	}
}

func TestTooManyEntriesAreRefused(t *testing.T) {
	if _, err := writeZip(make([]entry, 0xffff)); err == nil || !strings.Contains(err.Error(), "条目数 65535 超出") {
		t.Errorf("65535 个条目：%v", err)
	}
	packed, err := writeZip(make([]entry, 0xfffe))
	if err != nil {
		t.Fatal(err)
	}
	if archive, err := zip.NewReader(bytes.NewReader(packed), int64(len(packed))); err != nil || len(archive.File) != 0xfffe {
		t.Errorf("65534 个条目读回：%v", err)
	}
}
