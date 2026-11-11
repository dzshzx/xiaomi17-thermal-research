// 由 index.html 最后加载：底部面板、事件分发、渲染与启动；启动代码在本文件末尾，前面的脚本此时都已就绪。
// ==================== 底部面板 ====================
let SHEET = null;
function openSheet(html, onDone){
  $('sheetBody').innerHTML = html;
  SHEET = { onDone };
  $('scrim').classList.add('on'); $('sheet').classList.add('on');
}
function closeSheet(){ $('scrim').classList.remove('on'); $('sheet').classList.remove('on'); SHEET = null; }
const stepper = (id, v) => '<div class="stepper"><button data-act="dec" data-for="' + id + '">−</button><input type="number" id="' + id + '" value="' + v + '" inputmode="decimal"><button data-act="inc" data-for="' + id + '">+</button></div>';
function bump(id, dir){ const el = $(id); const s = parseFloat(el.step) || 0.5; const v = (parseFloat(el.value) || 0) + dir * s; el.value = (Math.round(v / s) * s).toFixed(s < 1 ? 1 : 0); }
function slider(id, opts, cur, title){
  let i = opts.findIndex(o => o.v === cur); if (i < 0) i = opts.length - 1;
  return '<div class="fld"><div class="fl">' + title + '<b id="' + id + '-l">' + esc(opts[i].label) + '</b></div>' +
    '<input type="range" id="' + id + '" min="0" max="' + (opts.length - 1) + '" step="1" value="' + i + '">' +
    '<div class="rl"><span>' + esc(opts[0].label) + '</span><span>' + esc(opts[opts.length - 1].label) + '</span></div></div>';
}
function bindSlider(id, opts){ const el = $(id); el._opts = opts; el.addEventListener('input', () => { $(id + '-l').textContent = opts[+el.value].label; }); }
const sv = id => $(id)._opts[+$(id).value].v;
function withCur(list, v){ return (v != null && v !== 0 && v !== '' && list.indexOf(v) < 0) ? list.concat([v]) : list; }
const asc = a => a.slice().sort((x, y) => x - y);

