// 渲染：把快照与推导层的视图模型填进页面。不做判断，判断都在 pure.js。
// 每个函数只用 setText / setHtml / setAttr 写入：内容没变就不动节点。

// ==================== 总览 ====================
// 机身温度表盘
function bodyGauge(body, rtWd){
  gauge('g-body', { v: body, lo: 250, hi: Math.max(650, rtWd + 30), txt: body == null ? '—' : (body / 10).toFixed(1),
    ticks: [{ v: rtWd > 0 ? rtWd : null, g: true }], lv: margin(body, rtWd > 0 ? rtWd : 550),
    label: '机身', foot: rtWd > 0 ? (rtWd / 10).toFixed(0) + '°C 交给系统' : '表面估算', page: 'perf' });
}
// 芯片温度表盘
function tjGauge(L, cc){
  const hold = L.tjs === 'armed';
  const tn = L.now == null ? null : L.now / 100, tg = hold ? L.tgt / 100 : 950, gg = L.own ? L.grd / 100 : null;
  gauge('g-tj', { v: tn, lo: 300, hi: 1150, txt: tn == null ? '—' : (tn / 10).toFixed(1),
    ticks: [{ v: tg }, { v: gg, g: true }], lv: L.tjs === 'guard' ? 'err' : (tn != null && tn >= tg - 30 ? 'warn' : ''),
    label: '芯片', foot: cc.s, page: 'perf' });
}
// 电池温度表盘
function batGauge(kv, bat, fz){
  gauge('g-bat', { v: bat, lo: 200, hi: Math.max(550, (fz || 0) + 20), txt: bat == null ? '—' : (bat / 10).toFixed(1),
    ticks: [{ v: fz, g: true }], lv: margin(bat, fz), label: '电池', foot: (kv.usb === '1' ? '充电中' : '未接电'), page: 'chg' });
}
// 保护卡片：进度条、一行的结构与两种常用徽标。行是按钮，名字把名称、状态、现在与上限写全。
const meter = (v, lo, lim, lv) => '<span class="meter' + (lv ? ' lv-' + lv : '') + '"><i style="width:' + (v == null || !lim ? 0 : clamp01((v - lo) / (lim - lo)) * 100).toFixed(1) + '%"></i></span>';
// what：现在这个读数是什么的温度；name 与它不同的时候（CPU / GPU 上限两行看的是机身温度）名字里写明
function guardRow(act, name, what, b, nowTxt, limTxt, m){
  const a = act.split(':');
  const label = name + '保护：' + b.text + '，' + (what === name ? '' : what) + '现在 ' + nowTxt + '，上限 ' + limTxt + '。点按调整';
  return '<button class="item guard" data-act="' + a[0] + '"' + (a[1] ? ' data-w="' + a[1] + '"' : '') + ' aria-label="' + esc(label) + '"><span class="it-tx"><span class="it-t">' + esc(name) + badge(b) + '</span></span>' +
    '<span class="it-v num"><b>' + nowTxt + '</b> / ' + limTxt + '</span>' + icon('Next', 'chev') + m + '</button>';
}
const ARMED = { cls: 'b-on', text: '监视中' }, OFF = { cls: 'b-off', text: '未开启' }, TRIP = { cls: 'b-err', text: '保护中' };
// 保护卡片：电池与充电芯片两行
function guardFuseRows(kv, conf, gl, tripped, src, bat, fz){
  const die = int(kv.tdie), dz = int(cv(conf, 'TDIE_FUSE'));
  const batTrip = tripped && src !== 'tdie', dieTrip = tripped && src === 'tdie';
  return guardRow('fuse', '电池', '电池', gl || (batTrip ? TRIP : ARMED), fmtTemp(bat), fmtTemp(fz), meter(bat, 200, fz, batTrip ? 'err' : margin(bat, fz))) +
    guardRow('fuse', '充电芯片', '充电芯片', gl || (dieTrip ? TRIP : (die ? ARMED : { cls: 'b-off', text: '未充电' })), die ? fmtTemp(die) : '—', fmtTemp(dz), meter(die || null, 300, dz, margin(die, dz)));
}
// 保护卡片：芯片一行
function guardTjRow(L, gl){
  const lv = L.tjs === 'guard' || L.now >= L.grd - 2000 ? 'err' : (L.now >= L.grd - 6000 ? 'warn' : '');
  return guardRow('tj', '芯片', '芯片', gl || (L.tjs === 'guard' ? TRIP : (L.own ? ARMED : OFF)), fmtMC(L.now), L.own ? fmtMC(L.grd) : '—', meter(L.own ? L.now : null, 30000, L.grd, lv));
}
// 保护卡片：CPU、GPU 上限过热交给系统两行
function guardWdRow(w, gl, body, wd, on){
  const b = gl || (on && wd > 0 ? (body >= wd ? { cls: 'b-warn', text: '已交给系统' } : ARMED) : OFF);
  return guardRow('wd:' + w, NAME[w], '机身', b, fmtTemp(body), wd > 0 ? fmtTemp(wd) : '—', meter(on && wd > 0 ? body : null, 250, wd, margin(body, wd)));
}
function renderGuards(kv, conf, L, gl, body, bat, fz){
  const tripped = (kv.mode || '').trim() === 'TRIPPED', src = (kv.trip_src || '').trim();
  const rtWd = int(cv(conf, 'RUNTIME_WITHDRAW')) || 0, gWd = int(cv(conf, 'GPU_WITHDRAW')) || 0;
  let g = guardFuseRows(kv, conf, gl, tripped, src, bat, fz) + guardTjRow(L, gl);
  g += guardWdRow('rt', gl, body, rtWd, cv(conf, 'RUNTIME_ENABLE') === '1');
  if (cv(conf, 'GPU_ENABLE') === '1') g += guardWdRow('gpu', gl, body, gWd, true);
  setHtml($('guards'), g);
}
// 「现在」四行：值、徽标、说明；名字把这三样连同去向写全
const MOD_TITLE = { chip: '芯片降频温度', cpu: 'CPU 上限', gpu: 'GPU 上限', chg: '充电' };
function modRow(k, c){
  setText($('m-' + k), c.v); setHtml($('m-' + k + '-b'), badge(c.b)); setText($('m-' + k + '-s'), c.s);
  // 值、徽标、说明里重复的只说一次（未接电时三处可能是同一个词）
  const said = [c.v, c.b.text, c.s].filter((t, i, a) => t && t !== '—' && a.indexOf(t) === i);
  setAttr($('mod-' + k), 'aria-label', MOD_TITLE[k] + ' ' + (said.join('，') || '—') + '。打开' + (k === 'chg' ? '充电' : '性能') + '页');
}
// 页脚：更新时间与机身各面温度
function renderFoot(kv){
  const DN = { F: '前', B: '后', L: '左', R: '右', T: '顶' };
  const dirs = (kv.dirs || '').replace(/([FBLRT]):(\d+)/g, (_, d, v) => DN[d] + ' ' + (v / 10).toFixed(1)).replace(/\s+(?=[前后左右顶])/g, ' · ');
  setHtml($('foot'), esc(kv.ts ? '更新于 ' + (/(\d\d:\d\d:\d\d)/.exec(kv.ts) || ['', ''])[1] + ' · 每 5 秒刷新' : '') + (dirs ? '<span class="dirs">机身各面 ' + esc(dirs) + '</span>' : ''));
}
function renderOverview(kv, conf, L, gl, nowSec){
  const h = heroState(S, nowSec);
  setCls($('hero'), 'hero st-' + h.lv);
  setText($('heroT'), h.title); setText($('heroS'), h.sub);
  setSw('ENABLE', cv(conf, 'ENABLE') === '1');
  const body = int(kv.body), bat = int(kv.batt), fz = int(cv(conf, 'FUSE_TEMP'));
  const cc = chipCard(L, gl), ch = chargeView(S);
  bodyGauge(body, int(cv(conf, 'RUNTIME_WITHDRAW')) || 0);
  tjGauge(L, cc);
  batGauge(kv, bat, fz);
  renderGuards(kv, conf, L, gl, body, bat, fz);
  setSw('FUSE_CPU_KEEP', cv(conf, 'FUSE_CPU_KEEP') === '1');
  setText($('fk-s'), cv(conf, 'FUSE_CPU_KEEP') === '1' ? '电池超过保护温度时只把充电交给系统，CPU/GPU 上限保留' : '电池超过保护温度时 CPU/GPU 上限和充电全部交给系统，系统会把 CPU 压到约 1 GHz 直到恢复');
  modRow('chip', cc);
  modRow('cpu', cpuCard(S, gl));
  modRow('gpu', gpuCard(S, L, gl));
  modRow('chg', { v: gl ? '—' : ch.short, b: gl || { cls: ch.badge.cls, text: ch.word }, s: gl ? gl.text : '电池 ' + fmtTemp(kv.batt) });
  renderFoot(kv);
}
function renderEvents(){
  const ev = parseEvents(LOGTXT, 8);
  const today = (/\d{4}-(\d\d-\d\d)/.exec(S.st.ts || '') || ['', ''])[1];
  setHtml($('events'), ev.length ? ev.map(e => '<div class="item ev k-' + (e.kind || 'n') + '" role="listitem"><time class="num">' + (e.date === today ? e.time : e.date) + '</time><span class="ed" aria-hidden="true"></span><span class="em">' +
    esc(e.text) + (e.extra ? ' <span class="ex">' + esc(e.extra) + '</span>' : '') + '</span></div>').join('') : '<div class="empty" role="listitem">还没有记录</div>');
}

