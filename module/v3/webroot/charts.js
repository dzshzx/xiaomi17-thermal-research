// 仪表与曲线图。图形本身对读屏与自动化隐藏：仪表的读数写在按钮名字里，曲线图的文字版由推导层的 curveSummary 给出。

// ==================== 仪表 ====================
const GR = 38, GL = 2 * Math.PI * GR * 0.75;
function gPt(f, r){ const a = (135 + 270 * f) * Math.PI / 180; return [50 + r * Math.cos(a), 50 + r * Math.sin(a)]; }
// o: { v 当前值, lo, hi, txt 读数文字, ticks: [{v, g}], lv 颜色级别, label 名称, foot 脚注, page 点了去哪一页 }
function gauge(id, o){
  const p0 = gPt(0, GR), p1 = gPt(1, GR);
  const arc = 'M' + p0[0].toFixed(1) + ' ' + p0[1].toFixed(1) + ' A' + GR + ' ' + GR + ' 0 1 1 ' + p1[0].toFixed(1) + ' ' + p1[1].toFixed(1);
  const f = o.v == null ? 0 : clamp01((o.v - o.lo) / (o.hi - o.lo));
  const ticks = (o.ticks || []).filter(t => t.v != null).map(t => {
    const ft = clamp01((t.v - o.lo) / (o.hi - o.lo)), a = gPt(ft, GR - 7), b = gPt(ft, GR + 7);
    return '<line class="tick' + (t.g ? ' g' : '') + '" x1="' + a[0].toFixed(1) + '" y1="' + a[1].toFixed(1) + '" x2="' + b[0].toFixed(1) + '" y2="' + b[1].toFixed(1) + '" stroke-width="2.5" stroke-linecap="round"/>';
  }).join('');
  const el = $(id);
  setCls(el, 'gauge' + (o.lv ? ' lv-' + o.lv : ''));
  setHtml(el, '<svg viewBox="0 0 100 84" aria-hidden="true" focusable="false"><path class="arc-bg" d="' + arc + '" fill="none" stroke-width="7" stroke-linecap="round"/>' +
    '<path class="arc" d="' + arc + '" fill="none" stroke-width="7" stroke-linecap="round" stroke-dasharray="' + (f * GL).toFixed(1) + ' ' + GL.toFixed(1) + '"/>' + ticks +
    '<text x="50" y="54" text-anchor="middle" class="gv num">' + esc(o.txt) + '</text><text x="50" y="68" text-anchor="middle" class="gu">°C</text></svg>' +
    '<span class="gl">' + esc(o.label) + '</span><span class="gf">' + esc(o.foot) + '</span>');
  setAttr(el, 'aria-label', o.label + '温度 ' + (o.v == null ? '读不到' : o.txt + '°C') + '，' + o.foot + '。打开' + TAB_NAME[o.page] + '页');
}
// 离上限 2°C 以内红色，6°C 以内橙色
const margin = (v, lim) => (v == null || !lim) ? '' : (v >= lim - 20 ? 'err' : (v >= lim - 60 ? 'warn' : ''));