// CPU 档：性能核、超大核两个滑块与「跟随」开关
function stepFieldsRt(r, q){
  let o0, o6;
  let html = '';
  o0 = asc(withCur(q.f0, r && r[1])).map(v => ({ v, label: cpuMHz(v) })).concat([{ v: 0, label: '不限制' }]);
  o6 = asc(withCur(q.f6, r && r[2])).map(v => ({ v, label: cpuMHz(v) + (q.boost.indexOf(v) >= 0 ? '（需开最高两档）' : '') })).concat([{ v: 0, label: '不限制' }]);
  html += slider('sh-v0', o0, r ? r[1] : 2745600, '性能核最高');
  html += '<div class="fld" style="border-bottom:0;padding-bottom:0"><label class="check"><input type="checkbox" id="sh-fol"' + (!r || r[2] === '' ? ' checked' : '') + '> 超大核跟随性能核自动选择</label></div>';
  html += slider('sh-v6', o6, r && r[2] !== '' ? r[2] : 3859200, '超大核最高');
  return { html, o0, o6 };
}
// GPU 档：一个滑块
function stepFieldsGpu(r, q){
  let o0;
  let html = '';
  o0 = asc(withCur(q.gpu, r && r[1])).map(v => ({ v, label: gpuMHz(v) })).concat([{ v: 0, label: '不限制' }]);
  html += slider('sh-v0', o0, r ? r[1] : 826000000, 'GPU 最高');
  return { html, o0 };
}
// 充电档：「交给系统」开关、封顶电流滑块与说明
function stepFieldsCh(r){
  let oc;
  let html = '';
  oc = asc(withCur(CH_MA, r && r[1])).map(v => ({ v, label: chA(v) + '（' + v + 'mA）' }));
  html += '<div class="fld" style="border-bottom:0;padding-bottom:0"><label class="check"><input type="checkbox" id="sh-orig"' + (r && r[1] === 0 ? ' checked' : '') + '> 这一段交给系统</label></div>';
  html += slider('sh-v0', oc, r && r[1] ? r[1] : 8000, '封顶电流');
  html += '<div class="hint">封顶期间系统充电温控恢复参与；电池比第一档还凉时，实际电流还会取系统电池温度保护中更小的。</div>';
  return { html, oc };
}
function stepSheet(w, i){
  const d = cur(w), r = i >= 0 ? d.rows[i] : null, q = F();
  const t = r ? r[0] : (d.rows.length ? Math.min(900, d.rows[d.rows.length - 1][0] + 30) : (w === 'ch' ? 420 : 450));
  let html = '<h3>' + (r ? '修改这一档' : '添加一档') + '</h3><div class="sub">' + (w === 'ch' ? '电池' : '机身') + '温度不超过这个值、且高于上一档时生效；最后一档在更热时也继续生效' + '</div>';
  html += '<div class="fld"><div class="fl">温度 (°C)</div>' + stepper('sh-t', (t / 10).toFixed(1)) + '</div>';
  const { html: fields, o0, o6, oc } = w === 'rt' ? stepFieldsRt(r, q) : (w === 'gpu' ? stepFieldsGpu(r, q) : stepFieldsCh(r));
  html += fields;
  html += '<div class="sbtns">' + (r ? '<button class="d" data-act="delstep">删除</button>' : '') + '<button class="s" data-act="close">取消</button><button class="p" data-act="done">完成</button></div>';
  openSheet(html, () => {
    const tv = parseFloat($('sh-t').value);
    if (!isFinite(tv) || tv < 20 || tv > 90) { toast('温度应在 20–90°C'); return false; }
    const T = Math.round(tv * 10);
    let row;
    if (w === 'rt') row = [T, sv('sh-v0'), $('sh-fol').checked ? '' : sv('sh-v6')];
    else if (w === 'gpu') row = [T, sv('sh-v0')];
    else row = [T, $('sh-orig').checked ? 0 : sv('sh-v0')];
    edit(w, d => { if (i >= 0) d.rows.splice(i, 1); d.rows.push(row); });
    return true;
  });
  $('sh-t').step = '0.5';
  bindSlider('sh-v0', o0 || oc);
  if (w === 'rt') {
    bindSlider('sh-v6', o6);
    const sync = () => { $('sh-v6').disabled = $('sh-fol').checked; };
    $('sh-fol').addEventListener('change', sync); sync();
  }
  if (w === 'ch') { const sync = () => { $('sh-v0').disabled = $('sh-orig').checked; }; $('sh-orig').addEventListener('change', sync); sync(); }
  SHEET.del = () => { edit(w, d => d.rows.splice(i, 1)); closeSheet(); };
}
function wdSheet(w){
  const d = cur(w);
  openSheet('<h3>过热时交给系统</h3><div class="sub">机身温度到这个值后，模块撤掉' + (w === 'rt' ? ' CPU' : ' GPU') + ' 上限，交给系统自己的温控。</div>' +
    '<div class="fld"><label class="check"><input type="checkbox" id="sh-on"' + (d.wd > 0 ? ' checked' : '') + '> 开启</label></div>' +
    '<div class="fld"><div class="fl">温度 (°C)</div>' + stepper('sh-t', ((d.wd > 0 ? d.wd : 570) / 10).toFixed(1)) + '</div>' +
    '<div class="sbtns"><button class="s" data-act="close">取消</button><button class="p" data-act="done">完成</button></div>', () => {
    if (!$('sh-on').checked) { edit(w, d => { d.wd = 0; }); return true; }
    const v = parseFloat($('sh-t').value);
    if (!isFinite(v) || v < 30 || v > 90) { toast('温度应在 30–90°C'); return false; }
    edit(w, d => { d.wd = Math.round(v * 10); }); return true;
  });
  $('sh-t').step = '0.5';
}
function hystSheet(w){
  const d = cur(w);
  openSheet('<h3>降温缓冲</h3><div class="sub">升温时马上换到下一档；降温时要比该档温度再低这么多才放松。</div>' +
    '<div class="fld"><div class="fl">缓冲 (°C)，0–5</div>' + stepper('sh-t', (d.hyst / 10).toFixed(1)) + '</div>' +
    '<div class="sbtns"><button class="s" data-act="close">取消</button><button class="p" data-act="done">完成</button></div>', () => {
    const v = parseFloat($('sh-t').value);
    if (!isFinite(v) || v < 0 || v > 5) { toast('缓冲应在 0–5°C'); return false; }
    edit(w, d => { d.hyst = Math.round(v * 10); }); return true;
  });
  $('sh-t').step = '0.1';
}
function presetSheet(w){
  openSheet('<h3>' + NAME[w] + '预设</h3><div class="sub">选中后先填进来，看过没问题再点保存。</div><div class="plist">' +
    PRESETS[w].map((p, i) => '<button data-act="pick" data-i="' + i + '">' + esc(p.name) + '<span>' + esc(p.desc) + '</span></button>').join('') + '</div>' +
    '<div class="sbtns"><button class="s" data-act="close">取消</button></div>');
  SHEET.pick = i => { const p = PRESETS[w][i]; edit(w, d => { d.rows = p.rows.map(r => r.slice()); if (w !== 'ch') d.wd = p.wd; }); closeSheet(); toast('已填入「' + p.name + '」，记得保存'); };
}
function fuseSheet(){
  const fv = fuseVals(S.cf);
  const rb = int(cv(S.cf, 'REARM_TEMP')) / 10, rd = int(cv(S.cf, 'TDIE_REARM')) / 10;
  openSheet('<h3>保护</h3><div class="sub">优先级最高。电池超过上限：CPU、GPU 上限和充电全部交给系统；充电芯片超过上限：只把充电交给系统。降温后恢复。</div>' +
    '<div class="fld"><div class="fl">电池温度上限 (°C)，30–60</div>' + stepper('sh-b', fv.b.toFixed(1)) + '</div>' +
    '<div class="fld"><div class="fl">充电芯片温度上限 (°C)，60–125</div>' + stepper('sh-d', fv.d.toFixed(1)) + '</div>' +
    '<div class="hint">充电芯片（电荷泵）由充电本身加热，厂商上限 125°C。触发后电池降到 ' + rb.toFixed(1) + '°C、充电芯片降到 ' + rd.toFixed(1) + '°C 以下才恢复，所以上限要分别高于这两个温度。</div>' +
    '<div class="sbtns"><button class="s" data-act="close">取消</button><button class="p" data-act="done">保存</button></div>', async () => {
    const b = parseFloat($('sh-b').value), d = parseFloat($('sh-d').value);
    if (!isFinite(b) || !isFinite(d)) { toast('请输入数字'); return false; }
    if (b < 30 || b > 60) { toast('电池上限应在 30–60°C'); return false; }
    if (d < 60 || d > 125) { toast('充电芯片上限应在 60–125°C'); return false; }
    if (d <= b) { toast('充电芯片上限必须高于电池上限'); return false; }
    if (b <= rb) { toast('电池上限要高于恢复温度 ' + rb.toFixed(1) + '°C'); return false; }
    if (d <= rd) { toast('充电芯片上限要高于恢复温度 ' + rd.toFixed(1) + '°C'); return false; }
    try { const pend = await apply({ FUSE_TEMP: String(Math.round(b * 10)), TDIE_FUSE: String(Math.round(d * 10)) }); toast(saveText(true, '', pend) + '：电池 ' + b + '°C，充电芯片 ' + d + '°C'); }
    catch (e) { toast(saveText(false, e.message)); return false; }
    render(); return true;
  });
  $('sh-b').step = '0.5'; $('sh-d').step = '1';
}
function tjSheet(){
  const g = k => int(cv(S.cf, k));
  const rng = (id, lo, hi, st, v) => '<input type="range" id="' + id + '" min="' + lo + '" max="' + hi + '" step="' + st + '" value="' + v + '">';
  openSheet('<h3>芯片降频温度与保护</h3>' +
    '<div class="acts"><button class="chip" data-act="tjp" data-t="105" data-g="107">极限 105 / 107</button><button class="chip" data-act="tjp" data-t="100" data-g="103">均衡 100 / 103</button><button class="chip" data-act="tjp" data-t="95" data-g="100">系统默认 95 / 100</button></div>' +
    '<div class="fld"><div class="fl">到多少度开始降频<b id="sh-tl"></b></div>' + rng('sh-tt', 80, 105, 0.5, g('TJ_TARGET') / 1000) + '<div class="rl"><span>80°C</span><span>105°C 处理器上限</span></div></div>' +
    '<div class="fld"><div class="fl">超过多少度触发保护<b id="sh-gl"></b></div>' + rng('sh-tg', 81, 115, 0.5, g('TJ_GUARD') / 1000) + '<div class="rl"><span>81°C</span><span>115°C</span></div></div>' +
    '<div class="fld"><div class="fl">持续几秒才触发</div>' + stepper('sh-h', g('TJ_GUARD_HOLD')) + '</div>' +
    '<div class="fld"><div class="fl">降到多少度以下解除 (°C)</div>' + stepper('sh-r', (g('TJ_GUARD_REARM') / 1000).toFixed(1)) + '</div>' +
    '<div class="fld"><div class="fl">并保持几秒才解除</div>' + stepper('sh-c', g('TJ_GUARD_COOL')) + '</div>' +
    '<div class="sbtns"><button class="s" data-act="close">取消</button><button class="p" data-act="done">保存</button></div>', async () => {
    const t = parseFloat($('sh-tt').value), gd = parseFloat($('sh-tg').value), h = parseInt($('sh-h').value, 10), r = parseFloat($('sh-r').value), c = parseInt($('sh-c').value, 10);
    if (gd <= t) { toast('保护温度要高于降频温度'); return false; }
    if (!isFinite(r) || r < 60 || r >= gd) { toast('解除温度应在 60°C 以上，且低于保护温度'); return false; }
    if (!isFinite(h) || h < 2 || h > 60) { toast('触发秒数应在 2–60'); return false; }
    if (!isFinite(c) || c < 10 || c > 900) { toast('解除秒数应在 10–900'); return false; }
    const mc = v => String(Math.round(v * 1000));
    try { const pend = await apply({ TJ_TARGET: mc(t), TJ_GUARD: mc(gd), TJ_GUARD_HOLD: String(h), TJ_GUARD_REARM: mc(r), TJ_GUARD_COOL: String(c) }); toast(saveText(true, '', pend) + '：' + t + '°C 降频，' + gd + '°C 保护'); }
    catch (e) { toast(saveText(false, e.message)); return false; }
    render(); return true;
  });
  const upd = () => { $('sh-tl').textContent = parseFloat($('sh-tt').value).toFixed(1) + '°C'; $('sh-gl').textContent = parseFloat($('sh-tg').value).toFixed(1) + '°C'; };
  $('sh-tt').addEventListener('input', upd); $('sh-tg').addEventListener('input', upd); upd();
  $('sh-h').step = '1'; $('sh-c').step = '10'; $('sh-r').step = '0.5';
  SHEET.tjp = (t, g2) => { $('sh-tt').value = t; $('sh-tg').value = g2; upd(); };
}
async function logSheet(){
  openSheet('<h3>完整日志</h3><div class="sub">后台服务最近 120 行记录，最新在底部</div><pre class="log" id="sh-log">读取中</pre><div class="sbtns"><button class="s" data-act="close">关闭</button></div>');
  try { const t = await run(CTLQ + ' log 120'); const el = $('sh-log'); if (el) { el.textContent = t; el.scrollTop = el.scrollHeight; } }
  catch (e) { const el = $('sh-log'); if (el) el.textContent = e.message; }
}