// ==================== 芯片温控（性能页第一节）与两个配置层开关（GPU 卡片、充电页） ====================
function renderLayerSwitches(conf, L){
  const off = cv(conf, 'ENABLE') !== '1', noLayer = cv(conf, 'TJ_LAYER') !== '1' || off;
  setHtml($('c-layer-b'), badge(L.layerBadge)); setText($('c-layer'), L.layerLine);
  setHtml($('c-gs-b'), badge(L.gBadge)); setText($('c-gs'), L.gLine);
  setHtml($('c-cs-b'), badge(L.cBadge)); setText($('c-cs'), L.cLine);
  setSw('TJ_LAYER', cv(conf, 'TJ_LAYER') === '1', off);
  setSw('GPU_STOCK_OFF', L.gOff, noLayer);
  setSw('CHG_STOCK_OFF', L.cOff, noLayer);
}
// 芯片温度条：填充、系统 95 / 降频 / 保护三个标记，读数同步到 role=meter 的属性
function renderThermo(L){
  const lo = 30000, hi = 115000, p = v => (clamp01((v - lo) / (hi - lo)) * 100).toFixed(1) + '%';
  $('th-fill').style.width = L.now == null ? '0' : p(L.now);
  $('th-f').style.left = p(95000);
  const showT = L.own && L.tgt !== 95000;
  $('th-t').hidden = !showT;
  if (showT) { $('th-t').style.left = p(L.tgt); setText($('th-t').firstChild, '降频 ' + (L.tgt / 1000).toFixed(0)); }
  $('th-g').hidden = !L.own;
  if (L.own) { $('th-g').style.left = p(L.grd); setText($('th-g').firstChild, '保护 ' + (L.grd / 1000).toFixed(0)); }
  const th = $('thermo');
  if (L.now == null) th.removeAttribute('aria-valuenow'); else setAttr(th, 'aria-valuenow', (L.now / 1000).toFixed(1));
  setAttr(th, 'aria-valuetext', (L.now == null ? '读不到' : fmtMC(L.now)) + '；系统默认 95°C 降频' + (showT ? '，模块设定 ' + fmtMC(L.tgt) + ' 降频' : '') + (L.own ? '，' + fmtMC(L.grd) + ' 触发保护' : ''));
}
// 降频点读数：按设定生效为绿色，dynamic_tj 越界为红色
function renderTripCells(kv, L){
  const want = L.tjs === 'armed' ? L.tgt : 95000;
  const cell = (id, v, isDtj) => {
    const n = int(v), el = $(id), [text, cls] = tripCell(n, isDtj, L, want);
    setText(el, text);
    setCls(el, cls);
  };
  cell('c-dyntj', kv.dyntj, true); cell('c-hw', kv.hwtrip); cell('c-gt', kv.gpu_trip);
}
// 一格读数的 [文字, class]：dynamic_tj 显示原值、越界标红；其余显示温度，模块接管且等于 want 时标绿
function tripCell(n, isDtj, L, want){
  const text = n == null ? '—' : (isDtj ? String(n) : fmtMC(n));
  const mark = n == null ? '' : ((isDtj && L.dtjBad) ? ' bad' : (L.own && n === want ? ' okc' : ''));
  return [text, (isDtj ? 'num' : 'sv num') + mark];
}
function renderChipSection(kv, conf, L, gl){
  renderLayerSwitches(conf, L);
  setHtml($('c-tjstate'), badge(gl || L.tjBadge));
  setText($('c-tjmax'), fmtMC(L.now));
  renderThermo(L);
  renderTripCells(kv, L);
  setHtml($('c-trips'), badge(tripLabel(kv)));
  setHtml($('c-bind'), (kv.nolimit_bind || '0') !== '0' ? badge({ cls: 'b-warn', text: '有' }) : badge({ cls: 'b-on', text: '没有' }));
  setText($('c-tgt'), fmtMC(cv(conf, 'TJ_TARGET')));
  setText($('c-grd'), '超过 ' + fmtMC(cv(conf, 'TJ_GUARD')) + ' 持续 ' + cv(conf, 'TJ_GUARD_HOLD') + ' 秒');
  setText($('c-rearm'), '低于 ' + fmtMC(cv(conf, 'TJ_GUARD_REARM')) + ' 保持 ' + cv(conf, 'TJ_GUARD_COOL') + ' 秒');
}

