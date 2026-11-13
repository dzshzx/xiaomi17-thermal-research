#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""WebUI 离线模拟页：注入模拟的 KernelSU 桥接，在普通浏览器里查看与操作面板。

为什么需要它：WebUI 依赖 KernelSU 注入的 `window.ksu`，普通浏览器拿不到真实数据。
ksu.exec 是回调式的：`ksu.exec(cmd, optsJson, cbName)`，`window[cbName] = (errno, stdout, stderr)`。

页面只用四条命令：snapshot（一次取全部状态/配置/哈希/频率表）、apply KEY=VALUE ...（多项原子写入）、
defaults（内置默认）、log N。模拟桥接把 snapshot 拆成 meta/st/cf/fq 四组在内存里维护，
apply 真实改写 cf 并同步 meta.conf_sha（可选延迟同步 st.conf_sha 以模拟「已保存未生效」）。

用法：
    # 1. 在设备上采集真实输出到 WORK 目录：
    #      for c in snapshot defaults; do sh ctl.sh $c > WORK/$c.txt; done; sh ctl.sh log 60 > WORK/log.txt
    # 2. 生成页面（默认读仓库 module/v3/webroot/index.html，同目录的样式表与脚本内联进单页）：
    uv run --script scripts/webui_mock_test.py WORK OUT_DIR
    # 3. 用任意静态服务器打开 OUT_DIR/index.html?sc=<场景>；OUT_DIR/dark.html 强制深色。

场景 sc：live（原样）、charge（封顶中，快充芯片未工作）、bypass（放行，快充中）、guard（芯片保护中）、
trip（电池保护触发）、off（配置层关闭）、skip（检测到其他温控模块）、stale（守护 conf_sha 落后，显示待生效）、
dead（后台未运行）。
#mockcmds 记录发出的写命令，#mocktoast 记录提示文字（都不显示在版面上，role=log，留在无障碍树里），便于自动化断言。
?applyfail=1 让 apply 返回 ctl.sh 式的拒绝原因；?lag=1 让 apply 后守护哈希延迟 6 秒同步。

