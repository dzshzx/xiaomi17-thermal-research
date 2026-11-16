package webuivd

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// Usage is the command help.
const Usage = `webui-vd：后台虚拟屏，在手机上建一块看不见的屏，把模块页面另开一份到上面，供 webui-agent 操作与取图。

在手机的 Debian 里运行（经 sudo nsenter 到 Android 一侧，需要免密 sudo），在仓库的 checkout 里执行。

命令：
    build              编译 scripts/vdisplay/VdHold.java 并转成 dex（需要 javac 与 java；第一次会从 Google Maven 下载 D8，按固定哈希校验）
    start [--module ID] [--max-seconds N] [--no-bars]
                       建虚拟屏（尺寸与密度取实体屏的），把管理器里已打开过的模块页面另开一份到上面。
                       默认让系统在这块屏上也画状态栏（页面读到的顶部安全区与实体屏相同）；--no-bars 不画
    status             虚拟屏是否在、上面最前的页面是什么
    shot 文件.png      取虚拟屏的最近一帧（真实像素）。操作后等约 1 秒再取，否则可能截到过渡动画
    tap X Y [--px]     在虚拟屏上点一下。坐标默认是页面的 CSS 像素，--px 表示设备像素
    key 键码           在虚拟屏上发按键（4 = 返回）
    stop               关掉虚拟屏上的页面，释放虚拟屏，核对没有留下东西

之后照常用 ` + "`webui-agent --endpoint webview ...`" + `：同一页面开了两份时它取正在显示的那一份。

副作用：在 /data/local/tmp/eta/vd 放 dex、命令管道与日志；启动一个 system 身份的常驻进程（stop 或到时自动退出）；
在管理器进程里多开一个页面实例（stop 时关掉）。不改模块、不改配置。
带状态栏时系统还会在这块屏上放一份桌面与壁纸（随虚拟屏一起消失）；状态栏图标是浅色的、底部手势条不占位（底部安全区读数为 0），这两点与实体屏不同。
到时自动退出只在页面已经关掉的情况下试过；页面还开着时到点，那个任务按系统的规则会被挪到主屏，可能出现在用户面前，所以用完要 stop。`

const (
	r8Version   = "9.5.32"
	r8SHA256    = "7c7b67be3069d395cdfbdea4799ffd04d75d81ccecf3d01a78df37b1f5843298"
	r8URL       = "https://dl.google.com/android/maven2/com/android/tools/r8/" + r8Version + "/r8-" + r8Version + ".jar"
	work        = "/data/local/tmp/eta/vd"
	displayName = "xtc-webui-accept"
	module      = "xiaomi17_charge_thermal"
	// DisplayManager.VIRTUAL_DISPLAY_FLAG_SHOULD_SHOW_SYSTEM_DECORATIONS: the
	// system also draws the status bar and gesture bar on this display.
	flagSystemDecorations = 1 << 9
)

// vdError is a failure the command reports in one line.
type vdError struct{ msg string }

func (e vdError) Error() string { return e.msg }

func vdErr(msg string) error { return vdError{msg} }

// paths are the build locations inside the repository checkout.
type paths struct{ src, build, dex string }

// repoPaths finds scripts/vdisplay/VdHold.java above the working directory.
func repoPaths() (paths, error) {
	src, err := cli.FindUp(filepath.Join("scripts", "vdisplay", "VdHold.java"))
	if err != nil {
		return paths{}, err
	}
	build := filepath.Join(filepath.Dir(src), "build")
	return paths{src, build, filepath.Join(build, "vdhold.dex")}, nil
}

// ==================== Android side ====================

// direct reports running in Android's root shell rather than in Debian.
func direct() bool {
	_, err := os.Stat("/system/bin/app_process")
	return err == nil && os.Geteuid() == 0
}

func lastRunes(s string, n int) string {
	r := []rune(s)
	return string(r[max(0, len(r)-n):])
}

func firstRunes(s string, n int) string {
	r := []rune(s)
	return string(r[:min(n, len(r))])
}