// ==================== 性能 ====================
// CPU / GPU 卡片标题旁的徽标
function capBadge(gl, trB, on, active){
  if (gl) return gl;
  if (trB && on) return { cls: 'b-err', text: '保护中，交给系统' };
  if (active) return { cls: 'b-on', text: '封顶中' };
  return on ? { cls: 'b-off', text: '未到温度' } : { cls: 'b-off', text: '关闭' };
}
// 「超大核最高两档」开关下的说明：现在的实际状态，以及它与设置不一致时的原因
function boostLine(conf, kv){
  const on = cv(conf, 'BOOST_ENABLE') === '1', now = (kv.boost || '').trim();
  const state = now === '0' ? '已关闭，超大核最高 4396.8 MHz' : (now === '1' ? '已开启，超大核最高 4608.0 MHz' : '—');
  if (on && now === '0') return state + '（设置是开，但被其他软件关了）';
  if (!on && now === '1') return state + '（设置是关，还没生效）';
  return state;
}
function renderPerfPage(kv, conf, L, gl){
  // 电池保护中且没有选择保留上限：CPU、GPU 上限已交给系统（与总览的 cpuCard / gpuCard 同一个判断）
  const trB = (kv.mode || '').trim() === 'TRIPPED' && (kv.trip_src || '').trim() === 'batt' && cv(conf, 'FUSE_CPU_KEEP') !== '1';
  const rtOn = cv(conf, 'RUNTIME_ENABLE') === '1', gOn = cv(conf, 'GPU_ENABLE') === '1';
  const ghz = v => (int(v) ? cpuG(int(v)) : '—');
  setSw('RUNTIME_ENABLE', rtOn); setSw('GPU_ENABLE', gOn); setSw('BOOST_ENABLE', cv(conf, 'BOOST_ENABLE') === '1');
  setHtml($('b-rt'), badge(capBadge(gl, trB, rtOn, kv.rt_active === '1')));
  setText($('rt-live'), '实测上限：性能核 ' + ghz(kv.p0_max) + ' · 超大核 ' + ghz(kv.p6_max) + ' GHz');
  setHtml($('b-gpu'), badge(capBadge(gl, trB, gOn, kv.gpu_active === '1')));
  setText($('gpu-live'), '实测上限：' + (kv.gpu_max ? gpuMHz(int(kv.gpu_max)) : '—') + ' · ' + (kv.gpu_active === '1' ? '模块控制' : '系统控制') + (L.gRemoved ? '，系统不再插手' : ''));
  setText($('boost-s'), boostLine(conf, kv));
  renderCurve('rt'); renderCurve('gpu');
}