// ==================== 事件分发 ====================
// 「完成」：onDone 通过且面板没被换掉才关闭
async function sheetDone(){ const s = SHEET; const ok = await s.onDone(); if (ok && SHEET === s) closeSheet(); }
// 面板里的按钮与加减；不归这里处理时返回 false
function sheetAct(a, act){
  if (act === 'close') closeSheet();
  else if (act === 'done' && SHEET) sheetDone();
  else if (act === 'delstep' && SHEET) SHEET.del();
  else if (act === 'pick' && SHEET) SHEET.pick(+a.dataset.i);
  else if (act === 'tjp' && SHEET) SHEET.tjp(+a.dataset.t, +a.dataset.g);
  else if (act === 'inc' || act === 'dec') bump(a.dataset.for, act === 'inc' ? 1 : -1);
  else return false;
  return true;
}
// 打开面板、保存与放弃
function pageAct(a, act, w){
  if (act === 'step') stepSheet(w, +a.dataset.i);
  else if (act === 'add') stepSheet(w, -1);
  else if (act === 'preset') presetSheet(w);
  else if (act === 'wd') wdSheet(w);
  else if (act === 'hyst') hystSheet(w);
  else if (act === 'fuse') fuseSheet();
  else if (act === 'tj') tjSheet();
  else if (act === 'log') logSheet();
  else if (act === 'save') save();
  else if (act === 'discard') discard();
}
document.addEventListener('click', async e => {
  const nb = e.target.closest('#nav button'); if (nb) { showTab(nb.dataset.tab); return; }
  const sw = e.target.closest('[data-sw]'); if (sw) { e.stopPropagation(); flip(sw.dataset.sw); return; }
  const a = e.target.closest('[data-act]');
  if (a) {
    const act = a.dataset.act, w = a.dataset.w;
    if (!sheetAct(a, act)) pageAct(a, act, w);
    return;
  }
  const go = e.target.closest('[data-go]'); if (go) showTab(go.dataset.go);
});

