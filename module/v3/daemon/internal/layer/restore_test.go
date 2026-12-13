package layer

// scripts/test_tj_layer.py 第 58 项起：原子复制、撤下后的恢复确认、退避、待恢复写入文件与被结束后补做。

import (
	"os"
	"strings"
	"testing"
)

func mustReadDir(p string) []os.DirEntry {
	e, _ := os.ReadDir(p)
	return e
}

func TestLayerCopyAndRestore(t *testing.T) {
	runCases(t, []lcase{
		// 58
		{"复制中途失败不留半文件", func(f *fx) string {
			f.big()
			lim := 2048
			f.cpLimit(&lim)
			f.sync(1)
			return s("L=%s final=%s n=%d", f.l.State, f.yn("dst/thermal-normal.conf"), f.nA())
		}, "L=skip:copy_failed final=n n=0"},
		// 59
		{"复制失败恢复后正常接管", func(f *fx) string {
			f.big()
			lim := 2048
			f.cpLimit(&lim)
			f.sync(1)
			lim = -1
			f.sync(1)
			st, _ := os.Stat(f.p("dst/thermal-normal.conf"))
			return s("L=%s bytes=%d n=%d", f.l.State, st.Size(), f.nA())
		}, "L=active bytes=32768 n=2"},
		// 60
		{"残留临时文件被清理", func(f *fx) string {
			f.write("dst/.xtc.thermal-normal.conf.tmp", "")
			f.sync(1)
			return s("L=%s n=%d", f.l.State, f.nA())
		}, "L=active n=2"},
		// 61
		{"他人同名临时外文件仍保护", func(f *fx) string {
			f.write("dst/.hidden-theirs", "theirs\n")
			f.sync(1)
			f.sync(0)
			return "left=" + strings.Join(f.lsA(), "\n")
		}, "left=.hidden-theirs"},
		// 62
		{"撤下后服务重启失败不报关闭", func(f *fx) string {
			f.sync(1, "nogpu")
			f.sys.spOK = false
			f.sync(0)
			return s("L=%s n=%d dtj=%s", f.l.State, f.n(), f.dtj())
		}, "L=error:restore n=0 dtj=95000"},
		// 63
		{"服务恢复后补重启", func(f *fx) string {
			f.sync(1, "nogpu")
			r0 := f.r()
			f.sys.spOK = false
			f.sync(0)
			f.sys.spOK = true
			f.sync(0)
			return s("L=%s extra=%d", f.l.State, f.r()-r0)
		}, "L=off extra=1"},
		// 64
		{"撤下时阈值写不进不报关闭", func(f *fx) string {
			f.sync(1)
			f.step()
			f.dtjBad()
			f.sync(0)
			return s("L=%s n=%d", f.l.State, f.n())
		}, "L=error:restore n=0"},
		// 65
		{"阈值恢复可写后补写95000", func(f *fx) string {
			f.sync(1)
			f.step()
			f.dtjBad()
			f.sync(0)
			f.dtjOK()
			f.sync(0)
			f.step()
			return s("L=%s tj=%s dtj=%s", f.l.State, f.l.TJState, f.dtj())
		}, "L=off tj=off dtj=95000"},
		// 66
		{"跳过路径同样确认恢复", func(f *fx) string {
			f.sync(1)
			f.step()
			f.dtjBad()
			f.mkdir("peer")
			f.sync(1)
			a := f.l.State
			f.dtjOK()
			f.sync(1)
			return s("%s %s dtj=%s", a, f.l.State, f.dtj())
		}, "error:restore skip:conflict_eclipse dtj=95000"},
		{"重新接管清除待恢复", func(f *fx) string {
			f.sync(1)
			f.step()
			f.dtjBad()
			f.sync(0)
			f.dtjOK()
			f.sync(1)
			f.step()
			return s("L=%s pend=%s%s dtj=%s", f.l.State, b01(f.l.lay.rsDTJ), b01(f.l.ReloadPending), f.dtj())
		}, "L=active pend=00 dtj=105000"},
	})
}

