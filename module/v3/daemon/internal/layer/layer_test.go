package layer

// 逐条移植 scripts/test_tj_layer.py 的 CASES（用例名与原用例名相同，期望输出与原 echo 格式相同）。
// 未移植的四项（tj_conf_check 两项属 conf 包；卸载脚本两项属 uninstall.sh）见实现者报告。

import (
	"fmt"
	"strings"
	"testing"
)

type lcase struct {
	name string
	run  func(f *fx) string
	want string
}

func runCases(t *testing.T, cases []lcase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFx(t)
			if got := c.run(f); got != c.want {
				t.Errorf("\n got: %s\nwant: %s\nlog:\n  %s", got, c.want, strings.Join(f.log.lines, "\n  "))
			}
		})
	}
}

func s(format string, a ...any) string { return fmt.Sprintf(format, a...) }

// 原 HOT / LOSE / LOOP40：保护触发、全部失读、再跑 40 轮。
func (f *fx) hot() {
	f.sync(1)
	f.step()
	f.write("z/cpu/temp", "108000\n")
	f.steps(3)
}
func (f *fx) lose() { f.rm("z/cpu/temp"); f.rm("z/gpu/temp") }

// 原 TR：两个降频点，一个已是 105000，一个停在 95000。
func (f *fx) tr() {
	f.l.tj.trips = []string{f.p("z/t0"), f.p("z/t1")}
	f.write("z/t0", "105000\n")
	f.write("z/t1", "95000\n")
}

func TestLayerBasic(t *testing.T) {
	runCases(t, []lcase{
		// 1
		{"空目录应用", func(f *fx) string {
			f.sync(1)
			return s("L=%s n=%d r=%d man=%s", f.l.State, f.n(), f.r(), f.manY())
		}, "L=active n=2 r=1 man=y"},
		// 2
		{"重复同步不重启", func(f *fx) string { f.sync(1); f.sync(1); return s("L=%s r=%d", f.l.State, f.r()) }, "L=active r=1"},
		// 3
		{"原厂哈希不符跳过", func(f *fx) string {
			f.write("odm/thermal-camera.conf", "changed\n")
			f.sync(1)
			return s("L=%s n=%d r=%d", f.l.State, f.n(), f.r())
		}, "L=skip:odm_mismatch n=0 r=0"},
		// 4
		{"应用后ROM变化撤下", func(f *fx) string {
			f.sync(1)
			f.write("odm/thermal-camera.conf", "changed\n")
			f.sync(1)
			return s("L=%s n=%d r=%d", f.l.State, f.n(), f.r())
		}, "L=skip:odm_mismatch n=0 r=2"},
		// 5
		{"他人文件不覆盖", func(f *fx) string {
			f.write("dst/thermal-normal.conf", "theirs\n")
			f.sync(1)
			return s("L=%s foreign=%s n=%d", f.l.State, f.cat("dst/thermal-normal.conf"), f.n())
		}, "L=skip:foreign_config foreign=theirs n=1"},
		// 6
		{"Eclipse存在跳过", func(f *fx) string { f.mkdir("peer"); f.sync(1); return s("L=%s n=%d", f.l.State, f.n()) },
			"L=skip:conflict_eclipse n=0"},
		// 7
		{"Eclipse已禁用允许", func(f *fx) string {
			f.mkdir("peer")
			f.write("peer/disable", "")
			f.sync(1)
			return s("L=%s", f.l.State)
		}, "L=active"},
		// 8
		{"关闭撤下并复位阈值", func(f *fx) string {
			f.sync(1)
			f.write("tm/dynamic_tj", "105000\n")
			f.sync(0)
			return s("L=%s n=%d dtj=%s r=%d man=%s", f.l.State, f.n(), f.dtj(), f.r(), f.manYN())
		}, "L=off n=0 dtj=95000 r=2 man=n"},
		// 9
		{"撤下只删自己的文件", func(f *fx) string {
			f.sync(1)
			f.write("dst/extra.conf", "theirs\n")
			f.sync(0)
			return "left=" + strings.Join(f.ls(), "\n")
		}, "left=extra.conf"},
		// 10
		{"载荷损坏跳过", func(f *fx) string {
			f.write("mod/thermal/thermal-normal.conf", "bad\n")
			f.sync(1)
			return s("L=%s n=%d", f.l.State, f.n())
		}, "L=skip:payload_corrupt n=0"},
		// 11
		{"无载荷跳过", func(f *fx) string { f.rm("mod/thermal/manifest.txt"); f.sync(1); return s("L=%s", f.l.State) }, "L=skip:no_payload"},
		// 12
		{"模块目录消失仍可撤下", func(f *fx) string { f.sync(1); f.rmrf("mod"); f.sync(0); return s("n=%d", f.n()) }, "n=0"},
	})
}