// ==================== 渲染 ====================
// 机身温度表盘
function bodyGauge(body, rtWd){
  gauge('g-body', { v: body, lo: 250, hi: Math.max(650, rtWd + 30), txt: body == null ? '—' : (body / 10).toFixed(1),
    ticks: [{ v: rtWd > 0 ? rtWd : null, g: true }], lv: margin(body, rtWd > 0 ? rtWd : 550),
    label: '机身', foot: rtWd > 0 ? (rtWd / 10).toFixed(0) + '°C 交给系统' : '表面估算' });
}
// 芯片温度表盘
function tjGauge(L, cc){
  const hold = L.tjs === 'armed';
  const tn = L.now == null ? null : L.now / 100, tg = hold ? L.tgt / 100 : 950, gg = L.own ? L.grd / 100 : null;
  gauge('g-tj', { v: tn, lo: 300, hi: 1150, txt: tn == null ? '—' : (tn / 10).toFixed(1),
    ticks: [{ v: tg }, { v: gg, g: true }], lv: L.tjs === 'guard' ? 'err' : (tn != null && tn >= tg - 30 ? 'warn' : ''),
    label: '芯片', foot: cc.s });
}
// 电池温度表盘
function batGauge(kv, bat, fz){
  gauge('g-bat', { v: bat, lo: 200, hi: Math.max(550, (fz || 0) + 20), txt: bat == null ? '—' : (bat / 10).toFixed(1),
    ticks: [{ v: fz, g: true }], lv: margin(bat, fz), label: '电池', foot: (kv.usb === '1' ? '充电中' : '未接电') });
}
// 保护卡片：进度条、一行的结构与两种常用徽标
const meter = (v, lo, lim, lv) => '<div class="meter' + (lv ? ' lv-' + lv : '') + '"><i style="width:' + (v == null || !lim ? 0 : clamp01((v - lo) / (lim - lo)) * 100).toFixed(1) + '%"></i></div>';
const row = (act, name, b, right, m) => '<div class="guard" data-act="' + act.split(':')[0] + '"' + (act.indexOf(':') > 0 ? ' data-w="' + act.split(':')[1] + '"' : '') + '><div class="gn">' + name + ' ' + badge(b) + '</div><div class="gr num">' + right + '</div>' + m + '</div>';
const armed = { cls: 'b-on', text: '监视中' }, off = { cls: 'b-off', text: '未开启' };
// 保护卡片：电池与充电芯片两行
function guardFuseRows(kv, conf, gl, tripped, src, bat, fz){
  const die = int(kv.tdie), dz = int(cv(conf, 'TDIE_FUSE'));
  let g = '';
  g += row('fuse', '电池', gl || (tripped && src !== 'tdie' ? { cls: 'b-err', text: '保护中' } : armed),
    '<b>' + fmtTemp(bat) + '</b> / ' + fmtTemp(fz), meter(bat, 200, fz, tripped && src !== 'tdie' ? 'err' : margin(bat, fz)));
  g += row('fuse', '充电芯片', gl || (tripped && src === 'tdie' ? { cls: 'b-err', text: '保护中' } : (die ? armed : { cls: 'b-off', text: '未充电' })),
    '<b>' + (die ? fmtTemp(die) : '—') + '</b> / ' + fmtTemp(dz), meter(die || null, 300, dz, margin(die, dz)));
  return g;
}
// 保护卡片：芯片一行
function guardTjRow(L, gl){
  let g = '';
  g += row('tj', '芯片', gl || (L.tjs === 'guard' ? { cls: 'b-err', text: '保护中' } : (L.own ? armed : off)),
    '<b>' + fmtMC(L.now) + '</b> / ' + (L.own ? fmtMC(L.grd) : '—'), meter(L.own ? L.now : null, 30000, L.grd, L.tjs === 'guard' ? 'err' : (L.now >= L.grd - 2000 ? 'err' : (L.now >= L.grd - 6000 ? 'warn' : ''))));
  return g;
}
// 保护卡片：CPU、GPU 上限过热交给系统两行
function guardWdRows(gl, body, rtWd, gWd, rtOn, gOn){
  let g = '';
  g += row('wd:rt', 'CPU 上限过热交给系统', gl || (rtOn && rtWd > 0 ? (body >= rtWd ? { cls: 'b-warn', text: '已交给系统' } : armed) : off),
    '<b>' + fmtTemp(body) + '</b> / ' + (rtWd > 0 ? fmtTemp(rtWd) : '—'), meter(rtOn && rtWd > 0 ? body : null, 250, rtWd, margin(body, rtWd)));
  if (gOn) g += row('wd:gpu', 'GPU 上限过热交给系统', gl || (gWd > 0 ? (body >= gWd ? { cls: 'b-warn', text: '已交给系统' } : armed) : off),
    '<b>' + fmtTemp(body) + '</b> / ' + (gWd > 0 ? fmtTemp(gWd) : '—'), meter(gWd > 0 ? body : null, 250, gWd, margin(body, gWd)));
  return g;
}
// 页脚：更新时间与机身各面温度
function renderFoot(kv){
  const DN = { F: '前', B: '后', L: '左', R: '右', T: '顶' };
  const dirs = (kv.dirs || '').replace(/([FBLRT]):(\d+)/g, (_, d, v) => DN[d] + ' ' + (v / 10).toFixed(1)).replace(/\s+(?=[前后左右顶])/g, ' · ');
  $('foot').innerHTML = esc(kv.ts ? '更新于 ' + (/(\d\d:\d\d:\d\d)/.exec(kv.ts) || ['', ''])[1] + ' · 每 5 秒刷新' : '') + (dirs ? '<span class="dirs">机身各面 ' + esc(dirs) + '</span>' : '');
}
// 芯片页
function renderChipPage(kv, conf, L, gl){
  $('c-layer-b').innerHTML = badge(L.layerBadge); $('c-layer').textContent = L.layerLine;
  $('c-gs-b').innerHTML = badge(L.gBadge); $('c-gs').textContent = L.gLine;
  setSw('TJ_LAYER', cv(conf, 'TJ_LAYER') === '1', cv(conf, 'ENABLE') !== '1');
  setSw('GPU_STOCK_OFF', L.gOff, cv(conf, 'TJ_LAYER') !== '1' || cv(conf, 'ENABLE') !== '1');
  $('c-cs-b').innerHTML = badge(L.cBadge); $('c-cs').textContent = L.cLine;
  setSw('CHG_STOCK_OFF', L.cOff, cv(conf, 'TJ_LAYER') !== '1' || cv(conf, 'ENABLE') !== '1');
  setSw('FUSE_CPU_KEEP', cv(conf, 'FUSE_CPU_KEEP') === '1');
  $('fk-s').textContent = cv(conf, 'FUSE_CPU_KEEP') === '1' ? '电池超过保护温度时只把充电交给系统，CPU/GPU 上限保留' : '电池超过保护温度时 CPU/GPU 上限和充电全部交给系统，系统会把 CPU 压到约 1 GHz 直到恢复';
  $('c-tjstate').innerHTML = badge(gl || L.tjBadge);
  $('c-tjmax').textContent = fmtMC(L.now);
  const lo = 30000, hi = 115000, p = v => (clamp01((v - lo) / (hi - lo)) * 100).toFixed(1) + '%';
  $('th-fill').style.width = L.now == null ? '0' : p(L.now);
  $('th-f').style.left = p(95000);
  const showT = L.own && L.tgt !== 95000;
  $('th-t').style.display = showT ? '' : 'none'; if (showT) { $('th-t').style.left = p(L.tgt); $('th-t').firstChild.textContent = '降频 ' + (L.tgt / 1000).toFixed(0); }
  $('th-g').style.display = L.own ? '' : 'none'; if (L.own) { $('th-g').style.left = p(L.grd); $('th-g').firstChild.textContent = '保护 ' + (L.grd / 1000).toFixed(0); }
  const want = L.tjs === 'armed' ? L.tgt : 95000;
  const cell = (id, v, isDtj) => { const n = int(v), el = $(id);
    el.textContent = n == null ? '—' : (isDtj ? String(n) : fmtMC(n));
    el.className = 'sv num' + (n == null ? '' : ((isDtj && L.dtjBad) ? ' bad' : (L.own && n === want ? ' okc' : ''))); };
  $('c-trips').innerHTML = badge(tripLabel(kv));
  cell('c-dyntj', kv.dyntj, true); cell('c-hw', kv.hwtrip); cell('c-gt', kv.gpu_trip);
  $('c-bind').innerHTML = (kv.nolimit_bind || '0') !== '0' ? badge({ cls: 'b-warn', text: '有（如 Scene）' }) : badge({ cls: 'b-on', text: '没有' });
  $('c-tgt').textContent = fmtMC(cv(conf, 'TJ_TARGET'));
  $('c-grd').textContent = '超过 ' + fmtMC(cv(conf, 'TJ_GUARD')) + ' 持续 ' + cv(conf, 'TJ_GUARD_HOLD') + ' 秒';
  $('c-rearm').textContent = '低于 ' + fmtMC(cv(conf, 'TJ_GUARD_REARM')) + ' 保持 ' + cv(conf, 'TJ_GUARD_COOL') + ' 秒';
}
// 性能页：CPU 上限卡片
function renderRtCard(kv, gl, trB, rtOn){
  $('b-rt').innerHTML = badge(gl || (trB && rtOn ? { cls: 'b-err', text: '保护中，交给系统' } : (kv.rt_active === '1' ? { cls: 'b-on', text: '封顶中' } : (rtOn ? { cls: 'b-off', text: '未到温度' } : { cls: 'b-off', text: '关闭' }))));
  const p6 = int(kv.p6_max);
  $('rt-live').innerHTML = '测量：性能核上限 <b>' + (kv.p0_max ? cpuG(int(kv.p0_max)) : '—') + '</b> GHz · 超大核上限 <b>' + (p6 ? cpuG(p6) : '—') + '</b> GHz';
}
// 性能页：GPU 上限卡片
function renderGpuCard(kv, L, gl, trB, gOn){
  $('b-gpu').innerHTML = badge(gl || (trB && gOn ? { cls: 'b-err', text: '保护中，交给系统' } : (kv.gpu_active === '1' ? { cls: 'b-on', text: '封顶中' } : (gOn ? { cls: 'b-off', text: '未到温度' } : { cls: 'b-off', text: '关闭' }))));
  $('gpu-live').innerHTML = '测量：GPU 上限 <b>' + (kv.gpu_max ? gpuMHz(int(kv.gpu_max)) : '—') + '</b> · ' + (kv.gpu_active === '1' ? '模块控制' : '系统控制') + (L.gRemoved ? '，系统不再插手' : '');
}
// 性能页：超大核最高两档
function renderBoost(kv, conf){
  const bEna = cv(conf, 'BOOST_ENABLE') === '1', bNow = (kv.boost || '').trim();
  $('boost-s').textContent = (bNow === '0' ? '已关闭，超大核最高 4396.8 MHz' : (bNow === '1' ? '已开启，超大核最高 4608.0 MHz' : '—')) +
    ((bEna && bNow === '0') ? '（设置是开，但被其他软件关了）' : ((!bEna && bNow === '1') ? '（设置是关，还没生效）' : ''));
}
// 充电页
function renderChargePage(kv, L, gl, ch){
  setSw('CHARGE_ENABLE', ch.on);
  $('chg-b').innerHTML = badge(gl || ch.badge);
  $('chg-bat').textContent = fmtTemp(kv.batt);
  $('chg-die').textContent = int(kv.tdie) ? fmtTemp(kv.tdie) : '—';
  $('chg-body').textContent = fmtTemp(kv.body);
  $('chg-mod').textContent = gl ? gl.text : ch.mod;
  $('chg-sys').textContent = gl ? '—' : ch.sys;
  $('chg-meas').textContent = gl ? '—' : ch.meas;
  $('chg-note').textContent = gl ? '' : ch.note;
  $('chg-cs-b').innerHTML = badge(L.cBadge); $('chg-cs').textContent = L.cLine;
  $('b-ch').innerHTML = badge(gl || (ch.on ? ch.badge : { cls: 'b-off', text: '关闭' }));
  $('ch-live').textContent = ch.on ? '按电池温度封顶充电电流' : '已关闭，充电交给系统';
  renderCurve('ch');
}
function render(){
  const kv = S.st, conf = S.cf, nowSec = Date.now() / 1000;
  const alive = S.meta.alive === '1';
  $('aliveDot').className = 'dot ' + (alive ? 'ok' : 'err');
  $('aliveTx').textContent = alive ? '后台运行中' : '后台未运行';
  $('ver').textContent = S.meta.version || '版本未知';
  const L = layerInfo(S), gl = liveBlock(S, nowSec);
  const h = heroState(S, nowSec);
  $('hero').className = 'hero st-' + h.lv;
  $('heroT').textContent = h.title; $('heroS').textContent = h.sub;
  setSw('ENABLE', cv(conf, 'ENABLE') === '1');

  const body = int(kv.body), rtWd = int(cv(conf, 'RUNTIME_WITHDRAW')) || 0;
  bodyGauge(body, rtWd);
  const cc = chipCard(L, gl);
  tjGauge(L, cc);
  const bat = int(kv.batt), fz = int(cv(conf, 'FUSE_TEMP'));
  batGauge(kv, bat, fz);

  const mode = (kv.mode || '').trim(), tripped = mode === 'TRIPPED', src = (kv.trip_src || '').trim();
  let g = '';
  g += guardFuseRows(kv, conf, gl, tripped, src, bat, fz);
  g += guardTjRow(L, gl);
  const gWd = int(cv(conf, 'GPU_WITHDRAW')) || 0, rtOn = cv(conf, 'RUNTIME_ENABLE') === '1', gOn = cv(conf, 'GPU_ENABLE') === '1';
  g += guardWdRows(gl, body, rtWd, gWd, rtOn, gOn);
  $('guards').innerHTML = g;

  $('m-chip').textContent = cc.v; $('m-chip-b').innerHTML = badge(cc.b); $('m-chip-s').textContent = cc.s;
  const uc = cpuCard(S, gl), gc = gpuCard(S, L, gl);
  $('m-cpu').textContent = uc.v; $('m-cpu-b').innerHTML = badge(uc.b); $('m-cpu-s').textContent = uc.s;
  $('m-gpu').textContent = gc.v; $('m-gpu-b').innerHTML = badge(gc.b); $('m-gpu-s').textContent = gc.s;
  const ch = chargeView(S);
  $('m-chg').textContent = gl ? '—' : ch.short; $('m-chg-b').innerHTML = badge(gl || { cls: ch.badge.cls, text: ch.word });
  $('m-chg-s').textContent = gl ? gl.text : '电池 ' + fmtTemp(kv.batt);

  renderFoot(kv);

  renderChipPage(kv, conf, L, gl);

  // 性能页
  const trB = tripped && src === 'batt';
  setSw('RUNTIME_ENABLE', rtOn); setSw('GPU_ENABLE', gOn); setSw('BOOST_ENABLE', cv(conf, 'BOOST_ENABLE') === '1');
  renderRtCard(kv, gl, trB, rtOn);
  renderGpuCard(kv, L, gl, trB, gOn);
  renderBoost(kv, conf);
  renderCurve('rt'); renderCurve('gpu');

  renderChargePage(kv, L, gl, ch);
  renderSavebar();
}
function renderEvents(){
  const ev = parseEvents(LOGTXT, 8);
  const today = (/\d{4}-(\d\d-\d\d)/.exec(S.st.ts || '') || ['', ''])[1];
  $('events').innerHTML = ev.length ? ev.map(e => '<div class="ev k-' + (e.kind || 'n') + '"><time class="num">' + (e.date === today ? e.time : e.date) + '</time><span class="ed"></span><span class="em">' +
    esc(e.text) + (e.extra ? ' <span class="ex">' + esc(e.extra) + '</span>' : '') + '</span></div>').join('') : '<div class="empty">还没有记录</div>';
}
async function loadLog(){
  try { LOGTXT = await run(CTLQ + ' log 80'); LAST_LOG = Date.now(); renderEvents(); } catch (e) { /* 只影响事件列表：保持原样，LAST_LOG 不更新，停在总览时下次 refresh 再读；桥接故障由 snapshot 的错误框提示 */ }
}
// 一次 snapshot 取全部：状态、配置与哈希来自同一时刻
async function refresh(){
  try { S = parseSnapshot(await run(CTLQ + ' snapshot')); clearErr(); }
  catch (e) { showErr('snapshot: ' + e.message); S.meta.alive = '0'; }
  render();
  if ($('pg-ov').classList.contains('on') && Date.now() - LAST_LOG > 9000) loadLog();
}
async function loadDefaults(){
  try { CONF_DEFAULT = parseDefaults(await run(CTLQ + ' defaults')); } catch (e) { showErr('defaults: ' + e.message); }
}

(async () => {
  try { const t = localStorage.getItem('xtc_tab'); if (t && $('pg-' + t)) showTab(t); } catch (e) { /* 存储不可用时停在默认的总览页 */ }
  await loadDefaults(); await refresh(); loadLog();
})();
setInterval(() => { if (!document.hidden && !APPLYING) refresh(); }, 5000);
