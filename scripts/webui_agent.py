#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""WebUI 自动化：经 Chrome DevTools 协议读页面的无障碍树，按「角色 + 名字」操作控件、读文字、截图。

给 agent 与验收脚本用。页面的无障碍约定见 docs/module-v2-webui.md「无障碍与自动化」：
能点的都是 button / switch / tab / slider / spinbutton，名字全页不重复；main 的 aria-busy 为 false 表示页面已填好。

连接目标（--endpoint）：
    tcp:127.0.0.1:9222                无头 Chromium（chromium --headless --remote-debugging-port=9222 ...）
    unix:@webview_devtools_remote_PID 手机上真实的模块页面（管理器里打开 WebView 调试后出现的抽象套接字）
    webview                           自动在 /proc/net/unix 里找 webview_devtools_remote_*（真实页面，需 root）
--match 文本：有多个页面时按网址或标题里的文字选一个；仍有多个时取正在显示的那个（退到后台的页面被系统暂停），都不在显示就取第一个。

命令：
    targets                       列出可连接的页面
    tree [--all]                  打印无障碍树（默认略去没有名字的容器）
    click 角色 名字 [--contains]   点击（先滚到可见处，再发真实的鼠标按下与抬起）
    set 角色 名字 值               给输入框或滑块设值并触发 input / change
    text 角色 名字 [--contains]    打印该节点的名字、值、状态与它里面的文字
    wait                          等 main 的 aria-busy 变为 false
    audit                         核对当前画面的无障碍约定：可操作的节点都有名字，同一角色下不重名；不通过时列出问题并以 1 退出
    shot 文件.png [--full]         截图（--full 截整页）
    key 键名                       按一下键盘（Escape、Enter、Tab、ArrowRight 等），发给当前有焦点的元素
    eval 表达式                    在页面里执行 JS 并打印结果
    viewport 宽 高 [倍率]          按手机尺寸模拟视口（CSS 像素；倍率默认 2），只对本次连接有效，配合 script 使用
    scheme light|dark             模拟浅色或深色模式，只对本次连接有效，配合 script 使用
    goto 网址                      打开另一个网址（模拟页用 ?sc= 切换场景）并等页面就绪
    script                        从标准输入逐行读上面的命令（引号规则同 shell，# 开头为注释），在同一个连接里依次执行，遇错即停

