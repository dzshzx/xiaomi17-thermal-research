package thermalcfg

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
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

// codecRecord is the codec-manifest.json entry of one file.
type codecRecord struct {
	Name              string `json:"name"`
	SourceSHA256      string `json:"source_sha256"`
	PlainSHA256       string `json:"plain_sha256"`
	Codec             string `json:"codec"`
	OriginalRoundtrip bool   `json:"original_roundtrip"`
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
	recs := []codecRecord{}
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
		recs = append(recs, codecRecord{name, sha(b), sha(plain), kind, true})
	}
	if len(names) == 0 {
		return codecErr("no source config files")
	}
	if err := cli.WriteNew(dst, files, names); err != nil {
		return err
	}
	report := struct {
		Scope     string        `json:"scope"`
		ELFSHA256 string        `json:"elf_sha256"`
		FileCount int           `json:"file_count"`
		Files     []codecRecord `json:"files"`
	}{
		"Offline pinned-ELF table reconstruction and full-byte source roundtrip; no vendor binary execution or active configuration change",
		CodecPin, len(names), recs,
	}
	if err := cli.WriteJSONFile(filepath.Join(dst, "codec-manifest.json"), report, "  "); err != nil {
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

// gpuRecord is the manifest entry of one file: the removal report (a map
// file is copied and reports nothing removed), the plaintext hashes and, when
// the candidate is re-encoded, the codec and encoded hashes.
type gpuRecord struct {
	Removed                     []GPURemoved `json:"removed"`
	RetainedMixed               []GPUMixed   `json:"retained_mixed_gpu_sections"`
	NonGPUSectionsByteIdentical bool         `json:"non_gpu_sections_byte_identical"`
	ControlFileByteIdentical    bool         `json:"control_file_byte_identical,omitempty"`
	RemainingSectionCount       *int         `json:"remaining_section_count,omitempty"`
	File                        string       `json:"file"`
	PlaintextSourceSHA256       string       `json:"plaintext_source_sha256"`
	PlaintextCandidateSHA256    string       `json:"plaintext_candidate_sha256"`
	Codec                       string       `json:"codec,omitempty"`
	SourceSHA256                string       `json:"source_sha256,omitempty"`
	CandidateSHA256             string       `json:"candidate_sha256,omitempty"`
	CandidateRoundtripVerified  bool         `json:"candidate_roundtrip_verified,omitempty"`
}

type gpuFile struct {
	out     []byte
	rec     *gpuRecord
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
	rec := &gpuRecord{Removed: []GPURemoved{}, RetainedMixed: []GPUMixed{}, NonGPUSectionsByteIdentical: true}
	if control {
		rec.ControlFileByteIdentical = true
	} else {
		var rep GPUReport
		if out, rep, err = PatchGPU(b); err != nil {
			return gpuFile{}, err
		}
		rec.Removed, rec.RetainedMixed, rec.RemainingSectionCount = rep.Removed, rep.RetainedMixed, &rep.RemainingSectionCount
		f.removed, f.mixed = len(rep.Removed), len(rep.RetainedMixed)
	}
	rec.File, rec.PlaintextSourceSHA256, rec.PlaintextCandidateSHA256 = name, sha(b), sha(out)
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
	rec.Codec, rec.SourceSHA256, rec.CandidateSHA256, rec.CandidateRoundtripVerified = kind, sha(original), sha(publish), true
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
	files, profiles := map[string][]byte{}, []*gpuRecord{}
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
	report := struct {
		Scope           string       `json:"scope"`
		Encoded         bool         `json:"encoded"`
		InputProfiles   int          `json:"input_profiles"`
		RemovedSections int          `json:"removed_dedicated_sections"`
		RetainedMixed   int          `json:"retained_mixed_gpu_sections"`
		Profiles        []*gpuRecord `json:"profiles"`
	}{
		"OFFLINE configuration candidate only; no installer, runtime ownership switching or reload/rollback integration. Dedicated composite GPU monitor removed; mixed safety GPU writers retained.",
		in.codec != nil, len(names), removed, mixed, profiles,
	}
	if err := cli.WriteJSONFile(filepath.Join(dst, "manifest.json"), report, "  "); err != nil {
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
	files, recs := map[string][]byte{}, []*dyntjRecord{}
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
	if err := cli.WriteJSONFile(filepath.Join(dst, "manifest.json"), m, " "); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "DYNTJ_STRIP_PASS:", m.FileCount, "files,", m.ChangedCount, "changed, targets", m.RemovedTargets,
		"| gpu removed", m.RemovedGPUSections, "mixed kept", m.RetainedMixedGPUSections,
		"| charge removed", m.RemovedChargeSections, "other charge kept", m.RetainedOtherChargeSections)
	return nil
}
