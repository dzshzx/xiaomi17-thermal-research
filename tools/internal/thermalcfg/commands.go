package thermalcfg

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// newOutput resolves src and dst and refuses a dst that exists or lies in src.
func newOutput(src, dst string, mk func(string, ...any) error, msg string) (string, string, error) {
	s, err := cli.Resolve(src)
	if err != nil {
		return "", "", err
	}
	d, err := cli.Resolve(dst)
	if err != nil {
		return "", "", err
	}
	if cli.Exists(d) || cli.Within(d, s) {
		return "", "", mk("%s", msg)
	}
	return s, d, nil
}

func refuseSymlink(path string, mk func(string, ...any) error) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return mk("symlink source refused")
	}
	return nil
}

func writeJSON(path string, v any, indent int) error {
	return os.WriteFile(path, []byte(pycompat.Dumps(v, indent, false)+"\n"), 0o644)
}

// RunCodec decodes every thermal*.conf of a source directory into a new
// directory with codec-manifest.json.
// Usage: codec ELF SOURCE_DIR NEW_OUTPUT_DIR
func RunCodec(args []string, stdout io.Writer) error {
	a, err := cli.Parse(args, 3, nil, nil)
	if err != nil {
		return err
	}
	codec, err := NewCodec(a.Pos[0])
	if err != nil {
		return err
	}
	src, dst, err := newOutput(a.Pos[1], a.Pos[2], codecErr, "new output must be separate from source")
	if err != nil {
		return err
	}
	names, err := cli.Glob(src, "thermal*.conf")
	if err != nil {
		return err
	}
	files := map[string][]byte{}
	recs := []any{}
	for _, name := range names {
		path := filepath.Join(src, name)
		if err := refuseSymlink(path, codecErr); err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		plain, kind := b, "control-passthrough"
		if !IsControlFile(name) {
			if plain, kind, err = codec.Decode(b); err != nil {
				return err
			}
		}
		files[name] = plain
		recs = append(recs, pycompat.NewObj("name", name, "source_sha256", sha(b), "plain_sha256", sha(plain), "codec", kind, "original_roundtrip", true))
	}
	if len(names) == 0 {
		return codecErr("no source config files")
	}
	if err := cli.WriteNew(dst, files, names); err != nil {
		return err
	}
	report := pycompat.NewObj(
		"scope", "Offline pinned-ELF table reconstruction and full-byte source roundtrip; no vendor binary execution or active configuration change",
		"elf_sha256", CodecPin, "file_count", len(names), "files", recs)
	if err := writeJSON(filepath.Join(dst, "codec-manifest.json"), report, 2); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "THERMAL_CODEC_PASS:", len(names), "files, exact original round-trip for encrypted sources")
	return nil
}

type gpuInput struct {
	codec   *Codec
	encoded string
}

func (in gpuInput) encodeCandidate(original, b, out []byte, control bool) ([]byte, string, error) {
	if control {
		if !bytes.Equal(original, b) {
			return nil, "", profileErr("control source mismatch")
		}
		return original, "control-passthrough", nil
	}
	checked, kind, err := in.codec.Decode(original)
	if err != nil {
		return nil, "", err
	}
	if !bytes.Equal(checked, b) {
		return nil, "", profileErr("decoded source differs from captured encoded input")
	}
	publish := original
	if !bytes.Equal(out, b) {
		if publish, err = in.codec.Encrypt(out, kind); err != nil {
			return nil, "", err
		}
	}
	verified, vkind, err := in.codec.Decode(publish)
	if err != nil {
		return nil, "", err
	}
	if !bytes.Equal(verified, out) || vkind != kind {
		return nil, "", profileErr("candidate encode/decode mismatch")
	}
	return publish, kind, nil
}

type gpuFile struct {
	out     []byte
	rec     *pycompat.Obj
	removed int
	mixed   int
}

func (in gpuInput) prepare(dir, name string) (gpuFile, error) {
	path := filepath.Join(dir, name)
	if err := refuseSymlink(path, profileErr); err != nil {
		return gpuFile{}, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return gpuFile{}, err
	}
	control := IsControlFile(name)
	out, f := b, gpuFile{}
	var rec *pycompat.Obj
	if control {
		rec = pycompat.NewObj("removed", []any{}, "retained_mixed_gpu_sections", []any{},
			"non_gpu_sections_byte_identical", true, "control_file_byte_identical", true)
	} else {
		var rep GPUReport
		if out, rep, err = PatchGPU(b); err != nil {
			return gpuFile{}, err
		}
		rec, f.removed, f.mixed = rep.Obj(), len(rep.Removed), len(rep.RetainedMixed)
	}
	rec.Set("file", name)
	rec.Set("plaintext_source_sha256", sha(b))
	rec.Set("plaintext_candidate_sha256", sha(out))
	f.out, f.rec = out, rec
	if in.codec == nil {
		return f, nil
	}
	original, err := os.ReadFile(filepath.Join(in.encoded, name))
	if err != nil {
		return gpuFile{}, err
	}
	publish, kind, err := in.encodeCandidate(original, b, out, control)
	if err != nil {
		return gpuFile{}, err
	}
	rec.Set("codec", kind)
	rec.Set("source_sha256", sha(original))
	rec.Set("candidate_sha256", sha(publish))
	rec.Set("candidate_roundtrip_verified", true)
	f.out = publish
	return f, nil
}