func TestLayerBackoff(t *testing.T) {
	runCases(t, []lcase{
		// 67
		{"恢复确认持续失败按退避重启", func(f *fx) string {
			f.sync(1, "nogpu")
			f.l.lay.want = "1:nogpu"
			f.spcnt()
			f.ticks(150, 0, "base")
			return s("L=%s setprop=%d sleeps=%d", f.l.State, f.sys.spCalls, f.sys.sleeps)
		}, "L=error:restore setprop=4 sleeps=80"},
		// 68
		{"退避期间阈值仍每次重试", func(f *fx) string {
			f.sync(1)
			f.step()
			f.dtjBad()
			f.sys.spOK = false
			f.sync(0)
			f.sync(0)
			f.dtjOK()
			f.sync(0)
			return s("L=%s dtj=%s pend=%s%s", f.l.State, f.dtj(), b01(f.l.lay.rsDTJ), b01(f.l.ReloadPending))
		}, "L=error:restore dtj=95000 pend=01"},
		// 69
		{"退避后服务恢复仍能确认", func(f *fx) string {
			f.sync(1, "nogpu")
			f.sys.spOK = false
			f.sync(0)
			f.sync(0)
			f.sync(0)
			a := f.l.State
			f.sys.spOK = true
			f.sync(0)
			return s("a=%s L=%s n=%d", a, f.l.State, f.l.lay.rsN)
		}, "a=error:restore L=off n=0"},
		// 70
		{"部分撤下立即重启已删文件", func(f *fx) string {
			f.sync(1)
			r0 := f.r()
			f.failRm(f.p("dst/thermal-camera.conf"))
			f.sync(0)
			a := s("%s +%d", f.l.State, f.r()-r0)
			f.sync(0)
			b := s("%s +%d", f.l.State, f.r()-r0)
			f.l.fs = nil
			f.sync(0)
			return s("%s | %s | %s +%d", a, b, f.l.State, f.r()-r0)
		}, "error:revert +1 | error:revert +1 | off +2"},
		// 71
		{"部分撤下重启未确认后续补做", func(f *fx) string {
			f.sync(1)
			f.failRm(f.p("dst/thermal-camera.conf"))
			f.sys.spOK = false
			f.sync(0)
			a := s("%s td=%s", f.l.State, b01(f.l.ReloadPending))
			r0 := f.r()
			f.sys.spOK = true
			f.sync(0)
			return s("%s | %s td=%s +%d", a, f.l.State, b01(f.l.ReloadPending), f.r()-r0)
		}, "error:revert td=1 | error:revert td=0 +1"},
		// 72
		{"关闭时清理残留临时文件", func(f *fx) string {
			f.sync(1)
			f.write("dst/.xtc.thermal-normal.conf.tmp", "")
			f.sync(0)
			return s("L=%s left=%send", f.l.State, joinSp(f.lsA()))
		}, "L=off left=end"},
		// 73
		{"无载荷跳过时清理残留临时文件", func(f *fx) string {
			f.sync(1)
			f.write("dst/.xtc.thermal-camera.conf.tmp", "")
			f.rm("mod/thermal/manifest.txt")
			f.sync(1)
			return s("L=%s left=%send", f.l.State, joinSp(f.lsA()))
		}, "L=skip:no_payload left=end"},
	})
}

// joinSp 对应 `ls -A | tr "\n" " "`。
func joinSp(names []string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n + " ")
	}
	return b.String()
}

