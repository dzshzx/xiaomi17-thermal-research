#!/usr/bin/env python3
"""WebUI 离线模拟页：注入模拟的 KernelSU 桥接，在普通浏览器里查看与操作面板。

为什么需要它：WebUI 依赖 KernelSU 注入的 `window.ksu`，普通浏览器拿不到真实数据。
ksu.exec 是回调式的：`ksu.exec(cmd, optsJson, cbName)`，`window[cbName] = (errno, stdout, stderr)`。

用法：
    # 1. 在设备上采集各命令的真实输出到 WORK 目录（alive/status/list/log/freqs/freqs6/boostfreqs/gpfreqs/version 的 .txt）：
    #      for c in alive status list freqs freqs6 boostfreqs gpfreqs version; do sh ctl.sh $c > WORK/$c.txt; done
    #      sh ctl.sh log 60 > WORK/log.txt
    # 2. 生成页面（默认读仓库 module/v2/webroot/index.html）：
    python3 scripts/webui_mock_test.py WORK OUT_DIR
    # 3. 用任意静态服务器打开 OUT_DIR/index.html?sc=<场景>；OUT_DIR/dark.html 强制深色。

场景 sc：live（原样）、charge（充电限流中）、guard（芯片过热保护中）、trip（电池保险丝触发）、
off（配置层关闭）、skip（检测到其他温控模块）。
模拟桥接会真实改写内存中的配置（开关、set、曲线、保险丝），因此可以检验保存与开关的往返；
页面底部 #mockcmds 记录发出的写命令，#mocktoast 记录提示文字，便于自动化断言。

注意：模拟只能覆盖已知路径。真实桥接的注入时机、安全区变量、深浅色与触控都要在真机页面验收。
"""
import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PAGE = os.path.join(ROOT, 'module', 'v2', 'webroot', 'index.html')
KEYS = ['alive', 'status', 'list', 'freqs', 'freqs6', 'boostfreqs', 'gpfreqs', 'version', 'log']