// ==================== 曲线（性能页两条、充电页一条） ====================
// 一档：按钮。可见文字是「≤ 温度」加内容；名字另写全（哪条曲线第几档、管到几度、内容、现在是否落在这一档）。
function stepRow(w, r, i, isCur, fq){
  // 两项单位相同时只在末尾写一次，窄屏上一行放得下
  const parts = stepParts(w, r, fq), unit = / GHz$/;
  const sameUnit = parts.length === 2 && unit.test(parts[0][1]) && unit.test(parts[1][1]);
  const html = parts.map((p, j) => (p[0] ? p[0] + ' ' : '') + '<b' + (w === 'rt' ? ' class="c' + j + '"' : '') + '>' + esc(sameUnit && j === 0 ? p[1].replace(unit, '') : p[1]) + '</b>').join(' · ');
  const name = NAME[w] + '第 ' + (i + 1) + ' 档：' + fmtTemp(r[0]) + ' 及以下，' + stepPlain(w, r, fq) + (isCur ? '。现在的温度落在这一档' : '');
  return '<button class="item step' + (isCur ? ' cur' : '') + '" data-act="step" data-w="' + w + '" data-i="' + i + '"' + (isCur ? ' aria-current="true"' : '') + ' aria-label="' + esc(name) + '">' +
    '<span class="st num">≤ ' + (r[0] / 10).toFixed(1) + '°C</span><span class="sd num">' + html + '</span>' + icon('Next', 'chev') + '</button>';
}
function renderCurve(w){
  const d = curDraft(w), now = nowOf(w), fq = F(), k = upperStep(d.rows, now);
  setHtml($('chart-' + w), chartSvg(w, d));
  setAttr($('chart-' + w), 'aria-label', curveSummary(w, d, now, fq));
  setHtml($('steps-' + w), d.rows.length ? d.rows.map((r, i) => stepRow(w, r, i, i === k, fq)).join('') : '<div class="empty">还没有档位，点下面的「添加一档」</div>');
  if (w === 'ch') setText($('ch-first'), firstStepLine(d.rows));
  else {
    const t = d.wd > 0 ? (d.wd / 10).toFixed(1) + '°C 起' : '不交给系统';
    setText($('wd-' + w), t); setAttr($('row-wd-' + w), 'aria-label', NAME[w] + '：过热时交给系统，' + t);
  }
  const h = (d.hyst / 10).toFixed(1) + '°C';
  setText($('hyst-' + w), h); setAttr($('row-hyst-' + w), 'aria-label', NAME[w] + '：降温缓冲 ' + h);
}

