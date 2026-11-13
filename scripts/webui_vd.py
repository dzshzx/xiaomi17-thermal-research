#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""后台虚拟屏：在手机上建一块看不见的屏，把模块页面另开一份到上面，供 webui_agent.py 操作与取图。

为什么需要它：模块页面退到后台后 WebView 被系统暂停，webui_agent.py 连不上；让用户一直把页面留在前台又占着手机。
做法照 Eta（github.com/Mangi-11/Eta）的虚拟屏：特权进程建一块受信任、自带焦点、不抢主屏焦点、不弹输入法的虚拟屏
（scripts/vdisplay/VdHold.java），页面在这块屏上是「正在显示」的，主屏上照常用别的应用。

在手机的 Debian 里运行（经 sudo nsenter 到 Android 一侧，需要免密 sudo）。直接在 Android 的 root shell 里运行的分支写了但没有实际跑过。

命令：
    build              编译 VdHold.java 并转成 dex（需要 javac 与 java；第一次会从 Google Maven 下载 D8，按固定哈希校验）
    start [--module ID] [--max-seconds N] [--no-bars]
                       建虚拟屏（尺寸与密度取实体屏的），把管理器里已打开过的模块页面另开一份到上面。
                       默认让系统在这块屏上也画状态栏（页面读到的顶部安全区与实体屏相同）；--no-bars 不画
    status             虚拟屏是否在、上面最前的页面是什么
    shot 文件.png      取虚拟屏的最近一帧（真实像素）。操作后等约 1 秒再取，否则可能截到过渡动画
    tap X Y [--px]     在虚拟屏上点一下。坐标默认是页面的 CSS 像素，--px 表示设备像素
    key 键码           在虚拟屏上发按键（4 = 返回）
    stop               关掉虚拟屏上的页面，释放虚拟屏，核对没有留下东西

之后照常用 `webui_agent.py --endpoint webview ...`：同一页面开了两份时它取正在显示的那一份。