// android runs one sh command as root on the Android side and returns its
// standard output.
func android(cmd string, check bool) (string, error) {
	full := "export PATH=/system/bin:$PATH; " + cmd
	argv := []string{"sudo", "nsenter", "-t", "1", "-m", "--", "/system/bin/sh", "-c", full}
	if direct() {
		argv = []string{"/system/bin/sh", "-c", full}
	}
	c := exec.Command(argv[0], argv[1:]...)
	var stderr strings.Builder
	c.Stderr = &stderr
	out, err := c.Output()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return "", err
	}
	if check && err != nil {
		return "", vdErr("Android 一侧的命令失败（" + strconv.Itoa(exit.ExitCode()) + "）：" + firstRunes(mask(cmd), 120) + "\n" + lastRunes(strings.ToValidUTF8(stderr.String(), "�"), 400))
	}
	return string(out), nil
}

func mustAndroid(cmd string) (string, error) { return android(cmd, true) }

func quiet(cmd string) string {
	out, _ := android(cmd, false)
	return strings.ToValidUTF8(out, "�")
}

// seenFromAndroid is the path of a local file as the Android side sees it:
// Debian and Android share process ids, so it is visible under
// /proc/<this process>/root.
func seenFromAndroid(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil || direct() {
		return abs, err
	}
	return "/proc/" + strconv.Itoa(os.Getpid()) + "/root" + abs, nil
}

func displayID() (int, bool) {
	return parseDisplayID(quiet("cmd display get-displays 2>/dev/null"), displayName)
}

func logText() string { return quiet("cat " + work + "/log 2>/dev/null") }

var vdErrRE = regexp.MustCompile(`(?m)^VD_ERR:(.*)$`)

// waitLog waits for a line matching pattern in the log after byte start;
// VD_ERR fails at once.
func waitLog(pattern string, timeout time.Duration, start int) ([]string, error) {
	re := regexp.MustCompile("(?m)" + pattern)
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		text := logText()
		text = text[min(start, len(text)):]
		if e := vdErrRE.FindStringSubmatch(text); e != nil {
			return nil, vdErr("虚拟屏程序报错：" + e[1])
		}
		if m := re.FindStringSubmatch(text); m != nil {
			return m, nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return nil, vdErr("等了 " + strconv.Itoa(int(timeout.Seconds())) + " 秒没有等到 " + pattern + "；日志末尾：" + lastRunes(logText(), 300))
}

// ==================== commands ====================

func fetchR8(stdout io.Writer) (string, error) {
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		cache = filepath.Join(home, ".cache")
	}
	cache = filepath.Join(cache, "xtc-webui-vd")
	jar := filepath.Join(cache, "r8-"+r8Version+".jar")
	if _, err := os.Stat(jar); err != nil {
		if err := download(stdout, cache, jar); err != nil {
			return "", err
		}
	}
	b, err := os.ReadFile(jar)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	if digest := hex.EncodeToString(sum[:]); digest != r8SHA256 {
		return "", vdErr("D8 的哈希不对（" + digest + "），删掉 " + jar + " 后重试")
	}
	return jar, nil
}

func download(stdout io.Writer, cache, jar string) error {
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "下载 D8："+r8URL)
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Get(r8URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return vdErr("下载 D8 失败：" + resp.Status)
	}
	f, err := os.Create(jar + ".part")
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(jar+".part", jar)
}

func run(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

func cmdBuild(_ []string, stdout io.Writer) error {
	p, err := repoPaths()
	if err != nil {
		return err
	}
	for _, tool := range []string{"javac", "java"} {
		if _, err := exec.LookPath(tool); err != nil {
			return vdErr("需要 " + tool + "（JDK）")
		}
	}
	jar, err := fetchR8(stdout)
	if err != nil {
		return err
	}
	classes := filepath.Join(p.build, "classes")
	os.RemoveAll(p.build)
	if err := os.MkdirAll(classes, 0o755); err != nil {
		return err
	}
	if err := run("javac", "--release", "11", "-Xlint:-options", "-d", classes, p.src); err != nil {
		return err
	}
	entries, err := os.ReadDir(classes)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".class") {
			names = append(names, filepath.Join(classes, e.Name()))
		}
	}
	sort.Strings(names)
	if err := run("java", append([]string{"-cp", jar, "com.android.tools.r8.D8", "--min-api", "34", "--output", p.build}, names...)...); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(p.build, "classes.dex"), p.dex); err != nil {
		return err
	}
	fi, err := os.Stat(p.dex)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, "已构建 "+p.dex+"（"+strconv.FormatInt(fi.Size(), 10)+" 字节）")
	return nil
}

