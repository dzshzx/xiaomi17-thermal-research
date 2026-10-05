#!/usr/bin/env python3
"""WebUI 离线测试：注入模拟的 KernelSU 桥接，在普通浏览器里验证面板。

为什么需要它：WebUI 依赖 KernelSU 注入的 `window.ksu`，普通浏览器打不开真实数据。
（`ksu.exec` 是【回调式】的：`ksu.exec(cmd, optsJson, cbName)`，
  `window[cbName] = (errno, stdout, stderr) => {}`，依据设备上 Yurikey 模块的实现确认。）

用法：
    # 1. 在设备上采集各命令的真实输出到 WORK 目录（alive.txt / status.txt / list.txt / ...）
    # 2. 生成测试页
    python3 scripts/webui_mock_test.py clean   # 无调试层，用于视觉/布局检查
    python3 scripts/webui_mock_test.py debug   # 底部调试层，用于自动化断言

只做一件事：按真实契约提供 window.ksu，并喂入真实命令输出——
不添加任何额外 DOM，因此渲染结果与真机一致。

注意：模拟桥接只能覆盖「已知路径」。真实桥接可能在页面脚本之后才注入、
或对命令做额外处理，因此**真机验收仍不可省略**（v2.0.2/v2.0.3 的两个 WebUI 缺陷
都是只有真机才会暴露的）。
"""
import json
import os
import sys

W = '/workspace/mounts/data/local/tmp/thermal_work/webui_mock'
PAGE = '/workspace/mounts/data/adb/modules/xiaomi17_charge_thermal/webroot/index.html'
mode = sys.argv[1] if len(sys.argv) > 1 else 'clean'

page = open(PAGE, encoding='utf-8').read()


def load(n):
    p = os.path.join(W, n)
    return open(p, encoding='utf-8').read() if os.path.exists(p) else ''


out = {k: load(k + '.txt') for k in
       ('alive', 'status', 'list', 'log', 'freqs', 'freqs6', 'boostfreqs', 'version', 'gpfreqs')}

# 只做一件事：按真实契约提供 window.ksu
bridge = """
(function(){
  const OUT = %s;
  window.__writes = [];
  window.ksu = {
    exec: function(cmd, opts, cb){
      let k = 'list';
      if (/ alive\\b/.test(cmd)) k = 'alive';
      else if (/ version\\b/.test(cmd)) k = 'version';
      else if (/ status\\b/.test(cmd)) k = 'status';
      else if (/ log\\b/.test(cmd)) k = 'log';
      else if (/ boostfreqs/.test(cmd)) k = 'boostfreqs';
      else if (/ freqs6/.test(cmd)) k = 'freqs6';
      else if (/ freqs/.test(cmd)) k = 'freqs';
      if (/rt-curve|ch-curve|fuse |RUNTIME_WITHDRAW|boost-on|boost-off|rt-on|rt-off|ch-on|ch-off/.test(cmd))
        window.__writes.push(cmd.replace(/.*ctl\\.sh' /, ''));
      setTimeout(function(){ window[cb](0, OUT[k], ''); }, 20);
    }
  };
})();
""" % json.dumps(out)

debug = """
(function(){
  setTimeout(function(){
    var d = document.createElement('pre');
    d.id = 'dbg';
    d.style.cssText = 'position:fixed;bottom:0;left:0;right:0;z-index:9999;'
                    + 'background:rgba(0,0,0,.92);color:#0f0;font-size:9px;'
                    + 'white-space:pre-wrap;margin:0;max-height:38%;overflow:auto;padding:4px';
    document.body.appendChild(d);
    function rows(sel){
      var a = document.querySelectorAll(sel + ' .crow'), o = [];
      for (var i = 0; i < a.length; i++){
        var r = a[i], p = [r.querySelector('.ct').value];
        var c0 = r.querySelector('.c0'), c1 = r.querySelector('.c1');
        if (c0) p.push('p0=' + c0.value + '(' + (c0.selectedOptions[0]||{}).textContent + ')');
        if (c1) p.push('p6=' + (c1.value===''?'(空)':c1.value) + '(' + (c1.selectedOptions[0]||{}).textContent + ')');
        if (!c0) p.push('ch=' + r.querySelector('.cf').value);
        o.push(p.join(' '));
      }
      return o.join(' || ');
    }
    setInterval(function(){
      var s0 = document.querySelector('#rtRows .c0');
      var s1 = document.querySelector('#rtRows .c1');
      var bo = [];
      if (s1) for (var j=0;j<s1.options.length;j++){ var t=s1.options[j].textContent; if(/boost/.test(t)) bo.push(t); }
      d.textContent =
        'c0 opts=' + (s0?s0.options.length:0) + '  c1 opts=' + (s1?s1.options.length:0) +
        '\\nc1 boost=' + (bo.length?JSON.stringify(bo):'(none)') +
        '\\nRT: ' + rows('#rtRows') +
        '\\nCH: ' + rows('#chRows') +
        '\\nboost-state=' + document.getElementById('boost-state').textContent +
        '\\nwdOn=' + document.getElementById('rtWdOn').checked + ' wdTemp=' + document.getElementById('rtWdTemp').value +
        '\\nfuseB=' + document.getElementById('fuseB').value + ' fuseD=' + document.getElementById('fuseD').value +
        '\\nWRITES=' + JSON.stringify(window.__writes);
    }, 400);
  }, 1200);
})();
"""

extra = bridge + (debug if mode == 'debug' else '')
i = page.index('<script>') + len('<script>')
result = page[:i] + extra + page[i:]
name = 'debug.html' if mode == 'debug' else 'vis.html'
open(os.path.join(W, name), 'w', encoding='utf-8').write(result)
print('%s 已生成 (%d bytes, mode=%s)' % (name, len(result), mode))