副作用：在 /data/local/tmp/eta/vd 放 dex、命令管道与日志；启动一个 system 身份的常驻进程（stop 或到时自动退出）；
在管理器进程里多开一个页面实例（stop 时关掉）。不改模块、不改配置。
带状态栏时系统还会在这块屏上放一份桌面与壁纸（随虚拟屏一起消失）；状态栏图标是浅色的、底部手势条不占位（底部安全区读数为 0），这两点与实体屏不同。
到时自动退出只在页面已经关掉的情况下试过；页面还开着时到点，那个任务按系统的规则会被挪到主屏，可能出现在用户面前，所以用完要 stop。
"""
import hashlib
import os
import re
import shutil
import subprocess
import sys
import time
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
SRC = os.path.join(HERE, 'vdisplay', 'VdHold.java')
BUILD = os.path.join(HERE, 'vdisplay', 'build')
DEX = os.path.join(BUILD, 'vdhold.dex')
R8_VERSION = '9.5.32'
R8_SHA256 = '7c7b67be3069d395cdfbdea4799ffd04d75d81ccecf3d01a78df37b1f5843298'
R8_URL = 'https://dl.google.com/android/maven2/com/android/tools/r8/' + R8_VERSION + '/r8-' + R8_VERSION + '.jar'
WORK = '/data/local/tmp/eta/vd'
DISPLAY_NAME = 'xtc-webui-accept'
MODULE = 'xiaomi17_charge_thermal'
# DisplayManager.VIRTUAL_DISPLAY_FLAG_SHOULD_SHOW_SYSTEM_DECORATIONS：让系统在这块屏上也画状态栏与手势条
FLAG_SYSTEM_DECORATIONS = 1 << 9
# app_process 需要的环境变量：Debian 进来的 shell 里没有，从 system_server 的环境里抄
ENV_KEYS = ('ANDROID_ROOT', 'ANDROID_DATA', 'ANDROID_ART_ROOT', 'ANDROID_I18N_ROOT', 'ANDROID_TZDATA_ROOT', 'ANDROID_STORAGE',
            'ANDROID_ASSETS', 'BOOTCLASSPATH', 'DEX2OATBOOTCLASSPATH', 'SYSTEMSERVERCLASSPATH', 'STANDALONE_SYSTEMSERVER_JARS')


class VdError(Exception):
    pass


# ==================== 纯函数（scripts/test_webui_vd.py 覆盖） ====================
def parse_display_id(text, name=DISPLAY_NAME):
    """`cmd display get-displays` 的输出里找名字对得上的那块屏，返回编号；没有返回 None。"""
    m = re.search(r'Display id (\d+): DisplayInfo\{"' + re.escape(name) + '"', text)
    return int(m.group(1)) if m else None


def parse_webui_intent(text, module):
    """`dumpsys activity activities` 里管理器打开模块页面用的那条 Intent：返回 (组件名, 数据网址)，没有返回 None。

    组件名被管理器混淆过、网址里带令牌，两者都不能写死，只能从已经打开的页面上抄。
    """
    m = re.search(r'Intent \{[^}]*dat=(ksu://webui\?id=' + re.escape(module) + r'[^ }]*)[^}]*cmp=([^ }]+)', text)
    return (m.group(2), m.group(1)) if m else None


def parse_environ(raw, keys=ENV_KEYS):
    """/proc/<pid>/environ 的内容（\\0 分隔）里挑出 app_process 需要的几项，拼成 sh 的 export 语句。"""
    out = []
    for item in raw.split('\0'):
        key, sep, value = item.partition('=')
        if sep and key in keys and "'" not in value:
            out.append("export " + key + "='" + value + "'")
    return '; '.join(out)


def parse_size_density(size_text, density_text):
    """`wm size` 与 `wm density` 的输出里取实体屏的宽、高、密度（忽略 Override 行）。"""
    s = re.search(r'Physical size: (\d+)x(\d+)', size_text)
    d = re.search(r'Physical density: (\d+)', density_text)
    if not s or not d:
        raise VdError('读不到实体屏的尺寸或密度')
    return int(s.group(1)), int(s.group(2)), int(d.group(1))


def top_activity(text, display_id):
    """`dumpsys activity activities` 里某块屏最前的页面（组件名）；这块屏上没有页面返回空串。"""
    block = re.search(r'^Display #' + str(display_id) + r' .*?(?=^Display #|\Z)', text, re.DOTALL | re.MULTILINE)
    if not block:
        return ''
    m = re.search(r'topResumedActivity=ActivityRecord\{\S+ \S+ (\S+)', block.group(0))
    return m.group(1) if m else ''


def window_frame(text, display_id, comp):
    """`dumpsys input` 里某块屏上某个页面的窗口接收触摸的区域 (左, 上, 右, 下)；窗口不在或还不可见返回 None。

    页面进场动画期间这个区域跟着缩放，这时点下去落不到页面的对应位置上。
    """
    pkg, _, name = comp.partition('/')
    full = pkg + '/' + (pkg + name if name.startswith('.') else name)
    m = re.search(r'name=\S+ ' + re.escape(full) + r', id=\d+, displayId=' + str(display_id) + r', inputConfig=([^,]*),.*?frame=\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]', text)
    if not m or 'NOT_VISIBLE' in m.group(1):
        return None
    return tuple(int(v) for v in m.group(2, 3, 4, 5))


def mask(text):
    return re.sub(r'token=[0-9A-Za-z]+', 'token=…', text)


# ==================== Android 一侧 ====================
def direct():
    """已经在 Android 的 root shell 里（而不是 Debian 里）。"""
    return os.path.exists('/system/bin/app_process') and os.geteuid() == 0


def android(cmd, check=True, binary=False):
    """以 root 在 Android 一侧执行一条 sh 命令，返回标准输出。"""
    full = 'export PATH=/system/bin:$PATH; ' + cmd
    argv = ['/system/bin/sh', '-c', full] if direct() else ['sudo', 'nsenter', '-t', '1', '-m', '--', '/system/bin/sh', '-c', full]
    r = subprocess.run(argv, capture_output=True, check=False)
    if check and r.returncode != 0:
        raise VdError('Android 一侧的命令失败（' + str(r.returncode) + '）：' + mask(cmd)[:120] + '\n' + r.stderr.decode(errors='replace')[-400:])
    return r.stdout if binary else r.stdout.decode(errors='replace')


def seen_from_android(path):
    """本机文件在 Android 一侧的路径：Debian 与 Android 共用进程号，经 /proc/<本进程>/root 看过去。"""
    path = os.path.abspath(path)
    return path if direct() else '/proc/' + str(os.getpid()) + '/root' + path


def display_id():
    return parse_display_id(android('cmd display get-displays 2>/dev/null', check=False))


def log_text():
    return android('cat ' + WORK + '/log 2>/dev/null', check=False)


def wait_log(pattern, timeout, start=0):
    """等日志里（start 之后的部分）出现一行匹配 pattern，返回匹配；VD_ERR 立即报错。"""
    end = time.time() + timeout
    while time.time() < end:
        text = log_text()[start:]
        err = re.search(r'^VD_ERR:(.*)$', text, re.MULTILINE)
        if err:
            raise VdError('虚拟屏程序报错：' + err.group(1))
        m = re.search(pattern, text, re.MULTILINE)
        if m:
            return m
        time.sleep(0.3)
    raise VdError('等了 ' + str(timeout) + ' 秒没有等到 ' + pattern + '；日志末尾：' + log_text()[-300:])


# ==================== 命令 ====================
def fetch_r8():
    cache = os.path.join(os.environ.get('XDG_CACHE_HOME') or os.path.expanduser('~/.cache'), 'xtc-webui-vd')
    jar = os.path.join(cache, 'r8-' + R8_VERSION + '.jar')
    if not os.path.exists(jar):
        os.makedirs(cache, exist_ok=True)
        print('下载 D8：' + R8_URL)
        with urllib.request.urlopen(R8_URL, timeout=120) as resp, open(jar + '.part', 'wb') as out:
            shutil.copyfileobj(resp, out)
        os.replace(jar + '.part', jar)
    with open(jar, 'rb') as f:
        digest = hashlib.sha256(f.read()).hexdigest()
    if digest != R8_SHA256:
        raise VdError('D8 的哈希不对（' + digest + '），删掉 ' + jar + ' 后重试')
    return jar


def cmd_build(_args):
    for tool in ('javac', 'java'):
        if not shutil.which(tool):
            raise VdError('需要 ' + tool + '（JDK）')
    jar = fetch_r8()
    classes = os.path.join(BUILD, 'classes')
    shutil.rmtree(BUILD, ignore_errors=True)
    os.makedirs(classes)
    subprocess.run(['javac', '--release', '11', '-Xlint:-options', '-d', classes, SRC], check=True)
    names = [os.path.join(classes, n) for n in sorted(os.listdir(classes)) if n.endswith('.class')]
    subprocess.run(['java', '-cp', jar, 'com.android.tools.r8.D8', '--min-api', '34', '--output', BUILD, *names], check=True)
    os.replace(os.path.join(BUILD, 'classes.dex'), DEX)
    print('已构建 ' + DEX + '（' + str(os.path.getsize(DEX)) + ' 字节）')


def ensure_built():
    if not os.path.exists(DEX) or os.path.getmtime(DEX) < os.path.getmtime(SRC):
        cmd_build([])


def open_page(did, module):
    acts = android('dumpsys activity activities 2>/dev/null')
    intent = parse_webui_intent(acts, module)
    if not intent:
        raise VdError('管理器里没有打开过模块 ' + module + ' 的页面：先在管理器里打开一次（之后可以退到后台），再运行 start')
    main_top = top_activity(acts, 0)
    comp, data = intent
    # NEW_TASK | MULTIPLE_TASK | NEW_DOCUMENT：另起一个任务，不把主屏上已有的那份拉过来
    android("am start --user 0 --display " + str(did) + " -n '" + comp + "' -d '" + data + "' -f 0x18080000 >/dev/null 2>&1")
    end = time.time() + 10
    while time.time() < end:
        acts = android('dumpsys activity activities 2>/dev/null')
        if top_activity(acts, did) == comp:
            if top_activity(acts, 0) != main_top:
                print('注意：主屏最前的页面变了（' + main_top + ' → ' + top_activity(acts, 0) + '），可能是用户自己切换的')
            return comp
        time.sleep(0.5)
    raise VdError('模块页面没有出现在虚拟屏上')


def wait_settled(did, comp, width, height):
    """等页面的窗口铺满虚拟屏并稳定下来（连续两次读到）：带状态栏时页面是从桌面放大进场的，进场期间的触摸会点偏。"""
    full, hits, end = (0, 0, width, height), 0, time.time() + 10
    while time.time() < end:
        hits = hits + 1 if window_frame(android('dumpsys input 2>/dev/null'), did, comp) == full else 0
        if hits >= 2:
            return
        time.sleep(0.3)
    raise VdError('页面的窗口 10 秒内没有铺满虚拟屏')


def cmd_start(args):
    module, max_seconds, extra = MODULE, 1800, FLAG_SYSTEM_DECORATIONS
    while args:
        flag = args.pop(0)
        if flag == '--module' and args:
            module = args.pop(0)
        elif flag == '--max-seconds' and args:
            max_seconds = int(args.pop(0))
        elif flag == '--no-bars':
            extra = 0
        else:
            raise VdError('不认识的参数：' + flag)
    if display_id() is not None:
        raise VdError('虚拟屏已经在了（status 查看，stop 关闭）')
    ensure_built()
    width, height, dpi = parse_size_density(android('wm size'), android('wm density'))
    pid = android('pidof system_server').split()[0]
    exports = parse_environ(android('cat /proc/' + pid + '/environ'))
    if 'BOOTCLASSPATH' not in exports:
        raise VdError('从 system_server 的环境里读不到 BOOTCLASSPATH')
    # out 目录归 system：程序降到 system 身份后还要往里写截图
    android('mkdir -p ' + WORK + '/out && chmod 755 ' + WORK + ' && chown 1000:1000 ' + WORK + '/out && chmod 700 ' + WORK + '/out && '
            'cp ' + seen_from_android(DEX) + ' ' + WORK + '/vdhold.dex && chmod 644 ' + WORK + '/vdhold.dex && '
            'cd ' + WORK + ' && rm -f ctl log out/*.png && mkfifo ctl && chmod 600 ctl && : > log')
    # 命令管道以读写方式打开：没有别的写入方时也不会读到文件尾，程序一直等命令
    runner = ('cd ' + WORK + ' && exec 3<>ctl && ' + exports + ' && export CLASSPATH=' + WORK + '/vdhold.dex && exec app_process / VdHold '
              + str(width) + ' ' + str(height) + ' ' + str(dpi) + ' ' + str(max_seconds) + ' ' + str(extra) + ' <&3 >>log 2>&1')
    android('nohup sh -c "' + runner.replace('"', '\\"') + '" >/dev/null 2>&1 &')
    did = int(wait_log(r'^VD_READY:(\d+)$', 20).group(1))
    try:
        comp = open_page(did, module)
        wait_settled(did, comp, width, height)
    except VdError:
        release()
        raise
    # 记下打开的是哪个页面：stop 只把它返回掉（带状态栏时这块屏上还有系统放的桌面，那个不用管，随虚拟屏一起消失）
    android("echo '" + comp + "' > " + WORK + '/page')
    print('虚拟屏 ' + str(did) + '（' + str(width) + '×' + str(height) + '，密度 ' + str(dpi) + '），页面 ' + comp + ' 已打开；最长保留 ' + str(max_seconds) + ' 秒')


def cmd_status(_args):
    did = display_id()
    if did is None:
        print('虚拟屏不在')
        return
    top = top_activity(android('dumpsys activity activities 2>/dev/null'), did)
    print('虚拟屏 ' + str(did) + '，最前的页面：' + (top or '无'))


def need_display():
    did = display_id()
    if did is None:
        raise VdError('虚拟屏不在：先运行 start')
    return did


def cmd_shot(args):
    if len(args) != 1:
        raise VdError('用法：shot 文件.png')
    need_display()
    start = len(log_text())
    android("echo 'shot " + WORK + "/out/shot.png' > " + WORK + '/ctl')
    wait_log(r'^VD_SHOT:', 10, start)
    data = android('cat ' + WORK + '/out/shot.png', binary=True)
    with open(args[0], 'wb') as f:
        f.write(data)
    android('rm -f ' + WORK + '/out/shot.png')
    print('已取图 ' + args[0] + '（' + str(len(data)) + ' 字节）')


def cmd_tap(args):
    px = '--px' in args
    nums = [a for a in args if a != '--px']
    if len(nums) != 2:
        raise VdError('用法：tap X Y [--px]')
    did = need_display()
    scale = 1.0 if px else parse_size_density(android('wm size'), android('wm density'))[2] / 160
    x, y = (round(float(n) * scale) for n in nums)
    android('input -d ' + str(did) + ' tap ' + str(x) + ' ' + str(y))
    print('已点 ' + str(x) + ',' + str(y) + '（设备像素）')


def cmd_key(args):
    if len(args) != 1 or not args[0].isdigit():
        raise VdError('用法：key 键码（数字）')
    android('input -d ' + str(need_display()) + ' keyevent ' + args[0])
    print('已按键 ' + args[0])


def release():
    """让程序释放虚拟屏并退出，清掉命令管道；程序已经不在时只清理。"""
    start = len(log_text())
    # 虚拟屏在 = 程序还活着、管道另一头有人读；程序不在时往管道里写会一直卡住，所以不写
    if display_id() is not None:
        android("echo release > " + WORK + '/ctl')
        wait_log(r'^VD_RELEASED$', 10, start)
    android('rm -f ' + WORK + '/ctl ' + WORK + '/page ' + WORK + '/out/*.png', check=False)


def cmd_stop(_args):
    did = display_id()
    if did is not None:
        # 先把虚拟屏上的模块页面返回掉：留着的话，释放虚拟屏时任务会被挪到主屏
        page = android('cat ' + WORK + '/page 2>/dev/null', check=False).strip()
        for _ in range(4):
            top = top_activity(android('dumpsys activity activities 2>/dev/null'), did)
            if not top or (page and top != page):
                break
            android('input -d ' + str(did) + ' keyevent 4')
            time.sleep(1)
        else:
            print('注意：虚拟屏上还有页面没关掉，释放后它会出现在主屏的最近任务里')
    release()
    end = time.time() + 5
    while display_id() is not None and time.time() < end:
        time.sleep(0.3)
    if display_id() is not None:
        raise VdError('虚拟屏还在：' + log_text()[-300:])
    print('虚拟屏已释放' if did is not None else '虚拟屏本来就不在，已清理')


COMMANDS = {'build': cmd_build, 'start': cmd_start, 'status': cmd_status, 'shot': cmd_shot, 'tap': cmd_tap, 'key': cmd_key, 'stop': cmd_stop}


def main(argv):
    if not argv or argv[0] in ('-h', '--help') or argv[0] not in COMMANDS:
        print(__doc__.strip())
        return 0 if argv and argv[0] in ('-h', '--help') else 2
    try:
        COMMANDS[argv[0]](argv[1:])
    except (VdError, subprocess.CalledProcessError, OSError) as e:
        print('webui_vd: ' + str(e), file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv[1:]))