func TestLayerTJGuard(t *testing.T) {
	runCases(t, []lcase{
		// 13
		{"持有目标阈值", func(f *fx) string { f.sync(1); f.step(); return s("S=%s dtj=%s", f.l.TJState, f.dtj()) }, "S=armed dtj=105000"},
		// 14
		{"配置层未生效不写阈值", func(f *fx) string {
			f.write("odm/thermal-camera.conf", "changed\n")
			f.sync(1)
			f.step()
			return s("S=%s dtj=%s", f.l.TJState, f.dtj())
		}, "S=off dtj=95000"},
		// 15
		{"Tj保险触发与恢复", func(f *fx) string {
			f.sync(1)
			f.step()
			f.write("z/cpu/temp", "108000\n")
			f.steps(2)
			a := f.l.TJState + "/" + f.dtj()
			f.step()
			b := f.l.TJState + "/" + f.dtj()
			f.write("z/cpu/temp", "90000\n")
			f.steps(30)
			c := f.l.TJState + "/" + f.dtj()
			f.step()
			d := f.l.TJState + "/" + f.dtj()
			return s("%s %s %s %s", a, b, c, d)
		}, "armed/105000 guard/95000 guard/95000 armed/105000"},
		// 16
		{"保险计数遇回落清零", func(f *fx) string {
			f.sync(1)
			f.step()
			f.write("z/gpu/temp", "108000\n")
			f.step()
			f.write("z/gpu/temp", "100000\n")
			f.step()
			f.write("z/gpu/temp", "108000\n")
			f.step()
			return s("S=%s dtj=%s", f.l.TJState, f.dtj())
		}, "S=armed dtj=105000"},
		// 17
		{"电池保险丝回出厂", func(f *fx) string {
			f.sync(1)
			f.step()
			f.in.Tripped, f.in.TripSrc = true, "batt"
			f.step()
			return s("S=%s dtj=%s", f.l.TJState, f.dtj())
		}, "S=fuse dtj=95000"},
		// 18
		{"die保险丝不动阈值", func(f *fx) string {
			f.sync(1)
			f.step()
			f.in.Tripped, f.in.TripSrc = true, "tdie"
			f.step()
			return s("S=%s dtj=%s", f.l.TJState, f.dtj())
		}, "S=armed dtj=105000"},
		// 19
		{"外部改写被纠正", func(f *fx) string {
			f.sync(1)
			f.step()
			f.write("tm/dynamic_tj", "1095095\n")
			f.step()
			return "dtj=" + f.dtj()
		}, "dtj=105000"},
		// 22
		{"保险按秒计时（慢循环）", func(f *fx) string {
			f.sync(1)
			f.step()
			f.stepS = 3
			f.write("z/cpu/temp", "108000\n")
			f.steps(2)
			a := f.l.TJState
			f.step()
			return a + " " + f.l.TJState
		}, "armed guard"},
		// 23
		{"恢复按秒计时", func(f *fx) string {
			f.sync(1)
			f.step()
			f.write("z/cpu/temp", "108000\n")
			f.steps(3)
			f.write("z/cpu/temp", "90000\n")
			f.stepS = 5
			f.steps(12)
			a := f.l.TJState
			f.step()
			return a + " " + f.l.TJState
		}, "guard armed"},
	})
}

