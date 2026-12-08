package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tree 是一棵临时的假仓库：module/v3 下有全部运行文件、module.prop 与只有 ELF 头的模拟 xtcd。
type tree struct {
	t    *testing.T
	root string
}

func newTree(t *testing.T) tree {
	t.Helper()
	tr := tree{t, t.TempDir()}
	for _, name := range runFiles {
		tr.write("module/v3/"+name, "content of "+name+"\n")
	}
	tr.write("module/v3/module.prop", "id=x\nversion=v1.2.3\nversionCode=1203\n")
	tr.write("module/v3/"+daemonBinary, string(stubDaemon(2, 2, 183)))
	return tr
}

// stubDaemon 是 64 字节的 ELF 头：class 2 是 64 位，kind 2 是 EXEC，machine 183 是 AArch64。
func stubDaemon(class byte, kind, machine uint16) []byte {
	head := make([]byte, 64)
	copy(head, "\x7fELF")
	head[4], head[5], head[6] = class, 1, 1
	head[16], head[17] = byte(kind), byte(kind>>8)
	head[18], head[19] = byte(machine), byte(machine>>8)
	return head
}

func (tr tree) path(rel string) string { return filepath.Join(tr.root, filepath.FromSlash(rel)) }

func (tr tree) write(rel, content string) {
	tr.t.Helper()
	if err := os.MkdirAll(filepath.Dir(tr.path(rel)), 0o755); err != nil {
		tr.t.Fatal(err)
	}
	if err := os.WriteFile(tr.path(rel), []byte(content), 0o644); err != nil {
		tr.t.Fatal(err)
	}
}

func (tr tree) remove(rel string) {
	tr.t.Helper()
	if err := os.RemoveAll(tr.path(rel)); err != nil {
		tr.t.Fatal(err)
	}
}

// payload 在 rel 目录下写一份载荷：各文件与哈希相符的 manifest.json。
func (tr tree) payload(rel string, names ...string) {
	tr.t.Helper()
	type file struct {
		Name   string `json:"name"`
		Source string `json:"source_sha256"`
		Output string `json:"output_sha256"`
	}
	var files []file
	for _, name := range names {
		content := "payload " + rel + "/" + name + "\n"
		tr.write(rel+"/"+name, content)
		digest := sha256.Sum256([]byte(content))
		files = append(files, file{name, "source-of-" + name, hex.EncodeToString(digest[:])})
	}
	raw, err := json.Marshal(map[string]any{"files": files, "generator": "test"})
	if err != nil {
		tr.t.Fatal(err)
	}
	tr.write(rel+"/manifest.json", string(raw))
}

// run 在仓根运行工具，返回退出码、标准输出与标准错误。
func (tr tree) run(args ...string) (int, string, string) {
	tr.t.Helper()
	return tr.runIn("", args...)
}

func (tr tree) runIn(rel string, args ...string) (int, string, string) {
	tr.t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(tr.path(rel), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// ok 运行工具并要求成功，返回标准输出。
func (tr tree) ok(args ...string) string {
	tr.t.Helper()
	code, stdout, stderr := tr.run(args...)
	if code != 0 {
		tr.t.Fatalf("release %s 退出 %d：%s", strings.Join(args, " "), code, stderr)
	}
	return stdout
}

// zips 列出 module/release/ 下的产物文件名。
func (tr tree) zips() []string {
	tr.t.Helper()
	found, err := filepath.Glob(tr.path("module/release/*"))
	if err != nil {
		tr.t.Fatal(err)
	}
	for i := range found {
		found[i] = filepath.Base(found[i])
	}
	return found
}

// entries 读出产物里的条目。
func (tr tree) entries(name string) []*zip.File {
	tr.t.Helper()
	raw, err := os.ReadFile(tr.path("module/release/" + name))
	if err != nil {
		tr.t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		tr.t.Fatal(err)
	}
	if archive.Comment != "" {
		tr.t.Errorf("包注释应为空：%q", archive.Comment)
	}
	return archive.File
}

func content(t *testing.T, file *zip.File) string {
	t.Helper()
	reader, err := file.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var out bytes.Buffer
	if _, err := out.ReadFrom(reader); err != nil {
		t.Fatalf("%s: %v", file.Name, err)
	}
	return out.String()
}

func names(files []*zip.File) []string {
	out := make([]string, len(files))
	for i, file := range files {
		out[i] = file.Name
	}
	return out
}

func sha(text string) string {
	digest := sha256.Sum256([]byte(text))
	return hex.EncodeToString(digest[:])
}
