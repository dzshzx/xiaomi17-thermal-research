package thermalcfg

// Offline regression for GPU/charge profile scoping, the module payload
// variants and the thermal codec. No device nodes, daemons, mounts,
// properties or partitions are changed. Subtest names are the case names of
// the strategy-engineering regression.

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var root = func() string { r, _ := filepath.Abs("../../.."); return r }()

func rd(t *testing.T, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func rep(s, old, new string, n int) string { return strings.Replace(s, old, new, n) }

const (
	gpu   = "[MONITOR-GPU]\nalgo_type monitor\nsensor VIRTUAL-SENSOR-FORMULA\ndevice gpu\npolling 1000\ntrig 35000 40000\nclr 33000 38000\ntarget 5 8\n\n"
	other = "[SIC-BAT]\nalgo_type sic\ndevice thermal_fcc_override\ntrig 48000\ntarget 48000\n\n"
	mixed = "[MONITOR-BCL]\nalgo_type monitor\nsensor BAT_SOC\ndevice gpu+cpu0+cpu6\ntrig 1\nclr 2\ntarget 6+1324800+1267200\nreverse 1\n\n"
	bat   = "[MONITOR-BAT]\nalgo_type monitor\nsensor VIRTUAL-SENSOR-FORMULA\ndevice battery\npolling 1000\ntrig 41000 43000\nclr 40000 42000\ntarget 1200 1515\n\n"
	sic   = "[SIC-BAT]\nalgo_type sic\nsensor VIRTUAL-SENSOR-FORMULA\ndevice thermal_fcc_override\npolling 1000\nproportion 1\ntrig 45500\nclr 44000\ntarget 45500\nks 1\nki 2\nkc 3\nmax 1000\nmin 300\n\n"
	wls   = "[MONITOR-WIRELESS]\nalgo_type monitor\nsensor VIRTUAL-SENSOR-FORMULA\ndevice wireless_charge\ntrig 40000\nclr 38000\ntarget 5\n\n"
	cpu   = "[MONITOR-CPU]\nalgo_type monitor\nsensor cpu-hotspot\ndevice cpu0\ntrig 90000\nclr 85000\ntarget 1324800\n\n"
)

func crlf(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }

func patchGPU(t *testing.T, s string) (string, GPUReport) {
	t.Helper()
	out, r, err := PatchGPU([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return string(out), r
}

func patchCharge(t *testing.T, s string) (string, ChargeReport) {
	t.Helper()
	out, r, err := PatchCharge([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return string(out), r
}

func countGPU(t *testing.T, s string) int {
	t.Helper()
	bs, err := Blocks([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, b := range bs {
		if reflect.DeepEqual(b.Fields["device"], []string{"gpu"}) {
			n++
		}
	}
	return n
}

func eq(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func wantProfileErr(t *testing.T, err error) {
	t.Helper()
	var pe *ProfileError
	if !errors.As(err, &pe) {
		t.Fatalf("want ProfileError, got %v", err)
	}
}

func wantCodecErr(t *testing.T, err error) {
	t.Helper()
	var ce *CodecError
	if !errors.As(err, &ce) {
		t.Fatalf("want CodecError, got %v", err)
	}
}

var gpuRejects = []struct{ name, src string }{
	{"unknown_controller", rep(gpu, "monitor", "ss", 1)},
	{"unknown_sensor", rep(gpu, "VIRTUAL-SENSOR-FORMULA", "cpu-hotspot", -1)},
	{"missing_target", rep(gpu, "target 5 8\n", "", -1)},
	{"length_mismatch", rep(gpu, "target 5 8", "target 5", -1)},
	{"state_range", rep(gpu, "target 5 8", "target 5 18", -1)},
	{"duplicate_field", gpu + "device gpu\n"},
	{"unknown_field", gpu + "magic_controller 1\n"},
	{"duplicate_section", gpu + gpu},
	{"binary", "\xff\xfe\x00"},
	{"invalid_poll", rep(gpu, "polling 1000", "polling 0", -1)},
	{"control_char", rep(other, "trig 48000", "trig\x0748000", -1) + gpu},
	{"reverse_flag", gpu + "reverse 2\n"},
	{"no_sections", "algo_type monitor\n"},
	{"non_utf8", "[X]\n\xff\n"},
	{"bad_trig", rep(gpu, "trig 35000 40000", "trig 35000 4e4", -1)},
	{"no_trig", rep(gpu, "trig 35000 40000\nclr 33000 38000\ntarget 5 8", "trig\nclr\ntarget", -1)},
	{"two_polls", rep(gpu, "polling 1000", "polling 1000 2000", -1)},
	{"negative_state", rep(gpu, "target 5 8", "target -1 8", -1)},
	{"missing_polling", rep(gpu, "polling 1000\n", "", -1)},
}

func TestProfiles(t *testing.T) {
	t.Run("test_only_dedicated_removed", func(t *testing.T) {
		out, r := patchGPU(t, other+gpu+mixed)
		eq(t, out, other+mixed)
		eq(t, [2]int{len(r.Removed), len(r.RetainedMixed)}, [2]int{1, 1})
	})
	t.Run("test_stock_writer_signal_and_candidate", func(t *testing.T) {
		src := other + gpu + mixed
		eq(t, countGPU(t, src), 1)
		out, _ := patchGPU(t, src)
		eq(t, countGPU(t, out), 0)
	})
	t.Run("test_crlf_and_unicode_non_gpu_bytes", func(t *testing.T) {
		src := crlf("# 原厂配置\n") + crlf(other) + crlf(gpu) + crlf(mixed)
		out, _ := patchGPU(t, src)
		eq(t, out, strings.Replace(src, crlf(gpu), "", -1))
	})
	t.Run("test_no_gpu_identity", func(t *testing.T) {
		out, _ := patchGPU(t, other+mixed)
		eq(t, out, other+mixed)
	})
	t.Run("test_patch_idempotent", func(t *testing.T) {
		out, _ := patchGPU(t, other+gpu)
		again, _ := patchGPU(t, out)
		eq(t, again, out)
	})
	t.Run("test_neighbor_reference_preserved", func(t *testing.T) {
		source := gpu + "[OTHER]\nalgo_type monitor\ndevice cpu0\nsensor MONITOR-GPU\n"
		out, _ := patchGPU(t, source)
		eq(t, out, source[len(gpu):])
	})
	t.Run("test_gpu_comments_blank_lines_and_reverse", func(t *testing.T) {
		src := "# head\n" + rep(gpu, "polling 1000\n", "polling 1000 # ms\n\n   \n# note\nreverse 1\n", -1)
		out, r := patchGPU(t, src)
		eq(t, out, "# head\n")
		eq(t, r.Removed[0].Targets, []string{"5", "8"})
	})
	t.Run("test_block_fields_and_duplicate_keys", func(t *testing.T) {
		last, err := Blocks([]byte("[A]\nk 12"))
		if err != nil {
			t.Fatal(err)
		}
		eq(t, last[0].Fields, map[string][]string{"k": {"12"}})
		eq(t, last[0].End, 8)
		b, err := Blocks([]byte("# x\n[A]\nk 1 2\n\nk 3 # c\n#only\nj\n[B] \r\nz 9\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		eq(t, []any{b[0].Name, b[0].Fields, b[0].DuplicateKeys, b[1].Name, b[1].Fields, len(b[1].DuplicateKeys)},
			[]any{"A", map[string][]string{"k": {"3"}, "j": {}}, []string{"k"}, "B", map[string][]string{"z": {"9"}}, 0})
		eq(t, []int{b[0].Start, b[0].End, b[1].End}, []int{4, 31, 42})
	})
	for _, c := range gpuRejects {
		t.Run("test_reject_"+c.name, func(t *testing.T) {
			_, _, err := PatchGPU([]byte(c.src))
			wantProfileErr(t, err)
		})
	}
}

func newCodec(t *testing.T) *Codec {
	t.Helper()
	c, err := NewCodec(filepath.Join(root, "references/disassembly/mi_thermald"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCodec(t *testing.T) {
	c := newCodec(t)
	t.Run("test_known_cipher_matches_independent_normal", func(t *testing.T) {
		source := rd(t, "references/scene-config/thermal-normal.conf")
		expected := rd(t, "data/thermal-config/scenes/normal.conf")
		plain, kind, err := c.Decode(source)
		if err != nil {
			t.Fatal(err)
		}
		eq(t, plain, expected)
		eq(t, kind, KindWrapped)
		enc, err := c.Encrypt(plain, kind)
		if err != nil || !bytes.Equal(enc, source) {
			t.Fatalf("re-encrypt differs: %v", err)
		}
	})
	t.Run("test_legacy_source_roundtrip", func(t *testing.T) {
		p := []byte("[X]\nalgo_type monitor\ndevice gpu\n")
		enc, err := c.Encrypt(p, KindLegacy)
		if err != nil {
			t.Fatal(err)
		}
		plain, kind, err := c.Decode(enc)
		if err != nil || !bytes.Equal(plain, p) || kind != KindLegacy {
			t.Fatalf("legacy round trip: %q %s %v", plain, kind, err)
		}
	})
	t.Run("test_block_lengths", func(t *testing.T) {
		for _, n := range []int{0, 1, 15, 16, 17, 31, 32, 4097} {
			p := make([]byte, n)
			for i := range p {
				p[i] = byte((i * 31) % 256)
			}
			enc, err := c.Encrypt(p, KindWrapped)
			if err != nil {
				t.Fatal(err)
			}
			dec, err := c.Decrypt(enc)
			if err != nil || !bytes.Equal(dec, p) {
				t.Fatalf("length %d: %v", n, err)
			}
		}
	})
	t.Run("test_plain_passthrough", func(t *testing.T) {
		p := []byte("[X]\nalgo_type simulated\n")
		plain, kind, err := c.Decode(p)
		if err != nil || !bytes.Equal(plain, p) || kind != KindPlaintext {
			t.Fatalf("plaintext: %s %v", kind, err)
		}
	})
	t.Run("test_wrong_pin", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "elf")
		if err := os.WriteFile(f, []byte("not the vendor ELF"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := NewCodec(f)
		wantCodecErr(t, err)
	})
	t.Run("test_truncated_cipher", func(t *testing.T) {
		_, _, err := c.Decode([]byte("cipher123"))
		wantCodecErr(t, err)
	})
	t.Run("test_binary_false_plaintext_refused", func(t *testing.T) {
		_, _, err := c.Decode([]byte("[X]\n\x00" + strings.Repeat("a", 10)))
		wantCodecErr(t, err)
	})
	t.Run("test_invalid_padding", func(t *testing.T) {
		source := rd(t, "references/scene-config/thermal-normal.conf")
		corrupted := append(bytes.Clone(source[:len(source)-16]), make([]byte, 16)...)
		_, _, err := c.Decode(corrupted)
		wantCodecErr(t, err)
	})
	// Only the last pad byte is valid (…0x03 0x02): every pad byte is checked.
	t.Run("test_partial_padding", func(t *testing.T) {
		enc, err := c.crypt(append(bytes.Repeat([]byte{'x'}, 14), 3, 2), false, false)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Decrypt(enc[:16])
		wantCodecErr(t, err)
	})
}

var chargeRejects = []struct{ name, bad string }{
	{"mixed_wired_device", rep(bat, "device battery", "device battery+cpu0", -1)},
	{"mixed_fcc_device", rep(sic, "device thermal_fcc_override", "device thermal_fcc_override+wls_tx", -1)},
	{"bat_unknown_controller", rep(bat, "monitor", "sic", 1)},
	{"bat_unknown_sensor", rep(bat, "VIRTUAL-SENSOR-FORMULA", "battery", -1)},
	{"bat_unknown_field", bat + "magic 1\n"},
	{"bat_duplicate_field", bat + "device battery\n"},
	{"bat_length_mismatch", rep(bat, "target 1200 1515", "target 1200", -1)},
	{"bat_no_trig", rep(bat, "trig 41000 43000\nclr 40000 42000\ntarget 1200 1515", "trig\nclr\ntarget", -1)},
	{"bat_target_range", rep(bat, "1515", "1601", -1)},
	{"bat_negative_target", rep(bat, "1200", "-1", -1)},
	{"bat_bad_int", rep(bat, "1200", "12x", -1)},
	{"sic_unknown_controller", rep(sic, "algo_type sic", "algo_type monitor", -1)},
	{"sic_unknown_sensor", rep(sic, "VIRTUAL-SENSOR-FORMULA", "battery", -1)},
	{"sic_unknown_field", sic + "kd 1\n"},
	{"sic_duplicate_field", sic + "max 900\n"},
	{"sic_length_mismatch", rep(sic, "min 300", "min 300 200", -1)},
	{"sic_missing_max", rep(sic, "max 1000\n", "", -1)},
	{"sic_bound_range", rep(sic, "max 1000", "max 30001", -1)},
	{"sic_negative_bound", rep(sic, "min 300", "min -1", -1)},
}

func TestChargeProfiles(t *testing.T) {
	t.Run("test_wired_removed_others_kept", func(t *testing.T) {
		out, r := patchCharge(t, cpu+bat+wls+sic+mixed)
		eq(t, out, cpu+wls+mixed)
		eq(t, r, ChargeReport{
			Removed:             []ChargeRemoved{{"MONITOR-BAT", "battery", "monitor"}, {"SIC-BAT", "thermal_fcc_override", "sic"}},
			RetainedOtherCharge: []string{"MONITOR-WIRELESS"},
		})
	})
	t.Run("test_charger_names_counted_as_other_charge", func(t *testing.T) {
		src := rep(rep(wls, "[MONITOR-WIRELESS]", "[A]", -1), "wireless_charge", "wls_tx", -1) +
			rep(rep(wls, "[MONITOR-WIRELESS]", "[B]", -1), "wireless_charge", "cpu0+charger_temp", -1) + cpu
		out, r := patchCharge(t, src)
		eq(t, out, src)
		eq(t, r, ChargeReport{Removed: []ChargeRemoved{}, RetainedOtherCharge: []string{"A", "B"}})
	})
	t.Run("test_crlf_and_last_section", func(t *testing.T) {
		out, _ := patchCharge(t, crlf(cpu+sic+wls+bat))
		eq(t, out, crlf(cpu+wls))
	})
	t.Run("test_idempotent", func(t *testing.T) {
		out, _ := patchCharge(t, bat+cpu)
		again, r := patchCharge(t, out)
		eq(t, again, out)
		eq(t, r, ChargeReport{Removed: []ChargeRemoved{}, RetainedOtherCharge: []string{}})
	})
	for _, c := range chargeRejects {
		t.Run("test_reject_"+c.name, func(t *testing.T) {
			_, _, err := PatchCharge([]byte(cpu + c.bad + wls))
			wantProfileErr(t, err)
		})
	}
}

// The nogpu/nochg payload variants are the dynamic_ttj-only payload plus these patches.
func TestModulePayloads(t *testing.T) {
	t.Run("test_variants_match_patches", func(t *testing.T) {
		c := newCodec(t)
		mod := filepath.Join(root, "module/v3")
		paths, err := filepath.Glob(filepath.Join(mod, "thermal", "*.conf"))
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, p := range paths {
			name := filepath.Base(p)
			if IsControlFile(name) {
				continue
			}
			src, _ := os.ReadFile(p)
			base, kind, err := c.Decode(src)
			if err != nil {
				t.Fatal(err)
			}
			nogpu, _, err1 := PatchGPU(base)
			nochg, _, err2 := PatchCharge(base)
			both, _, err3 := PatchCharge(nogpu)
			if err := errors.Join(err1, err2, err3); err != nil {
				t.Fatal(name, err)
			}
			for d, want := range map[string][]byte{"thermal-nogpu": nogpu, "thermal-nochg": nochg, "thermal-nogpu-nochg": both} {
				got, gkind, err := c.Decode(rd(t, filepath.Join("module/v3", d, name)))
				if err != nil || !bytes.Equal(got, want) || gkind != kind {
					t.Errorf("variant %s file %s differs (%v)", d, name, err)
				}
			}
			checked++
		}
		eq(t, checked, 102)
	})
}