// Tj 保险的边界：阈值本身算过热、恢复门槛本身算冷却；保护中回升到门槛以上，冷却计时从头算。
func TestLayerTJGuardEdges(t *testing.T) {
	runCases(t, []lcase{
		{"等于保险阈值算过热", func(f *fx) string {
			f.sync(1)
			f.step()
			f.write("z/cpu/temp", "107000\n")
			f.steps(2)
			a := f.l.TJState
			f.step()
			return a + " " + f.l.TJState
		}, "armed guard"},
		{"等于恢复门槛算冷却", func(f *fx) string {
			f.hot()
			f.write("z/cpu/temp", "95000\n")
			f.steps(30)
			a := f.l.TJState
			f.step()
			return a + " " + f.l.TJState
		}, "guard armed"},
		{"冷却中回升则重新计时", func(f *fx) string {
			f.hot()
			f.write("z/cpu/temp", "90000\n")
			f.steps(20)
			f.write("z/cpu/temp", "100000\n")
			f.step()
			f.write("z/cpu/temp", "90000\n")
			f.steps(30)
			a := f.l.TJState
			f.step()
			return a + " " + f.l.TJState
		}, "guard armed"},
	})
}

func TestLayerSets(t *testing.T) {
	runCases(t, []lcase{
		// 24
		{"切换到去GPU载荷", func(f *fx) string {
			f.sync(1, "base")
			r0 := f.r()
			f.sync(1, "nogpu")
			return s("L=%s/%s normal=%s r=%d", f.l.State, f.l.Set, f.cat("dst/thermal-normal.conf"), f.r()-r0)
		}, "L=active/nogpu normal=layer-normal-nogpu r=1"},
		// 25
		{"另一套载荷文件不算他人", func(f *fx) string {
			f.sync(1, "nogpu")
			f.sync(1, "base")
			return s("L=%s/%s normal=%s", f.l.State, f.l.Set, f.cat("dst/thermal-normal.conf"))
		}, "L=active/base normal=layer-normal"},
		// 24b
		{"切换到去充电载荷", func(f *fx) string {
			f.sync(1, "nogpu")
			r0 := f.r()
			f.sync(1, "nogpu-nochg")
			a := f.l.State + "/" + f.l.Set + ":" + f.cat("dst/thermal-normal.conf")
			f.sync(1, "nochg")
			return s("%s %s/%s:%s r=%d n=%d", a, f.l.State, f.l.Set, f.cat("dst/thermal-normal.conf"), f.r()-r0, f.n())
		}, "active/nogpu-nochg:layer-normal-nogpu-nochg active/nochg:layer-normal-nochg r=2 n=2"},
		{"撤下去充电载荷", func(f *fx) string { f.sync(1, "nogpu-nochg"); f.sync(0); return s("n=%d", f.n()) }, "n=0"},
		{"模块消失后撤下去充电载荷", func(f *fx) string { f.sync(1, "nochg"); f.rmrf("mod"); f.sync(0); return s("n=%d", f.n()) }, "n=0"},
		{"去充电载荷清单缺失跳过", func(f *fx) string {
			f.rm("mod/thermal-nochg/manifest.txt")
			f.sync(1, "nochg")
			return s("L=%s n=%d", f.l.State, f.n())
		}, "L=skip:no_payload n=0"},
		// 26
		{"撤下去GPU载荷", func(f *fx) string { f.sync(1, "nogpu"); f.sync(0); return s("n=%d", f.n()) }, "n=0"},
		// 27
		{"模块消失后撤下去GPU载荷", func(f *fx) string { f.sync(1, "nogpu"); f.rmrf("mod"); f.sync(0); return s("n=%d", f.n()) }, "n=0"},
		// 28
		{"去GPU载荷重复同步不重启", func(f *fx) string { f.sync(1, "nogpu"); f.sync(1, "nogpu"); return s("r=%d", f.r()) }, "r=1"},
	})
}