func gpuInputs(a cli.Args, dst string) (gpuInput, error) {
	enc, elf := a.Values["encoded-sources"], a.Values["codec-elf"]
	if (enc != "") != (elf != "") {
		return gpuInput{}, profileErr("encoded source and codec must be provided together")
	}
	if elf == "" {
		return gpuInput{}, nil
	}
	codec, err := NewCodec(elf)
	if err != nil {
		return gpuInput{}, err
	}
	encoded, err := cli.Resolve(enc)
	if err != nil {
		return gpuInput{}, err
	}
	if cli.Within(dst, encoded) {
		return gpuInput{}, profileErr("encoded output must be separate from source")
	}
	return gpuInput{codec, encoded}, nil
}

// RunGPUProfile writes a candidate without the dedicated GPU monitors; with
// --encoded-sources and --codec-elf each file is re-encoded the way its
// original was. Usage: gpu-profile INPUT_DIR NEW_OUTPUT_DIR [--encoded-sources DIR --codec-elf ELF]
func RunGPUProfile(args []string, stdout io.Writer) error {
	a, err := cli.Parse(args, 2, []string{"encoded-sources", "codec-elf"}, nil)
	if err != nil {
		return err
	}
	src, err := cli.Resolve(a.Pos[0])
	if err != nil {
		return err
	}
	dst, err := cli.Resolve(a.Pos[1])
	if err != nil {
		return err
	}
	if cli.Within(dst, src) {
		return profileErr("output must be separate from source tree")
	}
	if cli.Exists(dst) {
		return profileErr("output must not exist")
	}
	in, err := gpuInputs(a, dst)
	if err != nil {
		return err
	}
	// Prepare every result before publication, so a schema failure creates no candidate.
	names, err := cli.Glob(src, "*.conf")
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return profileErr("no input profiles")
	}
	files, profiles := map[string][]byte{}, []any{}
	removed, mixed := 0, 0
	for _, name := range names {
		f, err := in.prepare(src, name)
		if err != nil {
			return err
		}
		files[name] = f.out
		profiles = append(profiles, f.rec)
		removed += f.removed
		mixed += f.mixed
	}
	if err := cli.WriteNew(dst, files, names); err != nil {
		return err
	}
	report := pycompat.NewObj(
		"scope", "OFFLINE configuration candidate only; no installer, runtime ownership switching or reload/rollback integration. Dedicated composite GPU monitor removed; mixed safety GPU writers retained.",
		"encoded", in.codec != nil, "input_profiles", len(names), "removed_dedicated_sections", removed,
		"retained_mixed_gpu_sections", mixed, "profiles", profiles)
	if err := writeJSON(filepath.Join(dst, "manifest.json"), report, 2); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "GPU_OFFLINE_CANDIDATE_PASS:", len(names), "profiles;", removed, "dedicated sections;", mixed, "mixed safety sections retained")
	return nil
}

// RunDynTJ writes the module's thermal payload: the stock profiles without
// the dynamic_ttj monitors, re-encoded with each source's own codec kind and
// checked by decode(encode(x)) == x; --strip-gpu and --strip-charge also
// remove the dedicated GPU monitors and the wired-charge throttles. Files
// without such sections and the map files are copied byte for byte.
// Usage: dyntj-strip ELF ODM_ETC_DIR NEW_OUTPUT_DIR [--strip-gpu] [--strip-charge]
func RunDynTJ(args []string, stdout io.Writer) error {
	a, err := cli.Parse(args, 3, nil, []string{"strip-gpu", "strip-charge"})
	if err != nil {
		return err
	}
	o := StripOptions{GPU: a.Flags["strip-gpu"], Charge: a.Flags["strip-charge"]}
	codec, err := NewCodec(a.Pos[0])
	if err != nil {
		return err
	}
	src, dst, err := newOutput(a.Pos[1], a.Pos[2], codecErr, "new output must be a separate, non-existing directory")
	if err != nil {
		return err
	}
	names, err := cli.Glob(src, "thermal*.conf")
	if err != nil {
		return err
	}
	files, recs := map[string][]byte{}, []*pycompat.Obj{}
	for _, name := range names {
		f, err := codec.dyntjFile(src, name, o)
		if err != nil {
			return err
		}
		files[name] = f.out
		recs = append(recs, f.rec)
	}
	if len(names) == 0 {
		return codecErr("no source config files")
	}
	if err := cli.WriteNew(dst, files, names); err != nil {
		return err
	}
	m := dyntjManifest(codec, o, recs)
	if err := writeJSON(filepath.Join(dst, "manifest.json"), m, 1); err != nil {
		return err
	}
	get := func(k string) any { v, _ := m.Get(k); return v }
	fmt.Fprintln(stdout, "DYNTJ_STRIP_PASS:", get("file_count"), "files,", get("changed_count"), "changed, targets", reprStrings(get("removed_targets").([]string)),
		"| gpu removed", get("removed_gpu_sections"), "mixed kept", get("retained_mixed_gpu_sections"),
		"| charge removed", get("removed_charge_sections"), "other charge kept", get("retained_other_charge_sections"))
	return nil
}