func TestLayerPending(t *testing.T) {
	runCases(t, []lcase{
		// 74
		{"服务重启未确认跨守护重启仍补做", func(f *fx) string {
			f.sync(1, "nogpu")
			f.l.lay.want = "1:nogpu"
			f.sys.spOK = false
			f.tick(0, "base")
			a := s("%s pf=%s", f.l.State, f.pf())
			f.newDaemon()
			f.sys.spOK = true
			r0 := f.r()
			f.tick(0, "base")
			return s("%s | %s +%d pf=%s", a, f.l.State, f.r()-r0, f.pf())
		}, "error:restore pf=dtj=0 td=1 | off +1 pf=none"},
		// 75
		{"阈值未回写跨守护重启仍补写", func(f *fx) string {
			f.sync(1)
			f.step()
			f.l.lay.want = "1:base"
			f.dtjBad()
			f.tick(0, "base")
			a := s("%s pf=%s", f.l.State, f.pf())
			f.dtjOK()
			f.newDaemon()
			f.tick(0, "base")
			f.step()
			return s("%s | L=%s tj=%s dtj=%s pf=%s", a, f.l.State, f.l.TJState, f.dtj(), f.pf())
		}, "error:restore pf=dtj=1 td=0 | L=off tj=off dtj=95000 pf=none"},
		// 76
		{"待恢复记录在重新接管后清除", func(f *fx) string {
			f.sync(1, "nogpu")
			f.l.lay.want = "1:nogpu"
			f.sys.spOK = false
			f.tick(0, "base")
			f.newDaemon()
			f.sys.spOK = true
			f.tick(1, "nogpu")
			f.step()
			return s("L=%s dtj=%s pf=%s", f.l.State, f.dtj(), f.pf())
		}, "L=active dtj=105000 pf=none"},
		// 77
		{"接管后服务重启未确认按30秒重试", func(f *fx) string {
			f.sys.spOK = false
			f.tick(1, "nogpu")
			a := s("%s/%s td=%s pf=%s", f.l.State, f.l.Set, b01(f.l.ReloadPending), f.pf())
			f.sys.spOK = true
			r0 := f.r()
			f.ticks(20, 1, "nogpu")
			return s("%s | %s td=%s +%d pf=%s", a, f.l.State, b01(f.l.ReloadPending), f.r()-r0, f.pf())
		}, "active/nogpu td=1 pf=dtj=0 td=1 | active td=0 +1 pf=none"},
		// 78
		{"接管后服务持续不重载按退避", func(f *fx) string {
			f.spcnt()
			f.ticks(151, 1, "nogpu")
			return s("L=%s td=%s setprop=%d sleeps=%d", f.l.State, b01(f.l.ReloadPending), f.sys.spCalls, f.sys.sleeps)
		}, "L=active td=1 setprop=4 sleeps=80"},
		// 79：一个旧的自有文件既删不掉也覆盖不了，另一个文件能新放进去：不能每 30 秒"放→删→重启服务"
		{"撤不掉的旧文件不引发反复重启", func(f *fx) string {
			f.sync(1)
			f.rm("dst/thermal-camera.conf")
			f.newpay("thermal-normal.conf")
			f.failRm(f.p("dst/thermal-normal.conf"))
			f.failMv(f.p("dst/thermal-normal.conf"))
			f.l.lay.want = ""
			f.spcnt()
			f.ticks(150, 1, "base")
			return s("L=%s setprop=%d camera=%s", f.l.State, f.sys.spCalls, f.yn("dst/thermal-camera.conf"))
		}, "L=error:revert setprop=0 camera=n"},
		// 80
		{"待重启期间新删文件不清零退避", func(f *fx) string {
			f.sync(1, "nogpu")
			f.l.lay.want = "1:nogpu"
			f.spcnt()
			f.tick(0, "base")
			f.tick(0, "base")
			a := s("n=%d w=%d", f.l.lay.rsN, f.l.lay.rsWait)
			f.l.lay.fresh = nil
			f.l.rsTDNew()
			return s("%s | n=%d w=%d td=%s", a, f.l.lay.rsN, f.l.lay.rsWait, b01(f.l.ReloadPending))
		}, "n=1 w=0 | n=1 w=0 td=1"},
	})
}

