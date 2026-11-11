// 由 index.html 在 pure.js 之后加载：桥接、状态、开关、仪表、曲线图与草稿。
const CTL = '/data/adb/modules/xiaomi17_charge_thermal/ctl.sh';
const CTLQ = "sh '" + CTL + "'";

// ==================== 桥接 ====================
// KernelSU WebUI 的 exec 是回调式：ksu.exec(command, optionsJsonString, callbackName)，
// window[callbackName] = (errno, stdout, stderr)。window.ksu 必须调用时再取。
function run(cmd){
  return new Promise((resolve, reject) => {
    const k = window.ksu;
    if (!k || typeof k.exec !== 'function') { reject(new Error('KernelSU WebUI 接口不可用（请从 KernelSU 管理器的模块页面打开本页）')); return; }
    let done = false, timer = null;
    const cb = 'ksu_cb_' + Date.now() + '_' + Math.floor(Math.random() * 1e6);
    const finish = (ok, val) => {
      if (done) return; done = true;
      if (timer) clearTimeout(timer);
      try { delete window[cb]; } catch (e) { /* 删不掉只是留下回调名：done 已置位，迟到的回调进 finish 直接返回 */ }
      ok ? resolve(val) : reject(val instanceof Error ? val : new Error(String(val)));
    };
    const fromJson = raw => {
      try {
        const o = JSON.parse(raw);
        if (o && typeof o.errno === 'number' && o.errno !== 0) finish(false, new Error(String(o.stderr || o.stdout || '').trim() || ('退出码 ' + o.errno)));
        else finish(true, (o && o.stdout) || '');
        return true;
      } catch (e) { return false; }
    };
    window[cb] = (code, out, err) => {
      const bad = !!code && code !== 0 && code !== '0';
      // 失败原因优先取 stderr，其次 stdout（ctl.sh 的拒绝原因走 stdout）
      if (bad) finish(false, new Error((err || '').trim() || (out || '').trim() || ('退出码 ' + code))); else finish(true, out || '');
    };
    timer = setTimeout(() => finish(false, new Error('命令超时：' + cmd.slice(0, 60))), 15000);
    let ret;
    try { ret = k.exec(cmd, '{}', cb); } catch (e) { finish(false, e); return; }
    if (ret && typeof ret.then === 'function') ret.then(r => { if (!fromJson(r)) finish(true, String(r == null ? '' : r)); }).catch(e => finish(false, e));
    else if (typeof ret === 'string' && ret.charAt(0) === '{') fromJson(ret);
  });
}
// 单引号包住每个 KEY=VALUE：ctl.sh 已拒绝引号、$、反引号、反斜杠与换行，这里再过一次
function shq(s){ if (/['"$`\\\n\r]/.test(s)) throw new Error('含非法字符'); return "'" + s + "'"; }
// 并发规则只有一条：同一时刻只有一个 apply；snapshot 随时可读
let APPLYING = false;
async function apply(kv){
  if (APPLYING) throw new Error('正在保存，请稍候');
  APPLYING = true;
  try {
    const args = Object.keys(kv).map(k => shq(k + '=' + kv[k])).join(' ');
    await run(CTLQ + ' apply ' + args);
    await refresh();
    return pending(S);
  } finally { APPLYING = false; }
}

// ==================== 状态 ====================
const $ = id => document.getElementById(id);
const esc = s => String(s == null ? '' : s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const badge = b => '<span class="badge ' + b.cls + '">' + esc(b.text) + '</span>';
const clamp01 = x => Math.max(0, Math.min(1, x));
function toast(msg){ const t = $('toast'); t.textContent = msg; t.classList.add('show'); clearTimeout(t._h); t._h = setTimeout(() => t.classList.remove('show'), 3000); }
function showErr(msg){ $('errtext').textContent = msg; $('errbox').style.display = 'block'; }
function clearErr(){ $('errbox').style.display = 'none'; }

let S = { meta: {}, st: {}, cf: {}, fq: {} };   // 最近一次快照
let LOGTXT = '', LAST_LOG = 0;
const D = { rt: null, gpu: null, ch: null };     // 曲线草稿；null = 与配置一致
const NAME = { rt: 'CPU 上限', gpu: 'GPU 上限', ch: '充电曲线' };

// ==================== 页面切换 ====================
function showTab(name){
  document.querySelectorAll('#nav button').forEach(b => b.classList.toggle('on', b.dataset.tab === name));
  document.querySelectorAll('.page').forEach(s => s.classList.toggle('on', s.id === 'pg-' + name));
  try { localStorage.setItem('xtc_tab', name); } catch (e) { /* 存储不可用只影响下次打开时停在哪一页 */ }
  window.scrollTo(0, 0);
  if (name === 'ov') loadLog();
}

// ==================== 开关 ====================
// 开关直接对应配置键；文案只说模块做了什么，生效与否由 refresh 后的待生效判断给出
const SW_MSG = {
  ENABLE: ['模块已开启', '模块已停用，全部交给系统'],
  TJ_LAYER: ['模块开始接管系统温控，约 10 秒后生效', '模块交还系统温控，芯片回到 95°C 降频'],
  GPU_STOCK_OFF: ['将取消系统对 GPU 的限频，约 10 秒后生效', '将恢复系统对 GPU 的限频，约 10 秒后生效'],
  CHG_STOCK_OFF: ['将取消系统按机身温度压充电，约 10 秒后生效', '将恢复系统按机身温度压充电，约 10 秒后生效'],
  FUSE_CPU_KEEP: ['电池保护时只交还充电，CPU/GPU 上限保留', '电池保护时 CPU/GPU 上限也交给系统'],
  RUNTIME_ENABLE: ['CPU 上限已开启', 'CPU 上限已关闭，交给系统'],
  GPU_ENABLE: ['GPU 上限已开启', 'GPU 上限已关闭，交给系统'],
  CHARGE_ENABLE: ['充电曲线已开启', '充电曲线已关闭，交给系统'],
  BOOST_ENABLE: ['超大核最高两档已开启', '超大核最高两档已关闭，最高 4396.8 MHz']
};
const SW_CONFIRM = { ENABLE: '停用后温控和充电全部交给系统，确定？', TJ_LAYER: '交还系统温控后，芯片会回到 95°C 就降频，确定？' };
const SW_CONFIRM_ON = { CHG_STOCK_OFF: '取消后，充电热量只靠电池温度曲线、电池/充电芯片保护和系统 48°C 停充兜底，机身会比现在热。确定？' };
async function flip(key){
  const el = $('sw-' + key);
  const cur = cv(S.cf, key) === '1';
  if (cur && SW_CONFIRM[key] && !window.confirm(SW_CONFIRM[key])) return;
  if (!cur && SW_CONFIRM_ON[key] && !window.confirm(SW_CONFIRM_ON[key])) return;
  el.classList.add('busy');
  try {
    const kv = {}; kv[key] = cur ? '0' : '1';
    const pend = await apply(kv);
    // 配置层开关：配置已被守护读取不等于载荷已切换（还要等系统温控服务重新加载），只说「已保存」
    const LAYER_KEYS = ['TJ_LAYER', 'GPU_STOCK_OFF', 'CHG_STOCK_OFF'];
    toast(SW_MSG[key][cur ? 1 : 0] + '（' + (LAYER_KEYS.indexOf(key) >= 0 && pend === false ? '已保存' : saveText(true, '', pend)) + '）');
  } catch (e) { toast(saveText(false, e.message)); }
  finally { el.classList.remove('busy'); render(); }
}
function setSw(key, on, disabled){
  const el = $('sw-' + key);
  if (!el || el.classList.contains('busy')) return;
  el.setAttribute('aria-checked', on ? 'true' : 'false');
  el.disabled = !!disabled;
}

// ==================== 仪表 ====================
const GR = 38, GL = 2 * Math.PI * GR * 0.75;
function gPt(f, r){ const a = (135 + 270 * f) * Math.PI / 180; return [50 + r * Math.cos(a), 50 + r * Math.sin(a)]; }
function gauge(id, o){
  const p0 = gPt(0, GR), p1 = gPt(1, GR);
  const arc = 'M' + p0[0].toFixed(1) + ' ' + p0[1].toFixed(1) + ' A' + GR + ' ' + GR + ' 0 1 1 ' + p1[0].toFixed(1) + ' ' + p1[1].toFixed(1);
  const f = o.v == null ? 0 : clamp01((o.v - o.lo) / (o.hi - o.lo));
  const ticks = (o.ticks || []).filter(t => t.v != null).map(t => {
    const ft = clamp01((t.v - o.lo) / (o.hi - o.lo)), a = gPt(ft, GR - 7), b = gPt(ft, GR + 7);
    return '<line class="tick' + (t.g ? ' g' : '') + '" x1="' + a[0].toFixed(1) + '" y1="' + a[1].toFixed(1) + '" x2="' + b[0].toFixed(1) + '" y2="' + b[1].toFixed(1) + '" stroke-width="2.5" stroke-linecap="round"/>';
  }).join('');
  const el = $(id);
  el.className = 'gauge' + (o.lv ? ' lv-' + o.lv : '');
  el.innerHTML = '<svg viewBox="0 0 100 84"><path class="arc-bg" d="' + arc + '" fill="none" stroke-width="7" stroke-linecap="round"/>' +
    '<path class="arc" d="' + arc + '" fill="none" stroke-width="7" stroke-linecap="round" stroke-dasharray="' + (f * GL).toFixed(1) + ' ' + GL.toFixed(1) + '"/>' + ticks +
    '<text x="50" y="54" text-anchor="middle" class="gv num">' + esc(o.txt) + '</text><text x="50" y="68" text-anchor="middle" class="gu">°C</text></svg>' +
    '<div class="gl">' + esc(o.label) + '</div><div class="gf">' + esc(o.foot) + '</div>';
}
const margin = (v, lim) => (v == null || !lim) ? '' : (v >= lim - 20 ? 'err' : (v >= lim - 60 ? 'warn' : ''));

// ==================== 曲线图 ====================
const desc = a => a.slice().sort((x, y) => y - x);
const F = () => ({ f0: S.fq.f0 || [], f6: S.fq.f6 || [], boost: S.fq.boost || [], gpu: S.fq.gpu || [] });
function fracOf(w, r, series){
  const q = F();
  if (w === 'ch') return r[1] / CH_MA[CH_MA.length - 1];
  if (w === 'gpu') { const mx = Math.max.apply(null, q.gpu.concat([1])); return r[1] === 0 ? 1 : clamp01(r[1] / mx); }
  const m0 = Math.max.apply(null, q.f0.concat([1])), m6 = Math.max.apply(null, q.f6.concat([1]));
  if (series === 0) return r[1] === 0 ? 1 : clamp01(r[1] / m0);
  return r[1] === 0 && r[2] === '' ? 1 : clamp01(primeOf(r) / m6);
}
function primeOf(r){
  const q = F();
  if (r[2] !== '') return r[2] === 0 ? Math.max.apply(null, q.f6.concat([0])) : r[2];
  if (r[1] === 0) return Math.max.apply(null, q.f6.concat([0]));
  const i = desc(q.f0).indexOf(r[1]), f6 = desc(q.f6);
  return i >= 0 && f6[i] ? f6[i] : r[1];
}
function nowOf(w){ return int(w === 'ch' ? S.st.batt : S.st.body); }
// 曲线图画布（viewBox 坐标）：宽、绘图区左右边、上下边、高
const CHART_BOX = { W: 340, X0: 4, X1: 336, Y0: 18, Y1: 118, H: 140 };
// 温度网格与坐标轴刻度
function chartGrid(lo, hi, sx){
  const { X0, X1, Y0, Y1, H } = CHART_BOX;
  let g = '';
  for (let t = lo; t <= hi; t += 50) {
    g += '<line class="grid" x1="' + sx(t) + '" y1="' + Y0 + '" x2="' + sx(t) + '" y2="' + Y1 + '"/>';
    if ((t - lo) % (hi - lo > 400 ? 100 : 50)) continue;
    g += '<text class="ax" x="' + sx(t) + '" y="' + (H - 6) + '" text-anchor="' + (t === lo ? 'start' : t === hi ? 'end' : 'middle') + '">' + (t / 10) + '°</text>';
  }
  g += '<line class="grid" x1="' + X0 + '" y1="' + Y1 + '" x2="' + X1 + '" y2="' + Y1 + '"/>';
  return g;
}
// 交给系统的区域与保护线
function chartMarks(w, rows, edge, zoneFrom, fuse, hi, sx){
  const { X1, Y0, Y1 } = CHART_BOX;
  let g = '';
  if (w === 'ch') {
    const z = rows.findIndex(r => r[1] === 0);
    if (z >= 0) g += '<text class="zonel" x="' + (sx(edge(z)) - 4) + '" y="' + (Y1 - 6) + '" text-anchor="end">交给系统</text>';
  } else if (zoneFrom != null && zoneFrom < hi) {
    g += '<rect class="zone" x="' + sx(zoneFrom) + '" y="' + Y0 + '" width="' + (X1 - sx(zoneFrom)) + '" height="' + (Y1 - Y0) + '"/>';
    g += '<text class="zonel" x="' + (X1 - 4) + '" y="' + (Y1 - 6) + '" text-anchor="end">交给系统</text>';
  }
  if (fuse && fuse <= hi) g += '<line x1="' + sx(fuse) + '" y1="' + Y0 + '" x2="' + sx(fuse) + '" y2="' + Y1 + '" stroke="var(--err)" stroke-width="1.5"/><text class="zonel" x="' + (sx(fuse) - 3) + '" y="' + (Y1 - 4) + '" text-anchor="end">保护</text>';
  return g;
}
// 当前温度：竖线、所在档的圆点与读数
function chartNow(w, rows, now, zoneFrom, sx, sy){
  const { X0, X1, Y0, Y1 } = CHART_BOX;
  let g = '';
  if (now != null && now > 0) {
    const x = sx(now), k = upperStep(rows, now);
    const inZone = w === 'ch' ? (k >= 0 && rows[k][1] === 0) : (zoneFrom != null && now >= zoneFrom);
    const y = inZone ? null : sy(k < 0 ? 1 : fracOf(w, rows[k], 0));
    g += '<line class="now" x1="' + x + '" y1="' + (Y0 - 2) + '" x2="' + x + '" y2="' + Y1 + '"/>';
    if (y != null) g += '<circle class="nowd" cx="' + x + '" cy="' + y + '" r="4.5"/>';
    const right = x > (X0 + X1) / 2;
    g += '<text class="nowl num" x="' + (right ? x - 6 : x + 6) + '" y="' + (Y0 - 6) + '" text-anchor="' + (right ? 'end' : 'start') + '">当前 ' + (now / 10).toFixed(1) + '°</text>';
  }
  return g;
}
function chartSvg(w, d){
  const { W, X0, X1, Y0, Y1, H } = CHART_BOX;
  const rows = d.rows, now = nowOf(w);
  const wd = w !== 'ch' && d.wd > 0 ? d.wd : null;
  const fuse = w === 'ch' ? int(cv(S.cf, 'FUSE_TEMP')) : null;
  const pts = rows.map(r => r[0]).concat([wd, fuse, now].filter(v => v != null && v > 0));
  let lo = w === 'ch' ? 350 : 300, hi = w === 'ch' ? 500 : 600;
  if (pts.length) { lo = Math.min(lo, Math.floor((Math.min.apply(null, pts) - 20) / 50) * 50); hi = Math.max(hi, Math.ceil((Math.max.apply(null, pts) + 20) / 50) * 50); }
  const sx = t => X0 + (Math.max(lo, Math.min(hi, t)) - lo) / (hi - lo) * (X1 - X0);
  const sy = f => Y1 - f * (Y1 - Y0);
  let g = '';
  g += chartGrid(lo, hi, sx);
  // 三条曲线同一规则：第 i 档管 (上一档温度, 本档温度]，首档从图左端起，末档延到交还温度或图右端
  const zoneFrom = w !== 'ch' && wd != null ? wd : null, end = zoneFrom != null ? zoneFrom : hi;
  const edge = i => i < 0 ? lo : (i === rows.length - 1 ? end : Math.min(rows[i][0], end));
  const free = (r, s) => w === 'gpu' ? r[1] === 0 : w === 'rt' ? (s === 0 ? r[1] === 0 : (r[2] === '' ? r[1] === 0 : r[2] === 0)) : false;
  const series = w === 'rt' ? [0, 1] : [0];
  series.forEach(s => {
    let p = '', started = false;
    rows.forEach((r, i) => {
      const x0 = sx(edge(i - 1)), x1 = sx(edge(i));
      if (x1 <= x0) return;
      if (w === 'ch' && r[1] === 0) { if (s === 0) g += '<rect class="zone" x="' + x0 + '" y="' + Y0 + '" width="' + (x1 - x0) + '" height="' + (Y1 - Y0) + '"/>'; started = false; return; }
      if (free(r, s)) { if (s === 0 || w === 'rt') g += '<path class="free" d="M' + x0 + ' ' + sy(1) + ' H' + x1 + '"/>'; started = false; return; }
      const y = sy(fracOf(w, r, s));
      p += (started ? ' V' + y : ' M' + x0 + ' ' + y) + ' H' + x1; started = true;
      if (s === 0) g += '<path class="s0f" d="M' + x0 + ' ' + y + ' H' + x1 + ' V' + Y1 + ' H' + x0 + ' Z"/>';
    });
    if (p) g += '<path class="s' + s + '" d="' + p.trim() + '"/>';
  });
  g += chartMarks(w, rows, edge, zoneFrom, fuse, hi, sx);
  g += chartNow(w, rows, now, zoneFrom, sx, sy);
  return '<svg viewBox="0 0 ' + W + ' ' + H + '">' + g + '</svg>';
}
function stepText(w, r){
  if (w === 'rt') {
    const p6 = r[2] === '' ? (r[1] === 0 ? '不限' : '<b>' + cpuG(primeOf(r)) + '</b> 跟随') : (r[2] === 0 ? '<b>不限</b>' : '<b>' + cpuG(r[2]) + '</b>');
    return '性能核 <b class="c0">' + (r[1] === 0 ? '不限' : cpuG(r[1])) + '</b> · 超大核 <span class="c1">' + p6 + '</span>' + (r[1] === 0 && r[2] === '' ? '' : ' GHz');
  }
  if (w === 'gpu') return r[1] === 0 ? '<b>不限制</b>' : '封顶 <b>' + gpuMHz(r[1]) + '</b>';
  return r[1] === 0 ? '<b>交给系统</b>' : '封顶 <b>' + chA(r[1]) + '</b>';
}

// ==================== 草稿 ====================
const baseDraft = w => draftOf(w, S.cf);
const cur = w => D[w] || baseDraft(w);
function edit(w, fn){
  const d = JSON.parse(JSON.stringify(cur(w)));
  fn(d);
  d.rows = normRows(d.rows);
  D[w] = JSON.stringify(d) === JSON.stringify(baseDraft(w)) ? null : d;
  renderCurve(w); renderSavebar();
}
function renderSavebar(){
  const ws = Object.keys(D).filter(w => D[w]);
  $('savebar').classList.toggle('on', ws.length > 0);
  $('saveTx').textContent = ws.map(w => NAME[w]).join('、') + ' 未保存';
  $('nb-perf').classList.toggle('dirty', !!(D.rt || D.gpu));
  $('nb-chg').classList.toggle('dirty', !!D.ch);
}
// 三条曲线的草稿合成一次 apply：全部成功或全部不写
async function save(){
  const kv = {};
  for (const w of ['rt', 'gpu', 'ch']) {
    const d = D[w]; if (!d) continue;
    if (w === 'ch' && !d.rows.length) { toast('充电曲线至少需要一档'); return; }
    Object.assign(kv, draftKv(w, d));
  }
  if (!Object.keys(kv).length) return;
  const sent = JSON.stringify(D);
  try {
    const pend = await apply(kv);
    // 保存期间的新编辑保留；写进去的那一版草稿清掉
    if (JSON.stringify(D) === sent) D.rt = D.gpu = D.ch = null;
    else ['rt', 'gpu', 'ch'].forEach(w => { if (D[w] && JSON.stringify(D[w]) === JSON.stringify(baseDraft(w))) D[w] = null; });
    toast(saveText(true, '', pend) + (Object.keys(D).some(w => D[w]) ? '；保存期间的新改动还没保存' : ''));
  } catch (e) { toast(saveText(false, e.message)); }
  render();
}
function discard(){ D.rt = D.gpu = D.ch = null; render(); toast('已放弃未保存的更改'); }

function renderCurve(w){
  const d = cur(w), now = nowOf(w);
  $('chart-' + w).innerHTML = chartSvg(w, d);
  const k = upperStep(d.rows, now);
  $('steps-' + w).innerHTML = d.rows.length ? d.rows.map((r, i) =>
    '<div class="step' + (i === k ? ' cur' : '') + '" data-act="step" data-w="' + w + '" data-i="' + i + '"><span class="st num">≤ ' + (r[0] / 10).toFixed(1) + '°C</span><span class="sv num">' + stepText(w, r) + '</span></div>').join('')
    : '<div class="empty">还没有档位，点「添加一档」</div>';
  if (w !== 'ch') {
    const c = $('wd-' + w); c.textContent = d.wd > 0 ? (d.wd / 10).toFixed(1) + '°C 起交给系统' : '过热也不交给系统';
  } else $('ch-first').textContent = firstStepLine(d.rows);
  $('hyst-' + w).textContent = '降温缓冲 ' + (d.hyst / 10).toFixed(1) + '°C';
  document.querySelectorAll('[data-w="' + w + '"].chip').forEach(c => c.classList.toggle('dirty', !!D[w] && c.dataset.act !== 'add'));
}
