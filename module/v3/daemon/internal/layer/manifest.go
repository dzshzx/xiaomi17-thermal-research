package layer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// fsOps 是配置层改动目标目录与数据目录时用的三个文件操作。真机用 os 实现；
// 离线测试替换它们来模拟 shell 测试里对 rm / mv / cp 的打桩（删不掉、改不了名、复制中途失败）。
type fsOps struct {
	remove func(path string) error             // rm -f（不删目录）
	rename func(oldPath, newPath string) error // mv -f
	copy   func(src, dst string) error         // cp -f
}

// batchFail 只供离线测试：模拟 shell 快路径里批量校验工具失败，强制走逐文件路径。
var batchFail bool

var realFS = fsOps{remove: removeFile, rename: os.Rename, copy: copyFile}

func (l *Layer) ops() *fsOps {
	if l.fs != nil {
		return l.fs
	}
	return &realFS
}

// removeFile 等价于 rm -f：不存在算成功；目录不删（rm 不带 -r 对目录报错）。
func removeFile(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if st.IsDir() {
		return errors.New("is a directory")
	}
	return os.Remove(path)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, cerr := io.Copy(out, in)
	if err := out.Close(); cerr == nil {
		cerr = err
	}
	return cerr
}

// shaOf 等价于 sha_of：读不到（不存在、目录、无权限）为空串。
func shaOf(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// isFile 等价于 [ -f ]（跟随符号链接）；exists 等价于 [ -e ]。
func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func isSymlink(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.Mode()&os.ModeSymlink != 0
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

// fields 按 awk 默认分隔（空格与制表符）切分一行。
func fields(line string) []string {
	return strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
}

// readVars 等价于 `read -r v1 .. vn`：按 IFS 空白切出前 n-1 个字段，最后一个变量取剩余部分（去首尾空白）。
func readVars(line string, n int) []string {
	out := make([]string, n)
	s := strings.Trim(line, " \t")
	for i := 0; i < n-1; i++ {
		j := 0
		for j < len(s) && !isBlank(s[j]) {
			j++
		}
		out[i] = s[:j]
		s = strings.TrimLeft(s[j:], " \t")
	}
	out[n-1] = s
	return out
}

// readLoopLines 等价于 `while read ...; do ...; done < file` 能读到的行：
// 只有以换行结尾的行进入循环体，末尾不完整的一行被丢弃。
func readLoopLines(content string) []string {
	parts := strings.Split(content, "\n")
	return parts[:len(parts)-1]
}

// records 是 awk / sed / sort 看到的记录：末尾不完整的一行也算一条，文件以换行结尾时不多出空记录。
func records(content string) []string {
	if content == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(content, "\n"), "\n")
}

func readFile(path string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// manPath 是数据目录里的所有权记录（LAYER_MAN）。
func (l *Layer) manPath() string { return l.Env.DataFile("layer.manifest") }

// pendPath 是待恢复标记（LAYER_PEND）。
func (l *Layer) pendPath() string { return l.Env.DataFile("layer.pending") }

// setDir 等价于 layer_set_dir。
func (l *Layer) setDir(set string) string {
	if set == "" || set == "base" {
		return l.Env.ModFile("thermal")
	}
	return l.Env.ModFile("thermal-" + set)
}

// modManifests 等价于 layer_mod_manifests：模块目录中现有的载荷清单（固定顺序）。
func (l *Layer) modManifests() []string {
	var out []string
	for _, d := range []string{"thermal", "thermal-nogpu", "thermal-nochg", "thermal-nogpu-nochg"} {
		m := filepath.Join(l.Env.ModFile(d), "manifest.txt")
		if isFile(m) {
			out = append(out, m)
		}
	}
	return out
}

// manifests 等价于 layer_manifests：模块清单加数据目录记录（含尚未撤下的旧载荷）。
func (l *Layer) manifests() []string {
	ms := l.modManifests()
	if isFile(l.manPath()) {
		ms = append(ms, l.manPath())
	}
	return ms
}

// dstNames 列出目标目录里 glob `*` 能看到的名字（不含点开头的隐藏名），按字节序。
func (l *Layer) dstNames() []string {
	ents, err := os.ReadDir(l.Env.LayerDst)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out
}

func (l *Layer) dst(name string) string { return filepath.Join(l.Env.LayerDst, name) }

// owned 等价于 layer_owned：目标目录中哈希与任一清单的载荷哈希一致的文件名（每个文件只列一次）。
func (l *Layer) owned() []string {
	ms := l.manifests()
	if len(ms) == 0 {
		return nil
	}
	var all strings.Builder
	for _, m := range ms {
		c, _ := readFile(m)
		all.WriteString(c)
	}
	own := map[string]bool{}
	for _, r := range records(all.String()) {
		f := fields(r)
		get := func(i int) string {
			if i < len(f) {
				return f[i]
			}
			return ""
		}
		own[get(0)+" "+get(2)] = true
	}
	var out []string
	for _, n := range l.dstNames() {
		p := l.dst(n)
		if !isFile(p) {
			continue
		}
		if own[n+" "+shaOf(p)] {
			out = append(out, n)
		}
	}
	return out
}

// isOurs 等价于 layer_is_ours：任一清单里有同名且载荷哈希相同的行。
func (l *Layer) isOurs(name, hash string) bool {
	for _, m := range l.manifests() {
		c, ok := readFile(m)
		if !ok {
			continue
		}
		for _, r := range records(c) {
			f := fields(r)
			var n, h string
			if len(f) > 0 {
				n = f[0]
			}
			if len(f) > 2 {
				h = f[2]
			}
			if n == name && h == hash {
				return true
			}
		}
	}
	return false
}

// match 等价于 layer_match：目标目录中哈希与该清单一致的文件数。
func (l *Layer) match(manifest string) int {
	c, ok := readFile(manifest)
	if !ok || !isFile(manifest) {
		return 0
	}
	n := 0
	for _, line := range readLoopLines(c) {
		v := readVars(line, 3)
		if v[0] == "" {
			continue
		}
		p := l.dst(v[0])
		if isFile(p) && shaOf(p) == v[2] {
			n++
		}
	}
	return n
}

// record 等价于 layer_record：写数据目录清单，内容为当前模块清单加目标目录中仍存在的旧条目，sort -u 后落盘。
// 模块清单中的行无条件进入新记录；只对模块清单不含的历史行核对现有目标，每次调用重新读取，不跨轮缓存。
func (l *Layer) record() bool {
	man := l.manPath()
	tmp := man + ".tmp"
	ms := l.modManifests()
	var modContent strings.Builder
	for _, m := range ms {
		c, ok := readFile(m)
		if !ok {
			return false // awk 读不了模块清单时整条命令失败
		}
		modContent.WriteString(c)
	}
	old, ok := staleRecords(man, ms)
	if !ok {
		return false
	}
	all := modContent.String()
	for _, r := range old {
		v := readVars(r, 3)
		if v[0] == "" {
			continue
		}
		p := l.dst(v[0])
		if isFile(p) && shaOf(p) == v[2] {
			all += v[0] + " " + v[1] + " " + v[2] + "\n"
		}
	}
	lines := records(all)
	sort.Strings(lines)
	var out strings.Builder
	for i, s := range lines {
		if i > 0 && s == lines[i-1] {
			continue
		}
		out.WriteString(s + "\n")
	}
	ops := l.ops()
	if err := os.WriteFile(tmp, []byte(out.String()), 0o644); err != nil {
		_ = ops.remove(tmp)
		return false
	}
	// 目标被目录或其他非普通文件占住时 mv 会把临时文件移进去而"成功"：先拒绝，再核对落盘内容
	if exists(man) && (!isFile(man) || isSymlink(man)) {
		_ = ops.remove(tmp)
		return false
	}
	if out.Len() == 0 {
		_ = ops.remove(tmp)
		return false
	}
	rh := shaOf(tmp)
	if err := ops.rename(tmp, man); err != nil {
		_ = ops.remove(tmp)
		return false
	}
	st, err := os.Lstat(man)
	return err == nil && st.Mode().IsRegular() && shaOf(man) == rh
}

// staleRecords 是数据目录记录里模块清单不含的行（旧载荷的条目）；记录存在却读不了时 ok 为 false。
func staleRecords(man string, ms []string) ([]string, bool) {
	var old []string
	if isFile(man) {
		c, ok := readFile(man)
		if !ok {
			return nil, false
		}
		known := map[string]bool{}
		for _, m := range ms {
			mc, _ := readFile(m)
			for _, r := range records(mc) {
				known[r] = true
			}
		}
		for _, r := range records(c) {
			if !known[r] {
				old = append(old, r)
			}
		}
	}
	return old, true
}

// tmpClean 等价于 layer_tmp_clean：删除复制中断留下的本模块临时文件 .xtc.*.tmp。
func (l *Layer) tmpClean() {
	m, _ := filepath.Glob(filepath.Join(l.Env.LayerDst, ".xtc.*.tmp"))
	for _, p := range m {
		_ = l.ops().remove(p)
	}
}

// batchCurrent 等价于 layer_batch_current：已经接管且无需换载荷时，一次核对全部原厂、载荷和目标文件。
// 只接受简单唯一文件名和完整 SHA256；目标目录必须恰好是清单里的文件。不改任何文件或状态，
// 失败只回到逐文件诊断/恢复路径。保留它是为了让「已接管」轮次的日志顺序与 shell 相同。
func (l *Layer) batchCurrent(src string) bool {
	if batchFail {
		return false
	}
	c, ok := readFile(filepath.Join(src, "manifest.txt"))
	if !ok {
		return false
	}
	type ent struct{ name, s, o string }
	var ents []ent
	names := map[string]bool{}
	lines := strings.Split(c, "\n")
	// 非完整末行不走快路径
	if last := lines[len(lines)-1]; readVars(last, 1)[0] != "" {
		return false
	}
	for _, line := range lines[:len(lines)-1] {
		v := readVars(line, 4)
		if v[0] == "" {
			continue
		}
		if v[3] != "" || !simpleName(v[0]) || !hex64(v[1]) || !hex64(v[2]) || names[v[0]] {
			return false
		}
		names[v[0]] = true
		ents = append(ents, ent{v[0], v[1], v[2]})
	}
	if len(ents) == 0 {
		return false
	}
	count := 0
	for _, n := range l.dstNames() {
		p := l.dst(n)
		if !exists(p) {
			continue
		}
		if !isFile(p) || !names[n] {
			return false
		}
		count++
	}
	if count != len(ents) {
		return false
	}
	for _, e := range ents {
		if shaOf(filepath.Join(l.Env.LayerOdm, e.name)) != e.s || shaOf(filepath.Join(src, e.name)) != e.o ||
			shaOf(l.dst(e.name)) != e.o {
			return false
		}
	}
	return true
}

func simpleName(n string) bool {
	if n == "." || n == ".." || strings.HasPrefix(n, "-") {
		return false
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func hex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