func TestLayerTrips(t *testing.T) {
	runCases(t, []lcase{
		// 29
		{"被拒的降频点6秒后直写校正", func(f *fx) string {
			f.sync(1)
			f.tr()
			f.steps(4)
			a := f.cat("z/t1")
			f.step()
			return s("%s %s fixes=%d bad=%d", a, f.cat("z/t1"), f.l.TripFixes, f.l.TripBad)
		}, "95000 105000 fixes=1 bad=0"},
		// 30
		{"传播延迟内自愈不直写", func(f *fx) string {
			f.sync(1)
			f.tr()
			f.steps(2)
			f.write("z/t1", "105000\n")
			f.steps(4)
			t0 := "none"
			if f.l.tj.badSet {
				t0 = itoa(f.l.tj.badT0)
			}
			return s("fixes=%d bad=%d t0=%s", f.l.TripFixes, f.l.TripBad, t0)
		}, "fixes=0 bad=0 t0=none"},
		// 31
		{"保险期间按95000校正", func(f *fx) string {
			f.sync(1)
			f.l.tj.trips = []string{f.p("z/t0"), f.p("z/t1")}
			f.write("z/t0", "105000\n")
			f.write("z/t1", "105000\n")
			f.step()
			f.write("z/cpu/temp", "108000\n")
			f.steps(3)
			f.write("z/t0", "95000\n")
			f.steps(5)
			return s("%s %s %s fixes=%d", f.l.TJState, f.cat("z/t0"), f.cat("z/t1"), f.l.TripFixes)
		}, "guard 95000 95000 fixes=1"},
		// 32
		{"配置层未生效不校正", func(f *fx) string {
			f.write("odm/thermal-camera.conf", "changed\n")
			f.sync(1)
			f.tr()
			f.steps(6)
			return s("%s fixes=%d", f.cat("z/t1"), f.l.TripFixes)
		}, "95000 fixes=0"},
	})
}

func TestLayerChipUnreadable(t *testing.T) {
	tjNow := func(f *fx) string {
		if f.l.TJNow == nil {
			return "none"
		}
		return itoa(*f.l.TJNow)
	}
	runCases(t, []lcase{
		// 33
		{"保护中全部失读不解除", func(f *fx) string {
			f.hot()
			a := f.l.TJState + "/" + f.dtj()
			f.lose()
			f.steps(40)
			return s("%s %s/%s max=%s", a, f.l.TJState, f.dtj(), tjNow(f))
		}, "guard/95000 guard/95000 max=none"},
		// 34
		{"保护中失读后读数仍高保持", func(f *fx) string {
			f.hot()
			f.lose()
			f.steps(40)
			f.write("z/cpu/temp", "108000\n")
			f.write("z/gpu/temp", "55000\n")
			f.steps(3)
			return f.l.TJState + "/" + f.dtj()
		}, "guard/95000"},
		// 35
		{"保护中失读恢复后按秒计凉", func(f *fx) string {
			f.hot()
			f.lose()
			f.steps(40)
			f.write("z/cpu/temp", "90000\n")
			f.write("z/gpu/temp", "55000\n")
			f.steps(30)
			a := f.l.TJState
			f.step()
			return s("%s %s/%s", a, f.l.TJState, f.dtj())
		}, "guard armed/105000"},
		// 36
		{"正常时全部失读回出厂阈值", func(f *fx) string {
			f.sync(1)
			f.step()
			f.lose()
			f.step()
			a := f.l.TJState + "/" + f.dtj()
			f.write("z/cpu/temp", "60000\n")
			f.write("z/gpu/temp", "55000\n")
			f.step()
			return s("%s %s/%s", a, f.l.TJState, f.dtj())
		}, "fault/95000 armed/105000"},
		// 37
		{"非数字读数视为失读", func(f *fx) string {
			f.sync(1)
			f.step()
			f.write("z/cpu/temp", "bad\n")
			f.write("z/gpu/temp", "\n")
			f.step()
			return f.l.TJState + "/" + f.dtj()
		}, "fault/95000"},
		// 38
		{"部分失读仍按有效读数触发", func(f *fx) string {
			f.sync(1)
			f.step()
			f.rm("z/gpu/temp")
			f.write("z/cpu/temp", "108000\n")
			f.steps(3)
			return f.l.TJState + "/" + f.dtj()
		}, "guard/95000"},
		// 39
		{"失读叠加电池保险丝", func(f *fx) string {
			f.sync(1)
			f.step()
			f.lose()
			f.in.Tripped, f.in.TripSrc = true, "batt"
			f.step()
			return f.l.TJState + "/" + f.dtj()
		}, "fuse/95000"},
	})
}