副作用：click / set / key / eval 会真的操作页面；连的是真实模块页面时，开关与保存会真的写配置。只读命令是
targets、tree、text、wait、audit、shot。本脚本不启动浏览器，也不碰模块文件。
"""
import base64
import json
import os
import shlex
import socket
import struct
import sys
import time


class AgentError(Exception):
    """连接、协议或找不到节点的错误；CLI 打印原因并以 1 退出。"""


# ==================== 传输：TCP 或抽象 Unix 套接字 ====================
def find_webview_socket():
    """/proc/net/unix 里的 @webview_devtools_remote_<pid>；找不到时报错。"""
    with open('/proc/net/unix', encoding='utf-8') as fh:
        names = [ln.split()[-1] for ln in fh if 'webview_devtools_remote' in ln]
    if not names:
        raise AgentError('没找到 webview_devtools_remote_*：先在管理器设置里打开 WebView 调试，并把模块页面开在前台')
    return 'unix:' + max(names)


def open_sock(endpoint):
    if endpoint == 'webview':
        endpoint = find_webview_socket()
    if endpoint.startswith('tcp:'):
        host, port = endpoint[4:].rsplit(':', 1)
        return socket.create_connection((host, int(port)), timeout=10)
    if endpoint.startswith('unix:'):
        name = endpoint[5:]
        s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        s.settimeout(10)
        s.connect('\0' + name[1:] if name.startswith('@') else name)
        return s
    raise AgentError('不认识的 --endpoint：' + endpoint)


def read_until(sock, marker, buf=b''):
    while marker not in buf:
        chunk = sock.recv(65536)
        if not chunk:
            raise AgentError('连接被对方关闭')
        buf += chunk
    return buf


def http_get_json(endpoint, path):
    """对调试端口发一次 HTTP GET，返回解析后的 JSON。按 Content-Length 取正文：调试端口不一定主动断开连接。"""
    s = open_sock(endpoint)
    try:
        s.sendall(('GET ' + path + ' HTTP/1.1\r\nHost: localhost\r\n\r\n').encode())
        buf = read_until(s, b'\r\n\r\n')
        head, _, body = buf.partition(b'\r\n\r\n')
        lines = head.decode('latin-1').split('\r\n')
        if ' 200 ' not in lines[0]:
            raise AgentError('调试端口返回：' + lines[0])
        size = [int(ln.split(':', 1)[1]) for ln in lines[1:] if ln.lower().startswith('content-length:')]
        if not size:
            raise AgentError('调试端口的应答没有 Content-Length')
        while len(body) < size[0]:
            chunk = s.recv(65536)
            if not chunk:
                raise AgentError('连接被对方关闭')
            body += chunk
    finally:
        s.close()
    return json.loads(body[:size[0]].decode('utf-8'))


class WebSocket:
    """只够 DevTools 用的 WebSocket 客户端：文本帧、分片、ping。"""

    def __init__(self, endpoint, path):
        self.sock = open_sock(endpoint)
        key = base64.b64encode(os.urandom(16)).decode()
        self.sock.sendall(('GET ' + path + ' HTTP/1.1\r\nHost: localhost\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n'
                           'Sec-WebSocket-Key: ' + key + '\r\nSec-WebSocket-Version: 13\r\n\r\n').encode())
        buf = read_until(self.sock, b'\r\n\r\n')
        head, _, self.buf = buf.partition(b'\r\n\r\n')
        if b' 101 ' not in head.split(b'\r\n', 1)[0]:
            raise AgentError('WebSocket 握手失败：' + head.split(b'\r\n', 1)[0].decode(errors='replace'))

    def _take(self, n):
        while len(self.buf) < n:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise AgentError('连接被对方关闭')
            self.buf += chunk
        out, self.buf = self.buf[:n], self.buf[n:]
        return out

    def _frame(self, opcode, payload):
        mask = os.urandom(4)
        n = len(payload)
        head = bytes([0x80 | opcode])
        if n < 126:
            head += bytes([0x80 | n])
        elif n < 65536:
            head += bytes([0x80 | 126]) + struct.pack('>H', n)
        else:
            head += bytes([0x80 | 127]) + struct.pack('>Q', n)
        self.sock.sendall(head + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(payload)))

    def send(self, text):
        self._frame(1, text.encode('utf-8'))

    def recv(self):
        """返回下一条完整的文本消息。"""
        data = b''
        while True:
            b0, b1 = self._take(2)
            n = b1 & 0x7F
            if n == 126:
                n = struct.unpack('>H', self._take(2))[0]
            elif n == 127:
                n = struct.unpack('>Q', self._take(8))[0]
            payload = self._take(n)
            opcode = b0 & 0x0F
            if opcode == 9:
                self._frame(10, payload)
                continue
            if opcode == 8:
                raise AgentError('对方关闭了 WebSocket')
            if opcode in (0, 1, 2):
                data += payload
                if b0 & 0x80:
                    return data.decode('utf-8')

    def close(self):
        self.sock.close()


# ==================== 页面 ====================
STATE_PROPS = ('checked', 'selected', 'disabled', 'expanded', 'pressed', 'busy', 'modal', 'invalid')
SKIP_ROLES = ('InlineTextBox', 'LineBreak')


# 在被点的元素上执行：滚到视口中间，返回中心坐标；中心被别的元素盖住或元素没有大小时说明原因
HIT_TEST_JS = """function(){
  this.scrollIntoView({block:'center',inline:'center'});
  const r = this.getBoundingClientRect();
  if (!r.width || !r.height) return {ok:false, why:'元素没有显示'};
  const x = r.left + r.width / 2, y = r.top + r.height / 2;
  const top = document.elementFromPoint(x, y);
  if (!top || !(top === this || this.contains(top))) {
    const t = top ? (top.id ? '#' + top.id : top.tagName.toLowerCase() + (top.className ? '.' + String(top.className).split(' ')[0] : '')) : '视口之外';
    return {ok:false, why:'被 ' + t + ' 挡住'};
  }
  return {ok:true, x:x, y:y};
}"""


def list_targets(endpoint):
    return [t for t in http_get_json(endpoint, '/json') if t.get('type') == 'page']


def is_visible(endpoint, target):
    """这个页面是不是正在显示：退到后台的 WebView 被系统暂停，问不出结果（按不可见算）。"""
    try:
        ws = WebSocket(endpoint, '/' + target['webSocketDebuggerUrl'].split('/', 3)[3])
    except (OSError, AgentError):
        return False
    try:
        ws.sock.settimeout(3)
        ws.send(json.dumps({'id': 1, 'method': 'Runtime.evaluate', 'params': {'expression': 'document.visibilityState', 'returnByValue': True}}))
        while True:
            msg = json.loads(ws.recv())
            if msg.get('id') == 1:
                return msg.get('result', {}).get('result', {}).get('value') == 'visible'
    except (OSError, AgentError, ValueError):
        return False
    finally:
        ws.close()


def pick_target(endpoint, match):
    pages = list_targets(endpoint)
    if match:
        pages = [t for t in pages if match in t.get('url', '') or match in t.get('title', '')]
    if not pages:
        raise AgentError('没有可连接的页面' + ('（--match ' + match + '）' if match else ''))
    if len(pages) > 1:
        # 同一个页面开了多份时（主屏一份、后台虚拟屏一份）网址与标题相同，取正在显示的那一份
        shown = [t for t in pages if is_visible(endpoint, t)]
        if shown:
            return shown[0]
    return pages[0]


class Page:
    """一个页面的 DevTools 会话。"""

    def __init__(self, endpoint, match=''):
        target = pick_target(endpoint, match)
        path = '/' + target['webSocketDebuggerUrl'].split('/', 3)[3]
        self.ws = WebSocket(endpoint, path)
        self.next_id = 0
        self.call('Accessibility.enable')
        self.call('DOM.enable')

    def close(self):
        self.ws.close()

    def call(self, method, params=None):
        self.next_id += 1
        self.ws.send(json.dumps({'id': self.next_id, 'method': method, 'params': params or {}}))
        while True:
            msg = json.loads(self.ws.recv())
            if msg.get('id') != self.next_id:
                continue
            if 'error' in msg:
                raise AgentError(method + ': ' + msg['error'].get('message', ''))
            return msg.get('result', {})

    def evaluate(self, expr):
        r = self.call('Runtime.evaluate', {'expression': expr, 'returnByValue': True, 'awaitPromise': True})
        if 'exceptionDetails' in r:
            raise AgentError('页面里的 JS 抛出：' + r['exceptionDetails'].get('text', ''))
        return r['result'].get('value')

    # ---- 无障碍树 ----
    def nodes(self):
        """整棵无障碍树里没被忽略的节点：role、name、value、状态、DOM 节点号、父节点（最近的未被忽略的祖先）。"""
        raw = self.call('Accessibility.getFullAXTree')['nodes']
        skipped = {n['nodeId']: n.get('parentId') for n in raw
                   if n.get('ignored') or n.get('role', {}).get('value', '') in SKIP_ROLES}
        out = []
        for n in raw:
            if n['nodeId'] in skipped:
                continue
            parent = n.get('parentId')
            while parent in skipped:
                parent = skipped[parent]
            props = {p['name']: p['value'].get('value') for p in n.get('properties', [])}
            out.append({
                'id': n['nodeId'], 'parent': parent, 'role': n.get('role', {}).get('value', ''),
                'name': n.get('name', {}).get('value', ''), 'value': n.get('value', {}).get('value', ''),
                'desc': n.get('description', {}).get('value', ''),
                'state': {k: props[k] for k in STATE_PROPS if k in props and props[k] not in (False, 'false', None)},
                'valuetext': props.get('valuetext', ''), 'dom': n.get('backendDOMNodeId'),
            })
        return out

    def find(self, role, name, contains=False, nodes=None):
        hit = [n for n in (nodes or self.nodes()) if n['role'] == role and (name in n['name'] if contains else n['name'] == name)]
        if not hit:
            raise AgentError('没有 ' + role + ' 「' + name + '」')
        if len(hit) > 1:
            raise AgentError(role + ' 「' + name + '」有 ' + str(len(hit)) + ' 个，名字要再具体些')
        return hit[0]

    # ---- 操作 ----
    def click(self, role, name, contains=False):
        """滚到视口中间，确认点击位置上最上层的元素就是它（或它的子孙），再发鼠标按下与抬起。"""
        n = self.find(role, name, contains)
        if n['state'].get('disabled'):
            raise AgentError(role + ' 「' + n['name'] + '」是停用状态')
        obj = self.call('DOM.resolveNode', {'backendNodeId': n['dom']})['object']['objectId']
        hit = self.settled_hit(obj)
        if not hit['ok']:
            raise AgentError(role + ' 「' + n['name'] + '」点不到：' + hit['why'])
        for kind in ('mousePressed', 'mouseReleased'):
            self.call('Input.dispatchMouseEvent', {'type': kind, 'x': hit['x'], 'y': hit['y'], 'button': 'left', 'clickCount': 1})
        return n

    def settled_hit(self, obj, timeout=2.0):
        """取元素的点击位置，等它连续两次不变再返回：对话框滑入、页面滚动期间位置在动，这时点下去会落空。"""
        def probe():
            return self.call('Runtime.callFunctionOn', {'objectId': obj, 'returnByValue': True, 'functionDeclaration': HIT_TEST_JS})['result']['value']
        hit, end = probe(), time.time() + timeout
        while time.time() < end:
            time.sleep(0.12)
            again = probe()
            if again == hit:
                break
            hit = again
        return hit

    def set_value(self, role, name, value):
        n = self.find(role, name)
        obj = self.call('DOM.resolveNode', {'backendNodeId': n['dom']})['object']['objectId']
        self.call('Runtime.callFunctionOn', {'objectId': obj, 'arguments': [{'value': str(value)}], 'functionDeclaration':
                  'function(v){this.focus();this.value=v;this.dispatchEvent(new Event("input",{bubbles:true}));this.dispatchEvent(new Event("change",{bubbles:true}));}'})
        return n

    def wait_idle(self, timeout=20):
        """等 main 的 aria-busy 变为 false（页面已按最新快照填好）。"""
        end = time.time() + timeout
        while time.time() < end:
            if self.evaluate('(document.getElementById("main")||{getAttribute(){return null}}).getAttribute("aria-busy")') == 'false':
                return
            time.sleep(0.1)
        raise AgentError('等了 ' + str(timeout) + ' 秒，main 的 aria-busy 仍不是 false')

    def screenshot(self, path, full=False):
        params = {'format': 'png'}
        if full:
            params['captureBeyondViewport'] = True
            size = self.call('Page.getLayoutMetrics')['cssContentSize']
            params['clip'] = {'x': 0, 'y': 0, 'width': size['width'], 'height': size['height'], 'scale': 1}
        with open(path, 'wb') as fh:
            fh.write(base64.b64decode(self.call('Page.captureScreenshot', params)['data']))


# ==================== 核对 ====================
INTERACTIVE_ROLES = ('button', 'switch', 'tab', 'slider', 'spinbutton', 'textbox', 'checkbox', 'radio', 'link', 'combobox')
NAMED_ROLES = INTERACTIVE_ROLES + ('dialog', 'alertdialog', 'tabpanel', 'img', 'meter')


def audit(nodes):
    """返回 (可操作节点数, 问题列表)。只看当前画面：对话框打开时背景是 inert，不在树里。"""
    problems = []
    seen = {}
    count = 0
    for n in nodes:
        if n['role'] in NAMED_ROLES and not n['name'].strip():
            problems.append(n['role'] + ' 没有名字（DOM 节点 ' + str(n['dom']) + '）')
        if n['role'] not in INTERACTIVE_ROLES:
            continue
        count += 1
        key = (n['role'], n['name'])
        seen[key] = seen.get(key, 0) + 1
    problems += [role + ' 「' + name + '」有 ' + str(c) + ' 个' for (role, name), c in seen.items() if c > 1 and name.strip()]
    return count, problems


# ==================== 输出 ====================
def describe(n):
    s = n['role'] + ' 「' + n['name'] + '」'
    if n['value'] not in ('', None):
        s += ' 值=' + str(n['value'])
    if n['valuetext']:
        s += ' 读数=' + n['valuetext']
    if n['desc']:
        s += ' 说明=' + n['desc']
    for k, v in n['state'].items():
        s += ' ' + k + ('' if v is True or v == 'true' else '=' + str(v))
    return s


def inner_text(nodes, top):
    """top 之下全部 StaticText 的文字，按树的顺序用空格连起来。"""
    kids = {}
    for n in nodes:
        kids.setdefault(n['parent'], []).append(n)
    out = []

    def walk(n):
        if n['role'] == 'StaticText':
            out.append(n['name'].strip())
        for c in kids.get(n['id'], []):
            walk(c)

    walk(top)
    return ' '.join(t for t in out if t)


def print_tree(nodes, show_all):
    """缩进打印。默认略去没有名字的容器，以及文字已经包含在上一级名字里的 StaticText。"""
    kids = {}
    for n in nodes:
        kids.setdefault(n['parent'], []).append(n)
    ids = {n['id'] for n in nodes}

    def hidden(n, above):
        if n['role'] == 'StaticText':
            return n['name'].strip() in above
        return n['role'] in ('generic', 'none', 'GenericContainer') and not n['name']

    def walk(n, depth, above):
        if show_all or not hidden(n, above):
            print('  ' * depth + describe(n))
            depth += 1
        for c in kids.get(n['id'], []):
            walk(c, depth, n['name'] or above)

    for root in [n for n in nodes if n['parent'] not in ids]:
        walk(root, 0, '')


# ==================== 命令行 ====================
def parse_args(argv):
    opts = {'endpoint': 'tcp:127.0.0.1:9222', 'match': '', 'contains': False, 'all': False, 'full': False}
    rest = []
    it = iter(argv)
    for a in it:
        if a in ('--endpoint', '--match'):
            opts[a[2:]] = next(it, '')
        elif a in ('--contains', '--all', '--full'):
            opts[a[2:]] = True
        else:
            rest.append(a)
    return opts, rest


def need(rest, n, usage):
    if len(rest) < n + 1:
        raise AgentError('用法：' + usage)
    return rest[1:n + 1]


# 每个命令一个函数，参数 (page, opts, rest)；rest[0] 是命令名
def cmd_tree(page, opts, _rest):
    print_tree(page.nodes(), opts['all'])


def cmd_click(page, opts, rest):
    role, name = need(rest, 2, 'click 角色 名字')
    print('已点击 ' + describe(page.click(role, name, opts['contains'])))


def cmd_set(page, _opts, rest):
    role, name, value = need(rest, 3, 'set 角色 名字 值')
    page.set_value(role, name, value)
    print('已设值 ' + describe(page.find(role, name)))


def cmd_text(page, opts, rest):
    role, name = need(rest, 2, 'text 角色 名字')
    nodes = page.nodes()
    n = page.find(role, name, opts['contains'], nodes)
    inner = inner_text(nodes, n)
    print(describe(n) + (' 内容=' + inner if inner and inner != n['name'] else ''))


def cmd_wait(page, _opts, _rest):
    page.wait_idle()
    print('页面已就绪')


def cmd_audit(page, _opts, _rest):
    count, problems = audit(page.nodes())
    if problems:
        raise AgentError('无障碍核对不通过：\n  ' + '\n  '.join(problems))
    print('无障碍核对通过：' + str(count) + ' 个可操作节点都有名字且不重名')


def cmd_shot(page, opts, rest):
    (path,) = need(rest, 1, 'shot 文件.png')
    page.screenshot(path, opts['full'])
    print('已截图 ' + path)


def cmd_eval(page, _opts, rest):
    (expr,) = need(rest, 1, 'eval 表达式')
    print(json.dumps(page.evaluate(expr), ensure_ascii=False))


def cmd_viewport(page, _opts, rest):
    width, height = need(rest, 2, 'viewport 宽 高 [倍率]')
    page.call('Emulation.setDeviceMetricsOverride', {'width': int(width), 'height': int(height),
              'deviceScaleFactor': float(rest[3]) if len(rest) > 3 else 2, 'mobile': True})
    print('视口 ' + width + '×' + height)


def cmd_scheme(page, _opts, rest):
    (value,) = need(rest, 1, 'scheme light|dark')
    page.call('Emulation.setEmulatedMedia', {'features': [{'name': 'prefers-color-scheme', 'value': value}]})
    print('配色 ' + value)


def cmd_goto(page, _opts, rest):
    (url,) = need(rest, 1, 'goto 网址')
    page.call('Page.navigate', {'url': url})
    time.sleep(0.3)
    page.wait_idle()
    print('已打开 ' + url)


def cmd_key(page, _opts, rest):
    (key,) = need(rest, 1, 'key 键名')
    for kind in ('keyDown', 'keyUp'):
        page.call('Input.dispatchKeyEvent', {'type': kind, 'key': key, 'code': key})
    print('已按键 ' + key)


def cmd_script(page, opts, _rest):
    run_script(page, opts)


COMMANDS = {
    'tree': cmd_tree, 'click': cmd_click, 'set': cmd_set, 'text': cmd_text, 'wait': cmd_wait, 'audit': cmd_audit,
    'shot': cmd_shot, 'eval': cmd_eval, 'viewport': cmd_viewport, 'scheme': cmd_scheme, 'goto': cmd_goto, 'key': cmd_key,
    'script': cmd_script,
}


def run_command(page, opts, rest):
    fn = COMMANDS.get(rest[0])
    if not fn:
        raise AgentError('不认识的命令：' + rest[0])
    fn(page, opts, rest)


def run_script(page, opts):
    for line in sys.stdin:
        words = shlex.split(line, comments=True)
        if not words:
            continue
        line_opts, rest = parse_args(words)
        if rest and rest[0] == 'script':
            raise AgentError('script 里不能再嵌套 script')
        print('> ' + line.strip())
        run_command(page, dict(opts, contains=line_opts['contains'], all=line_opts['all'], full=line_opts['full']), rest)


def main(argv):
    opts, rest = parse_args(argv[1:])
    if not rest:
        print(__doc__)
        return 2
    try:
        if rest[0] == 'targets':
            for t in list_targets(opts['endpoint']):
                print(t.get('title', '') + '  ' + t.get('url', ''))
            return 0
        page = Page(opts['endpoint'], opts['match'])
        try:
            run_command(page, opts, rest)
        finally:
            page.close()
    except (AgentError, OSError) as e:
        print('webui_agent: ' + str(e), file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv))