func ensureBuilt(stdout io.Writer) (paths, error) {
	p, err := repoPaths()
	if err != nil {
		return p, err
	}
	dex, err1 := os.Stat(p.dex)
	src, err2 := os.Stat(p.src)
	if err2 != nil {
		return p, err2
	}
	if err1 != nil || dex.ModTime().Before(src.ModTime()) {
		return p, cmdBuild(nil, stdout)
	}
	return p, nil
}

func activities() (string, error) { return mustAndroid("dumpsys activity activities 2>/dev/null") }

func openPage(did int, mod string, stdout io.Writer) (string, error) {
	acts, err := activities()
	if err != nil {
		return "", err
	}
	comp, data, ok := parseWebUIIntent(acts, mod)
	if !ok {
		return "", vdErr("管理器里没有打开过模块 " + mod + " 的页面：先在管理器里打开一次（之后可以退到后台），再运行 start")
	}
	mainTop := topActivity(acts, 0)
	// NEW_TASK | MULTIPLE_TASK | NEW_DOCUMENT: a task of its own, without pulling the main display's copy over
	if _, err := mustAndroid("am start --user 0 --display " + strconv.Itoa(did) + " -n '" + comp + "' -d '" + data + "' -f 0x18080000 >/dev/null 2>&1"); err != nil {
		return "", err
	}
	end := time.Now().Add(10 * time.Second)
	for time.Now().Before(end) {
		if acts, err = activities(); err != nil {
			return "", err
		}
		if topActivity(acts, did) == comp {
			if now := topActivity(acts, 0); now != mainTop {
				fmt.Fprintln(stdout, "注意：主屏最前的页面变了（"+mainTop+" → "+now+"），可能是用户自己切换的")
			}
			return comp, nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "", vdErr("模块页面没有出现在虚拟屏上")
}

// waitSettled waits until the page's window fills the virtual display and
// holds (read twice in a row): with the status bar the page zooms in from
// the launcher, and taps during the entry land off target.
func waitSettled(did int, comp string, width, height int) error {
	full := Frame{0, 0, width, height}
	hits := 0
	end := time.Now().Add(10 * time.Second)
	for time.Now().Before(end) {
		out, err := mustAndroid("dumpsys input 2>/dev/null")
		if err != nil {
			return err
		}
		if f, ok := windowFrame(out, did, comp); ok && f == full {
			hits++
		} else {
			hits = 0
		}
		if hits >= 2 {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return vdErr("页面的窗口 10 秒内没有铺满虚拟屏")
}

type startOptions struct {
	module     string
	maxSeconds int
	extra      int
}

func parseStart(args []string) (startOptions, error) {
	o := startOptions{module, 1800, flagSystemDecorations}
	for len(args) > 0 {
		flag := args[0]
		args = args[1:]
		switch {
		case flag == "--module" && len(args) > 0:
			o.module, args = args[0], args[1:]
		case flag == "--max-seconds" && len(args) > 0:
			n, err := pycompat.ParseInt(args[0])
			if err != nil {
				return o, err
			}
			o.maxSeconds, args = int(n), args[1:]
		case flag == "--no-bars":
			o.extra = 0
		default:
			return o, vdErr("不认识的参数：" + flag)
		}
	}
	return o, nil
}

func screen() (int, int, int, error) {
	size, err := mustAndroid("wm size")
	if err != nil {
		return 0, 0, 0, err
	}
	density, err := mustAndroid("wm density")
	if err != nil {
		return 0, 0, 0, err
	}
	return parseSizeDensity(size, density)
}

func launch(p paths, o startOptions, width, height, dpi int) error {
	pidOut, err := mustAndroid("pidof system_server")
	if err != nil {
		return err
	}
	pids := strings.Fields(pidOut)
	if len(pids) == 0 {
		return vdErr("找不到 system_server")
	}
	env, err := mustAndroid("cat /proc/" + pids[0] + "/environ")
	if err != nil {
		return err
	}
	exports := parseEnviron(env)
	if !strings.Contains(exports, "BOOTCLASSPATH") {
		return vdErr("从 system_server 的环境里读不到 BOOTCLASSPATH")
	}
	dex, err := seenFromAndroid(p.dex)
	if err != nil {
		return err
	}
	// out belongs to system: the program writes screenshots there after dropping to system
	if _, err := mustAndroid("mkdir -p " + work + "/out && chmod 755 " + work + " && chown 1000:1000 " + work + "/out && chmod 700 " + work + "/out && " +
		"cp " + dex + " " + work + "/vdhold.dex && chmod 644 " + work + "/vdhold.dex && " +
		"cd " + work + " && rm -f ctl log out/*.png && mkfifo ctl && chmod 600 ctl && : > log"); err != nil {
		return err
	}
	// The command pipe is opened read-write: without another writer it never reads end of file, so the program keeps waiting for commands
	runner := "cd " + work + " && exec 3<>ctl && " + exports + " && export CLASSPATH=" + work + "/vdhold.dex && exec app_process / VdHold " +
		strconv.Itoa(width) + " " + strconv.Itoa(height) + " " + strconv.Itoa(dpi) + " " + strconv.Itoa(o.maxSeconds) + " " + strconv.Itoa(o.extra) + " <&3 >>log 2>&1"
	_, err = mustAndroid(`nohup sh -c "` + strings.ReplaceAll(runner, `"`, `\"`) + `" >/dev/null 2>&1 &`)
	return err
}

func cmdStart(args []string, stdout io.Writer) error {
	o, err := parseStart(args)
	if err != nil {
		return err
	}
	if _, ok := displayID(); ok {
		return vdErr("虚拟屏已经在了（status 查看，stop 关闭）")
	}
	p, err := ensureBuilt(stdout)
	if err != nil {
		return err
	}
	width, height, dpi, err := screen()
	if err != nil {
		return err
	}
	if err := launch(p, o, width, height, dpi); err != nil {
		return err
	}
	m, err := waitLog(`^VD_READY:(\d+)$`, 20*time.Second, 0)
	if err != nil {
		return err
	}
	did, _ := strconv.Atoi(m[1])
	comp, err := openPage(did, o.module, stdout)
	if err == nil {
		err = waitSettled(did, comp, width, height)
	}
	if err != nil {
		if rerr := release(); rerr != nil {
			fmt.Fprintln(os.Stderr, "webui-vd: "+rerr.Error())
		}
		return err
	}
	// Remember the opened page: stop only backs out of it (with the status bar the system also puts a launcher on this display, which goes with it)
	if _, err := mustAndroid("echo '" + comp + "' > " + work + "/page"); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "虚拟屏 "+strconv.Itoa(did)+"（"+strconv.Itoa(width)+"×"+strconv.Itoa(height)+"，密度 "+strconv.Itoa(dpi)+"），页面 "+comp+" 已打开；最长保留 "+strconv.Itoa(o.maxSeconds)+" 秒")
	return nil
}

func cmdStatus(_ []string, stdout io.Writer) error {
	did, ok := displayID()
	if !ok {
		fmt.Fprintln(stdout, "虚拟屏不在")
		return nil
	}
	acts, err := activities()
	if err != nil {
		return err
	}
	top := topActivity(acts, did)
	if top == "" {
		top = "无"
	}
	fmt.Fprintln(stdout, "虚拟屏 "+strconv.Itoa(did)+"，最前的页面："+top)
	return nil
}

func needDisplay() (int, error) {
	did, ok := displayID()
	if !ok {
		return 0, vdErr("虚拟屏不在：先运行 start")
	}
	return did, nil
}

func cmdShot(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return vdErr("用法：shot 文件.png")
	}
	if _, err := needDisplay(); err != nil {
		return err
	}
	start := len(logText())
	if _, err := mustAndroid("echo 'shot " + work + "/out/shot.png' > " + work + "/ctl"); err != nil {
		return err
	}
	if _, err := waitLog(`^VD_SHOT:`, 10*time.Second, start); err != nil {
		return err
	}
	data, err := mustAndroid("cat " + work + "/out/shot.png")
	if err != nil {
		return err
	}
	if err := os.WriteFile(args[0], []byte(data), 0o644); err != nil {
		return err
	}
	if _, err := mustAndroid("rm -f " + work + "/out/shot.png"); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "已取图 "+args[0]+"（"+strconv.Itoa(len(data))+" 字节）")
	return nil
}

func cmdTap(args []string, stdout io.Writer) error {
	px := false
	var nums []string
	for _, a := range args {
		if a == "--px" {
			px = true
		} else {
			nums = append(nums, a)
		}
	}
	if len(nums) != 2 {
		return vdErr("用法：tap X Y [--px]")
	}
	did, err := needDisplay()
	if err != nil {
		return err
	}
	scale := 1.0
	if !px {
		_, _, dpi, err := screen()
		if err != nil {
			return err
		}
		scale = float64(dpi) / 160
	}
	var xy [2]int
	for i, n := range nums {
		f, err := pycompat.ParseFloat(n)
		if err != nil {
			return err
		}
		xy[i] = int(math.RoundToEven(f * scale))
	}
	if _, err := mustAndroid("input -d " + strconv.Itoa(did) + " tap " + strconv.Itoa(xy[0]) + " " + strconv.Itoa(xy[1])); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "已点 "+strconv.Itoa(xy[0])+","+strconv.Itoa(xy[1])+"（设备像素）")
	return nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func cmdKey(args []string, stdout io.Writer) error {
	if len(args) != 1 || !isDigits(args[0]) {
		return vdErr("用法：key 键码（数字）")
	}
	did, err := needDisplay()
	if err != nil {
		return err
	}
	if _, err := mustAndroid("input -d " + strconv.Itoa(did) + " keyevent " + args[0]); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "已按键 "+args[0])
	return nil
}