func TestLayerRevertFailure(t *testing.T) {
	runCases(t, []lcase{
		// 40
		{"撤下失败不报关闭并回出厂阈值", func(f *fx) string {
			f.sync(1)
			f.step()
			f.failRm(f.p("dst") + "/")
			f.sync(0)
			f.step()
			return s("L=%s S=%s dtj=%s n=%d man=%s", f.l.State, f.l.TJState, f.dtj(), f.n(), f.manY())
		}, "L=error:revert S=off dtj=95000 n=2 man=y"},
		// 41
		{"撤下失败后恢复可重试成功", func(f *fx) string {
			f.sync(1)
			f.step()
			f.failRm(f.p("dst") + "/")
			f.sync(0)
			a := f.l.State
			f.l.fs = nil
			f.sync(0)
			return s("%s L=%s n=%d man=%s", a, f.l.State, f.n(), f.manYN())
		}, "error:revert L=off n=0 man=n"},
		// 42
		{"部分删除失败同样报错", func(f *fx) string {
			f.sync(1)
			f.step()
			f.failRm(f.p("dst/thermal-normal.conf"))
			f.sync(0)
			return s("L=%s dtj=%s n=%d", f.l.State, f.dtj(), f.n())
		}, "L=error:revert dtj=95000 n=1"},
		// 43
		{"期望载荷清单缺失先撤下", func(f *fx) string {
			f.sync(1, "nogpu")
			f.step()
			f.rm("mod/thermal-nogpu/manifest.txt")
			f.sync(1, "nogpu")
			return s("L=%s dtj=%s n=%d", f.l.State, f.dtj(), f.n())
		}, "L=skip:no_payload dtj=95000 n=0"},
		// 44
		{"只丢备份清单仍可撤下", func(f *fx) string {
			f.sync(1)
			f.rm("data/layer.manifest")
			f.sync(0)
			return s("L=%s n=%d", f.l.State, f.n())
		}, "L=off n=0"},
		// 45：shell 原用例只执行 cleanup 里的 dyntj_write 分支；这里调用完整的 ExitCleanup
		{"退出清理在撤下失败时也回出厂阈值", func(f *fx) string {
			f.sync(1)
			f.step()
			f.failRm(f.p("dst") + "/")
			f.sync(0)
			f.write("tm/dynamic_tj", "105000\n")
			f.l.ExitCleanup()
			return "dtj=" + f.dtj()
		}, "dtj=95000"},
	})
}