// ==================== 充电 ====================
function renderChargePage(kv, gl){
  const ch = chargeView(S);
  setSw('CHARGE_ENABLE', ch.on);
  setHtml($('chg-b'), badge(gl || ch.badge));
  setText($('chg-bat'), fmtTemp(kv.batt));
  setText($('chg-die'), int(kv.tdie) ? fmtTemp(kv.tdie) : '—');
  setText($('chg-body'), fmtTemp(kv.body));
  setText($('chg-mod'), gl ? gl.text : ch.mod);
  setText($('chg-sys'), gl ? '—' : ch.sys);
  setText($('chg-meas'), gl ? '—' : ch.meas);
  const note = gl ? '' : ch.note;
  setText($('chg-note'), note); $('chg-note').hidden = !note;
  setHtml($('b-ch'), badge(gl || (ch.on ? ch.badge : { cls: 'b-off', text: '关闭' })));
  setText($('ch-live'), ch.on ? (gl ? gl.text : '现在：' + ch.badge.text) : '已关闭，充电交给系统');
  renderCurve('ch');
}

// ==================== 全页 ====================
function render(){
  const kv = S.st, conf = S.cf, nowSec = Date.now() / 1000;
  const alive = S.meta.alive === '1';
  setCls($('aliveDot'), 'dot ' + (alive ? 'ok' : 'err'));
  setText($('aliveTx'), alive ? '后台运行中' : '后台未运行');
  setAttr($('alive'), 'aria-label', '后台服务：' + (alive ? '运行中' : '未运行'));
  setText($('ver'), S.meta.version || '未知');
  const L = layerInfo(S), gl = liveBlock(S, nowSec);
  renderOverview(kv, conf, L, gl, nowSec);
  renderChipSection(kv, conf, L, gl);
  renderPerfPage(kv, conf, L, gl);
  renderChargePage(kv, gl);
  renderSavebar();
}