// ==================== 曲线图 ====================
const F = () => ({ f0: S.fq.f0 || [], f6: S.fq.f6 || [], boost: S.fq.boost || [], gpu: S.fq.gpu || [] });
// 一档在图上的高度（0..1）：series 0 = 性能核 / GPU / 充电，1 = 超大核
function fracOf(w, r, series){
  const q = F();
  if (w === 'ch') return r[1] / CH_MA[CH_MA.length - 1];
  if (w === 'gpu') { const mx = Math.max.apply(null, q.gpu.concat([1])); return r[1] === 0 ? 1 : clamp01(r[1] / mx); }
  const m0 = Math.max.apply(null, q.f0.concat([1])), m6 = Math.max.apply(null, q.f6.concat([1]));
  if (series === 0) return r[1] === 0 ? 1 : clamp01(r[1] / m0);
  return r[1] === 0 && r[2] === '' ? 1 : clamp01(primeOf(r, q) / m6);
}
function nowOf(w){ return int(w === 'ch' ? S.st.batt : S.st.body); }
// 曲线图画布（viewBox 坐标）：宽、绘图区左右边、上下边、高
const CHART_BOX = { W: 340, X0: 4, X1: 336, Y0: 18, Y1: 118, H: 140 };
// 温度网格与坐标轴刻度
function chartGrid(lo, hi, sx){
  const { X0, X1, Y0, Y1, H } = CHART_BOX;
  let g = '';
  // 正常跨度每 5°C 一格，异常大值也只绘制至多 16 个区间。
  const step = Math.max(1, Math.ceil((hi - lo) / 800)) * 50;
  for (let i = 0; i <= 16; i++) {
    const t = lo + i * step;
    if (t > hi) break;
    g += '<line class="grid" x1="' + sx(t) + '" y1="' + Y0 + '" x2="' + sx(t) + '" y2="' + Y1 + '"/>';
    if (hi - lo > 400 && i % 2) continue;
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
  if (fuse && fuse <= hi) g += '<line class="fusel" x1="' + sx(fuse) + '" y1="' + Y0 + '" x2="' + sx(fuse) + '" y2="' + Y1 + '"/><text class="zonel" x="' + (sx(fuse) - 3) + '" y="' + (Y1 - 4) + '" text-anchor="end">保护</text>';
  return g;
}
// 当前温度：竖线、所在档的圆点与读数
function chartNow(w, rows, now, zoneFrom, sx, sy){
  const { X0, X1, Y0, Y1 } = CHART_BOX;
  if (now == null || now <= 0) return '';
  const x = sx(now), k = upperStep(rows, now);
  const inZone = w === 'ch' ? (k >= 0 && rows[k][1] === 0) : (zoneFrom != null && now >= zoneFrom);
  const y = inZone ? null : sy(k < 0 ? 1 : fracOf(w, rows[k], 0));
  let g = '<line class="now" x1="' + x + '" y1="' + (Y0 - 2) + '" x2="' + x + '" y2="' + Y1 + '"/>';
  if (y != null) g += '<circle class="nowd" cx="' + x + '" cy="' + y + '" r="4.5"/>';
  const right = x > (X0 + X1) / 2;
  g += '<text class="nowl num" x="' + (right ? x - 6 : x + 6) + '" y="' + (Y0 - 6) + '" text-anchor="' + (right ? 'end' : 'start') + '">当前 ' + (now / 10).toFixed(1) + '°</text>';
  return g;
}
// 这一档在这条线上是不是「不限制」
function stepFree(w, r, s){
  if (w === 'gpu') return r[1] === 0;
  if (w !== 'rt') return false;
  if (s === 0) return r[1] === 0;
  return r[2] === '' ? r[1] === 0 : r[2] === 0;
}
// 一条线：第 i 档管 (上一档温度, 本档温度]，首档从图左端起，末档延到交还温度或图右端
function chartSeries(w, rows, s, edge, sx, sy){
  const { Y0, Y1 } = CHART_BOX;
  let g = '', p = '', started = false;
  rows.forEach((r, i) => {
    const x0 = sx(edge(i - 1)), x1 = sx(edge(i));
    if (x1 <= x0) return;
    if (w === 'ch' && r[1] === 0) { g += '<rect class="zone" x="' + x0 + '" y="' + Y0 + '" width="' + (x1 - x0) + '" height="' + (Y1 - Y0) + '"/>'; started = false; return; }
    if (stepFree(w, r, s)) { g += '<path class="free" d="M' + x0 + ' ' + sy(1) + ' H' + x1 + '"/>'; started = false; return; }
    const y = sy(fracOf(w, r, s));
    p += (started ? ' V' + y : ' M' + x0 + ' ' + y) + ' H' + x1; started = true;
    if (s === 0) g += '<path class="s0f" d="M' + x0 + ' ' + y + ' H' + x1 + ' V' + Y1 + ' H' + x0 + ' Z"/>';
  });
  if (p) g += '<path class="s' + s + '" d="' + p.trim() + '"/>';
  return g;
}
// 横轴范围：默认范围之外有档位、交还温度、保护温度或当前温度时向外扩到整 5°C
function chartRange(w, rows, wd, fuse, now){
  let lo = w === 'ch' ? 350 : 300, hi = w === 'ch' ? 500 : 600;
  for (const t of rows.map(r => r[0]).concat([wd, fuse, now].filter(v => v > 0))) {
    if (!Number.isFinite(t) || t < 0) continue;
    lo = Math.min(lo, Math.floor((t - 20) / 50) * 50);
    hi = Math.max(hi, Math.ceil((t + 20) / 50) * 50);
  }
  return [lo, hi];
}
function chartSvg(w, d){
  const { W, X0, X1, Y0, Y1, H } = CHART_BOX;
  const rows = d.rows, now = nowOf(w);
  const wd = w !== 'ch' && d.wd > 0 ? d.wd : null;
  const fuse = w === 'ch' ? int(cv(S.cf, 'FUSE_TEMP')) : null;
  const [lo, hi] = chartRange(w, rows, wd, fuse, now);
  const sx = t => X0 + (Math.max(lo, Math.min(hi, t)) - lo) / (hi - lo) * (X1 - X0);
  const sy = f => Y1 - f * (Y1 - Y0);
  const end = wd != null ? wd : hi;
  const edge = i => i < 0 ? lo : (i === rows.length - 1 ? end : Math.min(rows[i][0], end));
  let g = chartGrid(lo, hi, sx);
  (w === 'rt' ? [0, 1] : [0]).forEach(s => { g += chartSeries(w, rows, s, edge, sx, sy); });
  g += chartMarks(w, rows, edge, wd, fuse, hi, sx);
  g += chartNow(w, rows, now, wd, sx, sy);
  return '<svg viewBox="0 0 ' + W + ' ' + H + '" aria-hidden="true" focusable="false">' + g + '</svg>';
}