// 第六轮 R6-3：撤下或接管途中被结束（shell 在当前命令后执行 trap）：真实退出清理将待重启写入文件，新守护补重启。
func TestLayerKilled(t *testing.T) {
	killedOr := func(f *fx, killed bool, want int, set string) string {
		if !killed {
			return "notreached"
		}
		return f.onTerm(want, set)
	}
	runCases(t, []lcase{
		{"撤下时服务重启中被结束新守护补重启", func(f *fx) string {
			f.sync(1, "nogpu")
			f.l.lay.want = "1:nogpu"
			f.sys.onSetprop = kill
			return killedOr(f, untilKill(func() { f.tick(0, "base") }), 0, "base")
		}, "pf=dtj=0 td=1 | off td=0 +1 pf=none"},
		{"接管时服务重启中被结束新守护补重启", func(f *fx) string {
			f.sys.onSetprop = kill
			return killedOr(f, untilKill(func() { f.tick(1, "nogpu") }), 1, "nogpu")
		}, "pf=dtj=0 td=1 | active td=0 +1 pf=none"},
		// 文件刚删完或刚放好、还没记待重启时被结束：须在改动前已写入文件
		{"撤下删完文件即被结束新守护补重启", func(f *fx) string {
			f.sync(1, "nogpu")
			f.l.lay.want = "1:nogpu"
			f.ops().remove = func(p string) error {
				err := removeFile(p)
				if len(f.ls()) == 0 {
					kill()
				}
				return err
			}
			return killedOr(f, untilKill(func() { f.tick(0, "base") }), 0, "base")
		}, "pf=dtj=0 td=1 | off td=0 +1 pf=none"},
		{"接管放好文件即被结束新守护补重启", func(f *fx) string {
			f.ops().rename = func(a, b string) error {
				err := os.Rename(a, b)
				if b == f.p("dst/thermal-camera.conf") {
					kill()
				}
				return err
			}
			return killedOr(f, untilKill(func() { f.tick(1, "nogpu") }), 1, "nogpu")
		}, "pf=dtj=0 td=1 | active td=0 +1 pf=none"},
		{"切换载荷覆盖文件即被结束新守护补重启", func(f *fx) string {
			f.sync(1, "base")
			f.l.lay.want = "1:base"
			f.ops().rename = func(a, b string) error {
				err := os.Rename(a, b)
				if b == f.p("dst/thermal-normal.conf") {
					kill()
				}
				return err
			}
			return killedOr(f, untilKill(func() { f.tick(1, "nogpu") }), 1, "nogpu")
		}, "pf=dtj=0 td=1 | active td=0 +1 pf=none"},
		// 对照：只放了新文件又撤回（服务没加载过）不留待重启、不重启服务
		{"只撤本轮新放文件不记待重启", func(f *fx) string {
			f.big()
			lim := 2048
			f.cpLimit(&lim)
			f.tick(1, "base")
			return s("L=%s td=%s r=%d pf=%s", f.l.State, b01(f.l.ReloadPending), f.r(), f.pf())
		}, "L=skip:copy_failed td=0 r=0 pf=none"},
		{"对照：正常退出清理不留待恢复", func(f *fx) string {
			f.tick(1, "base")
			f.l.ExitCleanup()
			return s("L=%s dtj=%s pf=%s", f.l.State, f.dtj(), f.pf())
		}, "L=active dtj=95000 pf=none"},
	})
}

func TestRejectBrokenManifest(t *testing.T) {
	for _, content := range []string{"", " \n", "missing.conf\n", "thermal-normal.conf bad bad\n"} {
		f := newFx(t)
		f.sync(1)
		f.write("mod/thermal/manifest.txt", content)
		f.sync(1)
		if f.l.State != "skip:payload_corrupt" || f.n() != 0 {
			t.Errorf("清单 %q，状态 %s，剩余 %d 个文件", content, f.l.State, f.n())
		}
	}
}

func TestExitRetryTJ(t *testing.T) {
	f := newFx(t)
	f.sync(1)
	f.rm("tm/dynamic_tj")
	f.mkdir("tm/dynamic_tj")
	f.l.ExitCleanup()
	f.newDaemon()
	if !f.l.lay.rsDTJ {
		t.Fatal("未记录退出时失败的恢复")
	}
	f.rm("tm/dynamic_tj")
	f.write("tm/dynamic_tj", "105000")
	f.l.Tick(false, "")
	if f.cat("tm/dynamic_tj") != "95000" || f.exists("data/layer.pending") {
		t.Fatal("新实例未恢复出厂阈值或清除标记")
	}
}