// release makes the program free the virtual display and exit, and clears
// the command pipe; when the program is gone it only cleans up.
func release() error {
	start := len(logText())
	// The display exists = the program is alive and reads the pipe; writing to
	// the pipe without a reader would block, so it is not written then.
	if _, ok := displayID(); ok {
		if _, err := mustAndroid("echo release > " + work + "/ctl"); err != nil {
			return err
		}
		if _, err := waitLog(`^VD_RELEASED$`, 10*time.Second, start); err != nil {
			return err
		}
	}
	quiet("rm -f " + work + "/ctl " + work + "/page " + work + "/out/*.png")
	return nil
}

// backOutPage backs the module page out of the virtual display: left there,
// releasing the display would move its task to the main display.
func backOutPage(did int, stdout io.Writer) error {
	page := pycompat.Strip(quiet("cat " + work + "/page 2>/dev/null"))
	for range 4 {
		acts, err := activities()
		if err != nil {
			return err
		}
		top := topActivity(acts, did)
		if top == "" || (page != "" && top != page) {
			return nil
		}
		if _, err := mustAndroid("input -d " + strconv.Itoa(did) + " keyevent 4"); err != nil {
			return err
		}
		time.Sleep(time.Second)
	}
	fmt.Fprintln(stdout, "注意：虚拟屏上还有页面没关掉，释放后它会出现在主屏的最近任务里")
	return nil
}

func cmdStop(_ []string, stdout io.Writer) error {
	did, had := displayID()
	if had {
		if err := backOutPage(did, stdout); err != nil {
			return err
		}
	}
	if err := release(); err != nil {
		return err
	}
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		if _, ok := displayID(); !ok {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if _, ok := displayID(); ok {
		return vdErr("虚拟屏还在：" + lastRunes(logText(), 300))
	}
	if had {
		fmt.Fprintln(stdout, "虚拟屏已释放")
	} else {
		fmt.Fprintln(stdout, "虚拟屏本来就不在，已清理")
	}
	return nil
}

var commands = map[string]func([]string, io.Writer) error{
	"build": cmdBuild, "start": cmdStart, "status": cmdStatus, "shot": cmdShot, "tap": cmdTap, "key": cmdKey, "stop": cmdStop,
}

// Run runs one webui-vd command.
func Run(args []string, stdout io.Writer) error {
	if len(args) == 0 || commands[args[0]] == nil {
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
			return cli.Help(Usage)
		}
		return fmt.Errorf("%w\n%s", cli.ErrUsage, Usage)
	}
	return commands[args[0]](args[1:], stdout)
}