MOCK = r"""
<script>
(function(){
  const OUT = __OUT__;
  const sc = (location.search.match(/sc=(\w+)/) || [,'live'])[1];
  function kvparse(t){ const o={}; t.split('\n').forEach(l=>{const i=l.indexOf('='); if(i>0 && l[0]!=='#') o[l.slice(0,i)]=l.slice(i+1);}); return o; }
  const st = kvparse(OUT.status);
  let list = OUT.list;
  const S = (k,v)=>{ st[k]=v; };
  if (sc==='guard'){ S('tj_state','guard'); S('tj_max','107400'); S('dyntj','95000'); S('hwtrip','95000'); S('gpu_trip','95000'); }
  if (sc==='off'){ S('layer','off'); S('layer_set',''); S('tj_state','off'); S('dyntj','95000'); S('hwtrip','95000'); S('gpu_trip','95000'); list=list.replace('TJ_LAYER=1','TJ_LAYER=0'); }
  if (sc==='skip'){ S('layer','skip:conflict_eclipse'); S('layer_set',''); S('tj_state','off'); S('dyntj','0'); }
  if (sc==='charge'){ S('usb','1'); S('batt','463'); S('ch_mode','limit:9000'); S('ch_band','5'); S('body','472'); S('tj_max','98200'); }
  if (sc==='trip'){ S('mode','TRIPPED'); S('trip_src','batt'); S('trip','batt 52.3'); S('batt','523'); S('usb','1'); S('tj_state','fuse'); S('dyntj','95000'); S('layer_set','base'); S('ch_mode','original'); S('rt_active','0'); S('gpu_active','0'); }
  function setConf(k,v){ const re=new RegExp('^'+k+'=.*$','m'); list = re.test(list) ? list.replace(re,k+'='+v) : list + k+'='+v+'\n'; }
  function note(id, t){ let d=document.getElementById(id); if(!d){ d=document.createElement('pre'); d.id=id; document.body.appendChild(d); } d.textContent += t + '\n'; }
  const SW = { 'tj-on':['TJ_LAYER',1], 'tj-off':['TJ_LAYER',0], 'gpu-stock-off':['GPU_STOCK_OFF',1], 'gpu-stock-on':['GPU_STOCK_OFF',0],
    'rt-on':['RUNTIME_ENABLE',1], 'rt-off':['RUNTIME_ENABLE',0], 'ch-on':['CHARGE_ENABLE',1], 'ch-off':['CHARGE_ENABLE',0],
    'gpu-on':['GPU_ENABLE',1], 'gpu-off':['GPU_ENABLE',0], 'boost-on':['BOOST_ENABLE',1], 'boost-off':['BOOST_ENABLE',0] };
  window.ksu = { exec: function(cmd, opts, cb){
    if (!/ (status|list|alive)$/.test(cmd)) note('mockcmds', cmd.replace(/sh '[^']+' /g, ''));
    let out = '', code = 0;
    for (const c of cmd.split(' && ').map(c => c.replace(/^sh '[^']+' /, ''))) {
      const p = c.split(' ');
      if (SW[p[0]]) { setConf(SW[p[0]][0], SW[p[0]][1]); out = 'OK'; continue; }
      if (p[0]==='enable') { setConf('ENABLE', p[1]); continue; }
      if (p[0]==='set') { setConf(p[1], p[2]); continue; }
      if (p[0]==='tj-target') { setConf('TJ_TARGET', p[1]); continue; }
      if (p[0]==='tj-guard') { setConf('TJ_GUARD', p[1]); continue; }
      if (p[0]==='fuse') { setConf('FUSE_TEMP', p[1]); setConf('TDIE_FUSE', p[2]); continue; }
      if (p[0]==='rt-curve') { setConf('RUNTIME_CURVE', c.slice(9).replace(/"/g,'')); continue; }
      if (p[0]==='ch-curve') { setConf('CHARGE_CURVE', c.slice(9).replace(/"/g,'')); continue; }
      if (p[0]==='gpu-curve') { setConf('GPU_CURVE', c.slice(10).replace(/"/g,'')); continue; }
      // 采集里的 ts_epoch 是采集时刻，回放时改成当前时间，否则页面会一直显示「状态没有更新」；不含该键的旧采集不加
      if (p[0]==='status') { if (st.ts_epoch !== undefined) st.ts_epoch = String(Math.floor(Date.now() / 1000)); out = Object.keys(st).map(k=>k+'='+st[k]).join('\n'); continue; }
      if (p[0]==='list') { out = list; continue; }
      if (p[0]==='log') { out = OUT.log; continue; }
      if (OUT[p[0]] !== undefined) { out = OUT[p[0]]; continue; }
      out = 'unknown ' + p[0]; code = 1;
    }
    setTimeout(function(){ window[cb](code, out, code ? out : ''); }, 15);
  }};
  window.confirm = () => true;
  document.addEventListener('DOMContentLoaded', () => {
    const t = document.getElementById('toast');
    if (t) new MutationObserver(() => { if (t.textContent) note('mocktoast', t.textContent); }).observe(t, {childList:true, characterData:true, subtree:true});
  });
})();
</script>
"""


def main(argv):
    if len(argv) < 3:
        print(__doc__)
        return 2
    work, out_dir = argv[1], argv[2]
    page = argv[3] if len(argv) > 3 else PAGE
    out = {}
    for k in KEYS:
        p = os.path.join(work, k + '.txt')
        out[k] = open(p, encoding='utf-8').read() if os.path.exists(p) else ''
    html = open(page, encoding='utf-8').read()
    # 离屏浏览器里过渡动画可能停在初始帧，关闭以便截图与断言
    html = html.replace('</style>', '*{transition:none!important;animation:none!important}</style>', 1)
    html = html.replace('<body>', '<body>' + MOCK.replace('__OUT__', json.dumps(out)), 1)
    os.makedirs(out_dir, exist_ok=True)
    open(os.path.join(out_dir, 'index.html'), 'w', encoding='utf-8').write(html)
    open(os.path.join(out_dir, 'dark.html'), 'w', encoding='utf-8').write(
        html.replace('@media (prefers-color-scheme:dark)', '@media all'))
    print('written', out_dir, len(html))
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv))
