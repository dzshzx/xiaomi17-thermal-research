package quickcharge

// Offline regression of the BAA updater replay. Subtest names are the case
// names of the strategy-engineering regression.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

var root = func() string { r, _ := filepath.Abs("../../.."); return r }()

func TestBaaChecks(t *testing.T) {
	t.Run("test_failed_check_raises_and_is_not_recorded", func(t *testing.T) {
		r := &replay{}
		var ce *CheckError
		if err := r.check("bad", false, pycompat.NewObj("v", 1)); !errors.As(err, &ce) {
			t.Fatalf("want CheckError, got %v", err)
		}
		if err := r.check("good", true, pycompat.NewObj("v", 2)); err != nil {
			t.Fatal(err)
		}
		if got, _ := json.Marshal(r.cases); string(got) != `[{"name":"good","passed":true,"details":{"v":2}}]` {
			t.Fatalf("cases: %s", got)
		}
	})
}

func TestBaaReplay(t *testing.T) {
	t.Run("test_archived_outputs_reproduced", func(t *testing.T) {
		if _, err := exec.LookPath("aarch64-linux-gnu-objdump"); err != nil {
			t.Skip("needs aarch64-linux-gnu-objdump to disassemble the pinned KO")
		}
		for _, table := range []string{"local", "global"} {
			out := filepath.Join(t.TempDir(), "out.json")
			var log bytes.Buffer
			err := RunBAA([]string{
				filepath.Join(root, "references/disassembly/mca_strategy_quickchg.analysis.ko"),
				filepath.Join(root, "data/module-runtime/20261006/control-paths/"+table+"-batt-para-atl.raw"),
				out,
			}, &log)
			if err != nil {
				t.Fatal(table, err)
			}
			got, _ := os.ReadFile(out)
			want, _ := os.ReadFile(filepath.Join(root, "data/strategy-engineering/20261006/baa-"+table+"-replay.json"))
			if !pycompat.SameJSON(got, want) {
				t.Errorf("%s: output differs from the archived replay", table)
			}
			if !strings.Contains(log.String(), "BAA_GATE_REPLAY: 12 PASS") {
				t.Errorf("%s: log %q", table, log.String())
			}
		}
		ko := filepath.Join(root, "references/disassembly/mca_strategy_quickchg.analysis.ko")
		if _, err := loadCode(ko, "mca_quick_charge_can_tbat_do_charge", "no_such_function"); err == nil {
			t.Error("a function missing from the disassembly was accepted")
		}
	})
}