注意：模拟只能覆盖已知路径。真实桥接的注入时机、安全区变量、深浅色与触控都要在真机页面验收。
"""
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PAGE = os.path.join(ROOT, 'module', 'v3', 'webroot', 'index.html')
KEYS = ['snapshot', 'defaults', 'log']

MOCK = r"""
<script>
(function(){
  const OUT = __OUT__;
  const q = k => (location.search.match(new RegExp('[?&]' + k + '=(\\w+)')) || [,''])[1];
  const sc = q('sc') || 'live', applyfail = q('applyfail') === '1', lag = q('lag') === '1';
  const G = { meta: {}, st: {}, cf: {}, fq: {} };
  OUT.snapshot.split('\n').forEach(l => { const i = l.indexOf('='); if (i <= 0) return; const k = l.slice(0, i), v = l.slice(i + 1); const d = k.indexOf('.'); if (d > 0 && G[k.slice(0, d)]) G[k.slice(0, d)][k.slice(d + 1)] = v; });
  const S = (k, v) => { G.st[k] = v; }, C = (k, v) => { G.cf[k] = v; };
  // 采集时的 conf_sha 两边一致即可；场景只改相对关系
  G.meta.conf_sha = 'sha-current'; G.st.conf_sha = 'sha-current';
  if (sc === 'charge') { S('usb', '1'); S('batt', '426'); S('body', '439'); S('ch_mode', 'limit:18400'); S('ch_band', '1'); S('ch_effective', 'DEBUG_FORCE_CLIENT type=Min v=18400');
    S('usb_uv', '8887000'); S('usb_ua', '644000'); S('bat_ua', '-436000'); S('cp_vbus', '0'); S('cp_ibus', '0'); S('wtr', '0'); S('wctrl', '14'); C('CHARGE_CURVE', '200:18400 430:18400 450:6000 480:2000'); }
  if (sc === 'bypass') { S('usb', '1'); S('batt', '381'); S('body', '402'); S('ch_mode', 'bypass'); S('ch_band', ''); S('ch_effective', 'jeita type=Min v=8136');
    S('usb_uv', '18199000'); S('usb_ua', '3100000'); S('bat_ua', '-8600000'); S('cp_vbus', '18175'); S('cp_ibus', '3091'); S('wtr', '1'); S('wctrl', '14'); C('CHARGE_CURVE', '420:18400 450:6000 480:2000'); }
  if (sc === 'guard') { S('tj_state', 'guard'); S('tj_max', '107400'); S('dyntj', '95000'); S('hwtrip', '95000'); S('gpu_trip', '95000'); }
  if (sc === 'off') { S('layer', 'off'); S('layer_set', ''); S('tj_state', 'off'); S('dyntj', '95000'); S('hwtrip', '95000'); S('gpu_trip', '95000'); C('TJ_LAYER', '0'); }
  if (sc === 'skip') { S('layer', 'skip:conflict_eclipse'); S('layer_set', ''); S('tj_state', 'off'); S('dyntj', '0'); }
  if (sc === 'trip') { S('mode', 'TRIPPED'); S('trip_src', 'batt'); S('trip', 'batt 52.3'); S('batt', '523'); S('usb', '1'); S('tj_state', 'fuse'); S('dyntj', '95000'); S('layer_set', 'base'); S('ch_mode', 'original'); S('rt_active', '0'); S('gpu_active', '0'); }
  if (sc === 'stale') { G.st.conf_sha = 'sha-old'; }
  if (sc === 'dead') { G.meta.alive = '0'; G.meta.pid = ''; }
  function sha(){ return 'sha-' + Object.keys(G.cf).sort().map(k => k + '=' + G.cf[k]).join('|').length + '-' + Math.abs([...Object.keys(G.cf).sort().map(k => k + '=' + G.cf[k]).join('|')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) | 0, 7)); }
  // 两个记录区不占版面（长命令行会把页面撑宽），但留在无障碍树里：role=log，名字见 NOTE_NAME
  const NOTE_NAME = { mockcmds: '模拟：已发出的写命令', mocktoast: '模拟：出现过的提示' };
  function note(id, t){
    let d = document.getElementById(id);
    if (!d) {
      d = document.createElement('pre'); d.id = id; d.setAttribute('role', 'log'); d.setAttribute('aria-label', NOTE_NAME[id]);
      d.style.cssText = 'position:absolute;width:1px;height:1px;margin:-1px;padding:0;overflow:hidden;clip-path:inset(50%);white-space:pre';
      document.body.appendChild(d);
    }
    d.textContent += t + '\n';
  }
  function snapshot(){
    G.meta.now = String(Math.floor(Date.now() / 1000));
    if (G.st.ts_epoch !== undefined && sc !== 'dead') G.st.ts_epoch = G.meta.now;   // 采集时刻改成现在，否则一直「状态没更新」
    const lines = [];
    for (const g of ['meta', 'st', 'cf', 'fq']) for (const k of Object.keys(G[g])) lines.push(g + '.' + k + '=' + G[g][k]);
    return lines.join('\n');
  }
  // 与 ctl.sh conf_check 同样的拒绝：引号/$/反引号/反斜杠、未知配置项、TJ 范围、曲线字符
  const KEYS = OUT.defaults.split('\n').map(l => l.split('=')[0]).filter(Boolean);
  function check(k, v){
    if (!/^[A-Z0-9_]+$/.test(k)) return '配置项名只能是大写字母、数字和下划线';
    if (KEYS.indexOf(k) < 0) return '未知配置项 ' + k;
    if (/["$`\\\n\r]/.test(v)) return k + ' 含非法字符（引号、$、反引号、反斜杠或换行）';
    if (/^(ENABLE|RUNTIME_ENABLE|BOOST_ENABLE|CHARGE_ENABLE|CHARGE_CLAMP|REARM_ENABLE|REASSERT|TJ_LAYER|GPU_STOCK_OFF|CHG_STOCK_OFF|FUSE_CPU_KEEP|GPU_ENABLE)$/.test(k) && !/^[01]$/.test(v)) return k + ' 只能是 0 或 1';
    if (k === 'RUNTIME_CURVE' && (!v || /[^0-9:\/ ]/.test(v))) return '曲线格式非法（应为 数字:数字 或 数字:数字/数字，空格分隔）';
    if ((k === 'CHARGE_CURVE' || k === 'GPU_CURVE') && /[^0-9: ]/.test(v)) return '曲线格式非法（应为 数字:数字，空格分隔）';
    if (k === 'CHARGE_CURVE' && !v) return '充电曲线至少需要一档';
    if (k === 'TJ_TARGET' && !(/^\d+$/.test(v) && +v >= 80000 && +v <= 105000)) return '范围 80000..105000';
    if (k === 'TJ_GUARD' && !(/^\d+$/.test(v) && +v > 80000 && +v <= 115000)) return '范围 80001..115000';
    if (!/CURVE|TJ_/.test(k) && !/^\d+$/.test(v)) return k + ' 数值非法（非负整数）';
    return '';
  }
  window.ksu = { exec: function(cmd, opts, cb){
    const c = cmd.replace(/^sh '[^']+' /, '');
    let out = '', code = 0;
    if (c === 'snapshot') out = snapshot();
    else if (c === 'defaults') out = OUT.defaults;
    else if (/^log( \d+)?$/.test(c)) out = OUT.log;
    else if (c.indexOf('apply ') === 0) {
      note('mockcmds', c);
      const args = []; const re = /'([^']*)'/g; let m; while ((m = re.exec(c))) args.push(m[1]);
      const kv = {}; let err = '';
      for (const a of args) { const i = a.indexOf('='); const k = a.slice(0, i), v = a.slice(i + 1); err = check(k, v); if (err) break; if (kv[k] !== undefined) { err = '重复的配置项 ' + k; break; } kv[k] = v; }
      if (applyfail && !err) err = '曲线格式非法（应为 数字:数字，空格分隔）';
      if (err) { out = err; code = 1; }
      else { Object.assign(G.cf, kv); G.meta.conf_sha = sha(); if (lag) setTimeout(() => { G.st.conf_sha = G.meta.conf_sha; }, 6000); else G.st.conf_sha = G.meta.conf_sha; out = 'OK ' + args.length + ' 项已写入'; }
    } else { out = '未知命令: ' + c; code = 1; note('mockcmds', 'UNKNOWN ' + c); }
    setTimeout(function(){ window[cb](code, out, code ? '' : ''); }, 15);
  }};
  document.addEventListener('DOMContentLoaded', () => {
    const t = document.getElementById('toast');
    if (t) new MutationObserver(() => { if (t.textContent) note('mocktoast', t.textContent); }).observe(t, { childList: true, characterData: true, subtree: true });
  });
})();
</script>
"""


def inline_assets(page):
    """把 index.html 外链的样式表与 <script src> 按原顺序内联，输出目录只需一个文件。"""
    base = os.path.dirname(page)

    def read(name):
        with open(os.path.join(base, name), encoding='utf-8') as fh:
            return fh.read()

    with open(page, encoding='utf-8') as fh:
        html = fh.read()
    html = re.sub(r'<link rel="stylesheet" href="([^"]+)">', lambda m: '<style>\n' + read(m.group(1)) + '</style>', html)
    return re.sub(r'<script src="([^"]+)"></script>', lambda m: '<script>\n' + read(m.group(1)) + '</script>', html)


def main(argv):
    if len(argv) < 3:
        print(__doc__)
        return 2
    work, out_dir = argv[1], argv[2]
    page = argv[3] if len(argv) > 3 else PAGE
    out = {}
    for k in KEYS:
        p = os.path.join(work, k + '.txt')
        out[k] = ''
        if os.path.exists(p):
            with open(p, encoding='utf-8') as fh:
                out[k] = fh.read()
    html = inline_assets(page)
    html = html.replace('</style>', '*{transition:none!important;animation:none!important}</style>', 1)
    html = html.replace('<body>', '<body>' + MOCK.replace('__OUT__', json.dumps(out)), 1)
    os.makedirs(out_dir, exist_ok=True)
    with open(os.path.join(out_dir, 'index.html'), 'w', encoding='utf-8') as fh:
        fh.write(html)
    with open(os.path.join(out_dir, 'dark.html'), 'w', encoding='utf-8') as fh:
        fh.write(html.replace('@media (prefers-color-scheme:dark)', '@media all'))
    print('written', out_dir, len(html))
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv))