func TestLayerPayloadChange(t *testing.T) {
	runCases(t, []lcase{
		// 46
		{"部分载荷哈希变化后重新接管", func(f *fx) string {
			f.sync(1)
			f.newpay("thermal-normal.conf")
			f.sync(1)
			return s("L=%s normal=%s n=%d", f.l.State, f.cat("dst/thermal-normal.conf"), f.n())
		}, "L=active normal=v2-thermal-normal.conf n=2"},
		// 47
		{"全部载荷哈希变化后重新接管", func(f *fx) string {
			f.sync(1)
			f.newpay("thermal-normal.conf", "thermal-camera.conf")
			f.sync(1)
			return s("L=%s camera=%s", f.l.State, f.cat("dst/thermal-camera.conf"))
		}, "L=active camera=v2-thermal-camera.conf"},
		// 48
		{"载荷变化后关闭撤下旧文件", func(f *fx) string {
			f.sync(1)
			f.write("tm/dynamic_tj", "105000\n")
			f.newpay("thermal-normal.conf", "thermal-camera.conf")
			f.sync(0)
			return s("L=%s n=%d dtj=%s", f.l.State, f.n(), f.dtj())
		}, "L=off n=0 dtj=95000"},
		// 49
		{"新守护接管旧载荷文件", func(f *fx) string {
			f.sync(1)
			f.newpay("thermal-normal.conf")
			f.l.State, f.l.Set = "off", ""
			f.sync(1)
			return s("L=%s normal=%s", f.l.State, f.cat("dst/thermal-normal.conf"))
		}, "L=active normal=v2-thermal-normal.conf"},
		// 50
		{"接管后备份清单不再保留旧哈希", func(f *fx) string {
			f.sync(1)
			old := shaOf(f.p("dst/thermal-normal.conf"))
			f.newpay("thermal-normal.conf")
			f.sync(1)
			return s("old_in_man=%d", strings.Count(f.cat("data/layer.manifest"), old))
		}, "old_in_man=0"},
		// 51
		{"载荷变化后他人文件仍保护", func(f *fx) string {
			f.sync(1)
			f.newpay("thermal-normal.conf")
			f.write("dst/extra.conf", "theirs\n")
			f.sync(1)
			return s("L=%s extra=%s", f.l.State, f.cat("dst/extra.conf"))
		}, "L=skip:foreign_config extra=theirs"},
	})
}

func TestLayerRecord(t *testing.T) {
	recFail := func(f *fx) { f.mkdir("data/layer.manifest.tmp") }
	recOK := func(f *fx) { f.rm("data/layer.manifest.tmp") }
	runCases(t, []lcase{
		// 52
		{"清单写不进不接管", func(f *fx) string {
			recFail(f)
			f.sync(1)
			f.step()
			return s("L=%s n=%d dtj=%s S=%s", f.l.State, f.n(), f.dtj(), f.l.TJState)
		}, "L=skip:record_failed n=0 dtj=95000 S=off"},
		// 53
		{"清单恢复后接管", func(f *fx) string {
			recFail(f)
			f.sync(1)
			recOK(f)
			f.sync(1)
			f.step()
			return s("L=%s n=%d dtj=%s man=%s", f.l.State, f.n(), f.dtj(), f.manY())
		}, "L=active n=2 dtj=105000 man=y"},
		// 54
		{"接管后更新清单失败撤下", func(f *fx) string {
			f.sync(1)
			f.step()
			recFail(f)
			f.sync(1, "nogpu")
			return s("L=%s n=%d dtj=%s", f.l.State, f.n(), f.dtj())
		}, "L=skip:record_failed n=0 dtj=95000"},
		// 55
		{"丢失全部清单时关闭仍回出厂阈值", func(f *fx) string {
			f.sync(1)
			f.step()
			f.rm("data/layer.manifest")
			f.rmrf("mod")
			f.sync(0)
			return s("L=%s dtj=%s", f.l.State, f.dtj())
		}, "L=off dtj=95000"},
		// 56
		{"未接管时关闭不动阈值", func(f *fx) string {
			f.write("tm/dynamic_tj", "1095095\n")
			f.sync(0)
			return s("L=%s dtj=%s", f.l.State, f.dtj())
		}, "L=off dtj=1095095"},
		// 57
		{"清单路径是目录不接管", func(f *fx) string {
			f.mkdir("data/layer.manifest")
			f.sync(1)
			f.step()
			nested := len(mustReadDir(f.p("data/layer.manifest")))
			return s("L=%s n=%d dtj=%s nested=%d", f.l.State, f.n(), f.dtj(), nested)
		}, "L=skip:record_failed n=0 dtj=95000 nested=0"},
	})
}
