// 页面脚本由 index.html 以经典脚本依次加载（pure、icons、kit、app、charts、pages、sheets、main），顶层声明共享全局作用域。
// 推导层：输入快照（snapshot 解析结果）与草稿，输出视图模型。不碰 DOM，不调桥接。
// 文案分四类，不混用：模块动作（"模块已…"）、系统动作（"系统…"）、测量值（数字+单位）、未知（"暂无法判断"）。
// 全页只用五个动作词：放行、封顶、交给系统、接管、保护。
// 单位：温度配置 0.1°C；芯片温度 m°C；CPU 频率 kHz；GPU 频率 Hz；充电电流 mA；电压 uV / mV；电流 uA / mA。

const CH_MA = [2000, 3000, 4000, 5000, 6000, 7000, 8000, 9000, 10000, 12000, 15000, 18400];
const PRESETS = {
  rt: [
    { name: '温和', desc: '42°C 及以下不限，逐级封顶，57°C 起交给系统', rows: [[420,0,0],[460,3187200,4262400],[500,2745600,3859200],[540,2227200,3129600],[570,1900800,2880000]], wd: 570 },
    { name: '保守', desc: '38°C 及以下不限，逐级封顶，54°C 起交给系统', rows: [[380,0,0],[420,3187200,4262400],[460,2745600,3859200],[500,2227200,3129600],[540,1900800,2880000]], wd: 540 },
    { name: '激进', desc: '50°C 及以下不限，之后轻微封顶，62°C 起交给系统', rows: [[500,0,0],[530,3628800,4339200],[560,3302400,3974400],[590,2745600,3398400],[620,2227200,2880000]], wd: 620 },
    { name: '仅保护', desc: '50°C 及以下不限，过热也不交给系统', rows: [[500,0,0],[540,2745600,3859200],[580,2227200,3129600],[600,1900800,2880000]], wd: 0 }
  ],
  gpu: [
    { name: '温和', desc: '45°C 及以下不限，逐级封顶，60°C 起交给系统', rows: [[450,0],[480,1000000000],[510,826000000],[540,646000000],[600,500000000]], wd: 600 },
    { name: '平衡', desc: '43°C 及以下不限，逐级封顶，60°C 起交给系统', rows: [[430,0],[460,1050000000],[480,902000000],[520,726000000],[600,578000000]], wd: 600 },
    { name: '激进', desc: '48°C 及以下不限，之后轻微封顶，62°C 起交给系统', rows: [[480,0],[510,1100000000],[540,1000000000],[570,826000000],[620,646000000]], wd: 620 },
    { name: '仅保护', desc: '50°C 及以下不限', rows: [[500,0],[550,578000000],[570,342000000]], wd: 0 }
  ],
  ch: [
    { name: '标准', desc: '40°C 及以下最高 18.4A，45°C 及以下 8A，更热 5A', rows: [[400,18400],[450,8000],[480,5000]] },
    { name: '激进', desc: '43°C 及以下最高 18.4A，46°C 及以下 12A，更热 9A', rows: [[430,18400],[460,12000],[480,9000]] },
    { name: '保守', desc: '38°C 及以下 8A，逐级降到 47°C 以上 2A', rows: [[380,8000],[420,6000],[450,4000],[470,2000]] }
  ]
};
const CONF_KEYS = ['ENABLE', 'RUNTIME_ENABLE', 'RUNTIME_TRIGGER', 'RUNTIME_CURVE', 'RUNTIME_WITHDRAW', 'BOOST_ENABLE', 'GPU_ENABLE', 'GPU_CURVE', 'GPU_WITHDRAW',
  'CHARGE_ENABLE', 'CHARGE_CLAMP', 'CHARGE_CURVE', 'CHARGE_HYST', 'FUSE_TEMP', 'TDIE_FUSE', 'TDIE_REARM', 'REARM_ENABLE', 'REARM_TEMP', 'REARM_HOLD',
  'TJ_LAYER', 'GPU_STOCK_OFF', 'TJ_TARGET', 'TJ_GUARD', 'TJ_GUARD_HOLD', 'TJ_GUARD_REARM', 'TJ_GUARD_COOL', 'CHG_STOCK_OFF', 'FUSE_CPU_KEEP', 'TJ_CURVE', 'TJ_CURVE_HYST', 'RUNTIME_HYST', 'GPU_HYST'];
// 默认值运行时由 ctl.sh defaults 取（与守护同源）；这里只是桥接失败前的占位，渲染前会被覆盖
let CONF_DEFAULT = {};
const CONF_BOOL = ['ENABLE', 'RUNTIME_ENABLE', 'CHARGE_ENABLE', 'CHARGE_CLAMP', 'REARM_ENABLE', 'BOOST_ENABLE', 'GPU_ENABLE', 'TJ_LAYER', 'GPU_STOCK_OFF', 'CHG_STOCK_OFF', 'FUSE_CPU_KEEP'];
const CONF_ZERO_DEFAULT = ['FUSE_TEMP', 'TDIE_FUSE', 'TDIE_REARM', 'REARM_TEMP', 'REARM_HOLD', 'RUNTIME_TRIGGER'];
const CONF_NUM0 = ['RUNTIME_WITHDRAW', 'GPU_WITHDRAW'];
// 曲线降温缓冲（0.1°C）：非数字回默认，封顶 50，与守护 conf.Load 一致
const CONF_HYST = ['CHARGE_HYST', 'RUNTIME_HYST', 'GPU_HYST'];
const TJ_NUM = ['TJ_TARGET', 'TJ_GUARD', 'TJ_GUARD_HOLD', 'TJ_GUARD_REARM', 'TJ_GUARD_COOL'];

function int(v){ const n = parseInt(v, 10); return isNaN(n) ? null : n; }
function fmtTemp(v){ const n = int(v); return (n == null || n === 0) ? '—' : (n / 10).toFixed(1) + '°C'; }
function fmtMC(v){ const n = int(v); return (n == null || n <= 0) ? '—' : (n / 1000).toFixed(1) + '°C'; }
function cpuMHz(k){ return (k / 1000).toFixed(1) + ' MHz'; }
function cpuG(k){ return (k / 1000000).toFixed(2); }
function gpuMHz(hz){ return (hz / 1000000).toFixed(0) + ' MHz'; }
function chA(ma){ return (ma / 1000).toFixed(ma % 1000 ? 1 : 0) + ' A'; }
function fmtV(uv){ const n = int(uv); return n == null ? '—' : (n / 1e6).toFixed(1) + ' V'; }
function fmtA(ua){ const n = int(ua); return n == null ? '—' : (n / 1e6).toFixed(2) + ' A'; }

// snapshot 文本 -> { meta, st, cf, fq }，一行一项，前缀分组
function parseSnapshot(txt){
  const o = { meta: {}, st: {}, cf: {}, fq: {} };
  (txt || '').split('\n').forEach(l => {
    const i = l.indexOf('='); if (i <= 0) return;
    const k = l.slice(0, i), v = l.slice(i + 1);
    const d = k.indexOf('.'); if (d <= 0) return;
    const g = k.slice(0, d), key = k.slice(d + 1);
    if (!o[g]) return;
    if (g === 'fq') o.fq[key] = v.trim().split(/\s+/).map(x => parseInt(x, 10)).filter(n => isFinite(n) && n > 0);
    else o[g][key] = v.trim();
  });
  return o;
}
function parseDefaults(txt){
  const d = {};
  (txt || '').split('\n').forEach(l => { const i = l.indexOf('='); if (i > 0) d[l.slice(0, i).trim()] = l.slice(i + 1).trim(); });
  return d;
}
// 芯片阈值的生效值：与守护 internal/conf 的 tjCheck 同一回落规则
function tjEff(conf){
  const n = k => { const v = String(conf[k] == null ? '' : conf[k]).trim();
    return v === '' ? parseInt(CONF_DEFAULT[k], 10) : (/^[0-9]+$/.test(v) ? parseInt(v, 10) : 0); };
  let t = n('TJ_TARGET'), g = n('TJ_GUARD'), h = n('TJ_GUARD_HOLD'), r = n('TJ_GUARD_REARM'), c = n('TJ_GUARD_COOL');
  if (!(t >= 80000 && t <= 105000)) t = 105000;
  if (!(g > t && g <= 115000)) g = t + 2000;
  if (!(r >= 60000 && r < g)) r = 95000;
  if (!(r < g)) r = g - 2000;
  if (!(h >= 2)) h = 4;
  if (!(c >= 2)) c = 60;
  return { TJ_TARGET: t, TJ_GUARD: g, TJ_GUARD_HOLD: h, TJ_GUARD_REARM: r, TJ_GUARD_COOL: c };
}
// 生效值：与守护 internal/conf 的 FromRaw 同一回落规则
function cv(conf, k){
  if (TJ_NUM.indexOf(k) >= 0) return String(tjEff(conf)[k]);
  const v = String(conf[k] == null ? '' : conf[k]).trim();
  if (v === '') return CONF_DEFAULT[k] || '';
  return cvNorm(k, v);
}
// 非空值按所属清单回落：开关只认 0/1，清零回默认，降温缓冲封顶 50；不在清单里的原样
function cvNorm(k, v){
  const num = /^[0-9]+$/.test(v);
  if (CONF_BOOL.indexOf(k) >= 0) return (v === '0' || v === '1') ? v : CONF_DEFAULT[k];
  if (CONF_ZERO_DEFAULT.indexOf(k) >= 0) return (num && +v > 0) ? String(+v) : CONF_DEFAULT[k];
  if (CONF_NUM0.indexOf(k) >= 0) return num ? String(+v) : '0';
  if (CONF_HYST.indexOf(k) >= 0) return num ? String(Math.min(50, +v)) : CONF_DEFAULT[k];
  return v;
}

// ---- 曲线 ----
function parseCurveRt(str){
  const rows = [];
  String(str || '').trim().split(/\s+/).forEach(p => {
    if (!p) return;
    const a = p.split(':'); if (a.length !== 2) return;
    let v0, v6; const b = a[1].split('/');
    v0 = b[0]; v6 = b.length > 1 ? b[1] : '';
    const r = [int(a[0]), int(v0), v6 === '' ? '' : int(v6)];
    if (r[0] == null || r[1] == null || (v6 !== '' && r[2] == null)) return;
    rows.push(r);
  });
  return normRows(rows);
}
function serRt(rows){ return rows.map(r => r[0] + ':' + r[1] + (r[2] === '' ? (r[1] === 0 ? '/0' : '') : '/' + r[2])).join(' '); }
function parseCurve2(str){
  const rows = [];
  String(str || '').trim().split(/\s+/).forEach(p => {
    if (!p) return;
    const a = p.split(':'); if (a.length !== 2) return;
    const r = [int(a[0]), int(a[1])];
    if (r[0] == null || r[1] == null) return;
    rows.push(r);
  });
  return normRows(rows);
}
function ser2(rows){ return rows.map(r => r[0] + ':' + r[1]).join(' '); }
function normRows(rows){
  const out = [];
  rows.forEach(r => { const i = out.findIndex(x => x[0] === r[0]); if (i >= 0) out[i] = r; else out.push(r); });
  return out.sort((a, b) => a[0] - b[0]);
}
// 三条曲线同一选档规则：每档温度是上界，温度 <= 某档即用该档；比首档凉按首档，高于末档仍用末档
// （与守护 curve.UpperIndex / curve.ChargeBand 一致；rows 已升序）
function upperStep(rows, t){ if (t == null || !rows.length) return -1; for (let i = 0; i < rows.length; i++) if (t <= rows[i][0]) return i; return rows.length - 1; }
function draftOf(w, conf){
  if (w === 'rt') return { rows: parseCurveRt(cv(conf, 'RUNTIME_CURVE')), wd: int(cv(conf, 'RUNTIME_WITHDRAW')) || 0, hyst: int(cv(conf, 'RUNTIME_HYST')) };
  if (w === 'gpu') return { rows: parseCurve2(cv(conf, 'GPU_CURVE')), wd: int(cv(conf, 'GPU_WITHDRAW')) || 0, hyst: int(cv(conf, 'GPU_HYST')) };
  return { rows: parseCurve2(cv(conf, 'CHARGE_CURVE')), hyst: int(cv(conf, 'CHARGE_HYST')) };
}
// 草稿 -> apply 参数
function draftKv(w, d){
  if (w === 'rt') return { RUNTIME_CURVE: serRt(d.rows), RUNTIME_WITHDRAW: String(d.wd || 0), RUNTIME_HYST: String(d.hyst) };
  if (w === 'gpu') return { GPU_CURVE: ser2(d.rows), GPU_WITHDRAW: String(d.wd || 0), GPU_HYST: String(d.hyst) };
  return { CHARGE_CURVE: ser2(d.rows), CHARGE_HYST: String(d.hyst) };
}
function fuseVals(conf){ return { b: int(cv(conf, 'FUSE_TEMP')) / 10, d: int(cv(conf, 'TDIE_FUSE')) / 10 }; }

// ---- 待生效 ----
// 配置文件哈希与守护已加载哈希不同 = 已保存未生效
const STATE_STALE_S = 30;
function pending(S){
  const f = (S.meta.conf_sha || '').trim(), d = (S.st.conf_sha || '').trim();
  if (!f || !d) return null;   // 旧守护没有 conf_sha：不能判断，不提示
  return f !== d;
}
function stateStale(S, nowSec){ const ts = int(S.st.ts_epoch); return ts != null && nowSec != null && nowSec - ts > STATE_STALE_S; }
// 后台没运行、总开关关闭或状态过期时不能按旧状态显示
function liveBlock(S, nowSec){
  if (S.meta.alive !== '1') return { cls: 'b-off', text: '后台未运行' };
  if (cv(S.cf, 'ENABLE') !== '1') return { cls: 'b-off', text: '已停用' };
  if (stateStale(S, nowSec)) return { cls: 'b-warn', text: '状态没更新' };
  return null;
}

// ---- 配置层 / 芯片 ----
const SKIP_WHY = { conflict_eclipse: '检测到其他温控模块，没有接管', foreign_config: '其他软件改过系统温控，没有接管',
  odm_mismatch: '系统版本与本模块不匹配，没有接管', payload_corrupt: '模块文件损坏，没有接管', no_payload: '模块文件不完整，没有接管', copy_failed: '写入失败，已撤回', record_failed: '无法保存恢复记录，没有接管（30 秒后重试）' };
// skip:<原因> 时的说明，未知原因原样显示；不是 skip 时为空
function layerSkip(layer){
  return layer.indexOf('skip:') === 0 ? (SKIP_WHY[layer.slice(5)] || layer.slice(5)) : '';
}
// 芯片阈值由模块接管的四种状态
function tjOwned(tjs){
  return tjs === 'armed' || tjs === 'guard' || tjs === 'fuse' || tjs === 'fault';
}
// 配置层的徽标与说明
function layerLines(o, skip){
  o.layerBadge = layerBadgeOf(o, skip);
  o.layerLine = layerLineOf(o, skip);
}
// error:restore 要先于 rvErr（error: 开头）判断
function layerBadgeOf({ layer, reload, rvErr }, skip){
  if (reload) return { cls: 'b-warn', text: '待生效' };
  if (layer === 'active') return { cls: 'b-on', text: '已接管' };
  if (layer === 'error:restore') return { cls: 'b-warn', text: '待恢复' };
  if (rvErr) return { cls: 'b-err', text: '撤回失败' };
  return skip ? { cls: 'b-warn', text: '未接管' } : { cls: 'b-off', text: '系统默认' };
}
function layerLineOf({ layer, reload, rvErr, enabled }, skip){
  if (reload) return '模块已放好温控文件，系统温控服务还没确认重新加载，稍后自动重试';
  if (layer === 'active') return '芯片降频温度由本模块设定';
  if (layer === 'error:restore') return '模块已撤回温控文件，系统温控恢复还没确认，稍后自动重试';
  if (rvErr) return '模块没能撤回温控文件，芯片暂按 95°C 降频，30 秒后自动重试';
  return skip || (enabled ? '模块正在接管，稍等几秒' : '系统默认：芯片 95°C 降频');
}
// 芯片阈值的徽标与说明
function tjLines(o, skip){
  o.tjBadge = tjBadgeOf(o.tjs);
  o.tjLine = tjLineOf(o, skip);
}
function tjBadgeOf(tjs){
  if (tjs === 'armed') return { cls: 'b-on', text: '生效' };
  if (tjs === 'guard') return { cls: 'b-err', text: '保护中' };
  if (tjs === 'fuse') return { cls: 'b-err', text: '电池保护中' };
  if (tjs === 'fault') return { cls: 'b-err', text: '温度读不到' };
  return { cls: 'b-off', text: '系统默认' };
}
function tjLineOf({ tjs, tgt, grd }, skip){
  if (tjs === 'armed') return '模块已设定：' + fmtMC(tgt) + ' 降频，' + fmtMC(grd) + ' 触发保护';
  if (tjs === 'guard') return '保护中：芯片按 95°C 降频，降温后恢复';
  if (tjs === 'fuse') return '电池保护期间芯片按 95°C 降频';
  if (tjs === 'fault') return '芯片温度读不到，按 95°C 降频，读数恢复后恢复';
  return skip || '系统默认：95°C';
}
// 系统按场景压 GPU 频率的段
function gpuStockLines(o, hasG){
  const { layer, reload, enabled, gOff, gRemoved } = o;
  const gPend = reload && (hasG || gOff);
  o.gBadge = gPend ? { cls: 'b-warn', text: '待生效' } : gRemoved ? { cls: 'b-on', text: '已取消' } : { cls: 'b-off', text: '系统默认' };
  o.gLine = gpuStockLine(gPend, hasG, gRemoved, gOff && layer === 'active', gOff, enabled);
}
// held：保护期间临时换回了系统限频（打开了取消开关、配置层仍在接管）
function gpuStockLine(gPend, hasG, gRemoved, held, gOff, enabled){
  if (gPend) return hasG ? '取消系统 GPU 限频还没生效，等系统温控服务重新加载' : '电池保护中，正在恢复系统 GPU 限频，等系统温控服务重新加载';
  if (gRemoved) return '系统不再按场景压低 GPU 频率（硬件自保护仍在）';
  if (held) return '电池保护期间暂时恢复系统 GPU 限频';
  if (gOff) return enabled ? '接管未生效，系统 GPU 限频仍在' : '需先打开「接管系统温控」';
  return '系统照常按场景压低 GPU 频率';
}
// 系统按机身温度压充电的段：与 GPU 段同一套配置层
function chgStockLines(o, hasC, kv){
  const { layer, reload, enabled, cOff, cRemoved } = o;
  const tripped = (kv.mode || '').trim() === 'TRIPPED';
  const cPend = reload && (hasC || cOff);
  o.cBadge = cPend ? { cls: 'b-warn', text: '待生效' } : cRemoved ? { cls: 'b-on', text: '已取消' } : { cls: 'b-off', text: '系统默认' };
  o.cLine = chgStockLine(cPend, hasC, cRemoved, cOff && layer === 'active' && tripped, cOff, enabled);
}
// held：保护期间临时换回了系统充电温控（打开了取消开关、配置层仍在接管）
function chgStockLine(cPend, hasC, cRemoved, held, cOff, enabled){
  if (cPend) return hasC ? '取消系统按机身温度压充电还没生效，等系统温控服务重新加载' : '保护中，正在恢复系统充电温控，等系统温控服务重新加载';
  if (cRemoved) return '系统不再按机身温度压充电；充电只受本模块曲线、保护和系统 48°C 停充约束';
  if (held) return '保护期间暂时恢复系统按机身温度压充电';
  if (cOff) return enabled ? '接管未生效，系统充电温控仍在' : '需先打开「接管系统温控」';
  return '系统照常按机身温度压充电（45.5°C 起压到 1 A 以下）';
}
function layerInfo(S){
  const kv = S.st, conf = S.cf;
  const layer = (kv.layer || '').trim(), lset = (kv.layer_set || '').trim(), tjs = (kv.tj_state || '').trim();
  const tgt = int(kv.tj_target), grd = int(kv.tj_guard), now = int(kv.tj_max), dtj = int(kv.dyntj);
  const skip = layerSkip(layer);
  const own = tjOwned(tjs);
  const enabled = cv(conf, 'ENABLE') === '1' && cv(conf, 'TJ_LAYER') === '1';
  const gOff = cv(conf, 'GPU_STOCK_OFF') === '1';
  const reload = layer === 'active' && (kv.layer_reload || '').trim() === '1';
  const hasG = lset.indexOf('nogpu') >= 0, hasC = lset.indexOf('nochg') >= 0;
  const gRemoved = layer === 'active' && hasG && !reload;
  const cOff = cv(conf, 'CHG_STOCK_OFF') === '1';
  const cRemoved = layer === 'active' && hasC && !reload;
  const rvErr = layer.indexOf('error:') === 0;
  const o = { layer, lset, tjs, tgt, grd, now, dtj, own, enabled, gOff, gRemoved, reload, rvErr, cOff, cRemoved };
  layerLines(o, skip);
  tjLines(o, skip);
  gpuStockLines(o, hasG);
  o.dtjBad = dtj != null && (dtj < 80000 || dtj > 105000);
  chgStockLines(o, hasC, kv);
  return o;
}
function tripLabel(kv){
  const bad = int(kv.trip_bad), fix = int(kv.trip_fixes) || 0;
  if ((kv.tj_state || 'off') === 'off' || bad == null) return { cls: 'b-off', text: '未接管，不核对' };
  if (bad > 0) return { cls: 'b-warn', text: bad + ' 个未生效，正在重试' };
  return { cls: 'b-on', text: fix ? '全部生效（已改正 ' + fix + ' 次）' : '全部生效' };
}

// ---- 充电：模块 / 系统 / 测量 三行并排，不连因果 ----
const EFF_WHO = { DEBUG_FORCE_CLIENT: '模块', jeita: '系统电池温度保护', thermal: '系统温控', adapter: '充电器', channel: '系统通道上限', sw_ocp: '系统过流保护' };
function effParse(s){
  const m = /^(\S+).*?v=(-?\d+)/.exec((s || '').trim());
  if (!m) return null;
  return { who: EFF_WHO[m[1]] || ('系统（' + m[1] + '）'), v: int(m[2]) };
}
// 模块行：按曲线开关与 ch_mode 填 mode、徽标、说明与短词
// fresh：守护已读到当前保存的配置（有保存待生效时，曲线是新的、封顶值还是旧的，两者不能比）
function chargeModRow(o, on, m, kv, conf, fresh){
  if (!on) { o.mode = 'off'; o.badge = { cls: 'b-off', text: '交给系统' }; o.mod = '模块未参与（充电曲线已关闭）'; o.short = '交给系统'; o.word = '交给系统'; }
  else if (m === 'bypass') { o.mode = 'bypass'; o.badge = { cls: 'b-on', text: '放行' };
    o.mod = '模块已放行：系统充电温控被屏蔽'; o.short = '放行'; o.word = '放行'; }
  else if (m.indexOf('limit:') === 0) chargeLimitRow(o, m, kv, conf, fresh);
  else if (m === 'original') { o.mode = 'original'; o.badge = { cls: 'b-off', text: '交给系统' }; o.mod = '模块未参与（曲线在这个温度段设为交给系统，或读不到电池温度）'; o.short = '交给系统'; o.word = '交给系统'; }
  else if (m === 'error') { o.mode = 'error'; o.badge = { cls: 'b-err', text: '交还失败' }; o.mod = '模块交还系统失败，请看日志'; o.short = '交还失败'; o.word = '交还失败'; }
  else { o.mode = ''; o.badge = { cls: 'b-off', text: '—' }; o.mod = '—'; o.short = '—'; o.word = '—'; }
}
// 模块行的封顶情形（ch_mode 为 limit:<mA>）
function chargeLimitRow(o, m, kv, conf, fresh){
  const lim = int(m.slice(6)) || 0, band = int(kv.ch_band); o.mode = 'limit'; o.badge = { cls: 'b-on', text: '封顶 ' + chA(lim) };
  // 曲线这一档的值比实际封顶值大：守护写入前取了较小值（充电器规格 CHARGE_CLAMP；第 1 档起点以下还看系统保护的几张票）
  const row = band ? parseCurve2(cv(conf, 'CHARGE_CURVE'))[band - 1] : null, clamped = fresh && row && row[1] > lim;
  o.mod = '模块已封顶 ' + chA(lim) + (band ? '（曲线第 ' + band + ' 档' + (clamped ? '为 ' + chA(row[1]) + '，按' + (band === 1 ? '充电器规格或系统保护' : '充电器规格') + '取较小值' : '') + '）' : '') + '；封顶期间系统充电温控同时参与'; o.short = chA(lim); o.word = '封顶';
}
// 系统行：系统充电温控档位 + 台账生效者
function chargeSysRow(o, S, kv){
  const wtr = (kv.wtr || '').trim(), wc = int(kv.wctrl), body = int(kv.body), eff = effParse(kv.ch_effective);
  const sysParts = [];
  const L = layerInfo(S);
  if (L.cRemoved) sysParts.push('系统按机身温度压充电的规则已取消');
  if (wtr === '1') sysParts.push('系统充电温控已被模块屏蔽');
  else if (wc != null) sysParts.push(wc > 0 ? '系统充电温控第 ' + wc + ' 档参与' + (body != null ? '（机身 ' + fmtTemp(body) + '）' : '') : '系统充电温控未介入（第 0 档）');
  if (eff && eff.who !== '模块') sysParts.push('总电流上限由' + eff.who + '决定：' + (eff.v > 0 ? chA(eff.v) : '不限'));
  else if (eff) sysParts.push('总电流上限由模块决定：' + chA(eff.v));
  o.sys = sysParts.length ? sysParts.join('；') : '—';
}
// 测量行
function chargeMeasRow(o, kv){
  const uv = int(kv.usb_uv), ua = int(kv.usb_ua), ba = int(kv.bat_ua), cpv = int(kv.cp_vbus), cpi = int(kv.cp_ibus);
  const meas = [];
  if (uv != null && ua != null) meas.push('输入 ' + fmtV(uv) + ' × ' + fmtA(ua) + ' ≈ ' + (uv / 1e6 * ua / 1e6).toFixed(1) + ' W');
  if (cpv != null) meas.push(cpv > 0 ? '快充芯片工作中（' + (cpv / 1000).toFixed(1) + ' V' + (cpi != null ? ' / ' + (cpi / 1000).toFixed(1) + ' A' : '') + '）' : '快充芯片未工作');
  if (ba != null) meas.push('电池 ' + (ba > 0 ? '+' : '') + (ba / 1e6).toFixed(2) + ' A');
  o.meas = meas.length ? meas.join('；') : '—';
  if (cpv === 0 && o.mode !== 'off') o.note = '快充芯片没有工作，原因从现有信息无法判断。';
}
function chargeView(S){
  const kv = S.st, conf = S.cf;
  const usb = (kv.usb || '').trim() === '1', on = cv(conf, 'CHARGE_ENABLE') === '1';
  const m = (kv.ch_mode || '').trim();
  const o = { usb, on, mode: '', badge: null, mod: '', sys: '', meas: '', note: '', short: '', word: '' };
  chargeModRow(o, on, m, kv, conf, pending(S) !== true);
  if (!usb) {
    o.badge = { cls: 'b-off', text: '未接电' }; o.short = '未接电'; o.word = '未接电'; o.sys = '—'; o.meas = '未接电';
    // 没接电时不报模块上一次的封顶值（守护仍留着那一票，但此刻没有电流可封）
    if (on) o.mod = '未接电；接上充电器后按充电曲线封顶';
    return o;
  }
  chargeSysRow(o, S, kv);
  chargeMeasRow(o, kv);
  return o;
}
// 曲线说明：保存前就能看见每档管到几度、最热时按什么
function firstStepLine(rows){
  if (!rows.length) return '还没有档位：模块不限制充电。';
  const val = r => r[1] === 0 ? '交给系统' : '封顶 ' + chA(r[1]);
  const f = rows[0], l = rows[rows.length - 1];
  if (rows.length === 1) return '电池任何温度都' + val(f) + '，直到电池保护接手。';
  return '电池 ' + fmtTemp(f[0]) + ' 及以下' + val(f) + '；超过最后一档的 ' + fmtTemp(l[0]) + ' 后仍' + val(l) + '，直到电池保护接手。';
}

// ---- 总览 ----
// 电池或充电芯片保护中：按触发源和保护期间保留的项说明
function heroTripped(kv, conf){
  const src = (kv.trip_src || '').trim();
  const re = fmtTemp(cv(conf, 'REARM_TEMP'));
  const rl = (kv.layer || '').trim() === 'active' && (kv.layer_reload || '').trim() === '1' && cv(conf, 'GPU_STOCK_OFF') === '1';
  const back = '电池降到 ' + re + ' 并保持 ' + cv(conf, 'REARM_HOLD') + ' 秒后恢复。';
  const bat = fmtTemp(kv.batt), die = fmtTemp(kv.tdie);
  const keep = cv(conf, 'FUSE_CPU_KEEP') === '1';
  return src === 'tdie'
    ? { lv: 'err', title: '保护中：充电芯片 ' + die, sub: '超过 ' + fmtTemp(cv(conf, 'TDIE_FUSE')) + '。充电已交给系统，CPU/GPU 照常；降到 ' + fmtTemp(cv(conf, 'TDIE_REARM')) + ' 后恢复。' }
    : keep ? { lv: 'err', title: '保护中：电池 ' + bat, sub: '超过 ' + fmtTemp(cv(conf, 'FUSE_TEMP')) + '。充电已交给系统，CPU/GPU 上限保留，芯片按 95°C 降频。' + back }
    : rl ? { lv: 'err', title: '保护中：电池 ' + bat, sub: '超过 ' + fmtTemp(cv(conf, 'FUSE_TEMP')) + '。CPU 上限和充电已交给系统，芯片按 95°C 降频；系统 GPU 限频等温控服务重新加载后恢复。' + back }
    : { lv: 'err', title: '保护中：电池 ' + bat, sub: '超过 ' + fmtTemp(cv(conf, 'FUSE_TEMP')) + '。CPU、GPU 上限已撤，充电交给系统，芯片按 95°C 降频。' + back };
}
// 配置层、芯片读数与 CPU 上限的异常；没有异常返回 null
function heroWarn(L, kv, conf){
  if (L.layer === 'error:restore') return { lv: 'warn', title: '系统温控还没确认恢复', sub: '模块已撤回温控文件，恢复还没确认，稍后自动重试。' };
  if (L.rvErr) return { lv: 'warn', title: '没能撤回系统温控文件', sub: '芯片暂按 95°C 降频，30 秒后自动重试，可在「完整日志」里查原因。' };
  if (L.tjs === 'fault') return { lv: 'warn', title: '芯片温度读不到', sub: '按 95°C 降频；读数恢复后恢复。' };
  if ((kv.rt_desc || '').trim() === 'release_error') return { lv: 'warn', title: 'CPU 没能交还系统', sub: '每 2 秒重试，可在「完整日志」里查原因。' };
  if ((kv.rt_desc || '').trim() === 'error') return { lv: 'warn', title: 'CPU 上限没能写入', sub: 'CPU 已交给系统，每 2 秒重试，可在「完整日志」里查原因。' };
  if (L.tjs === 'guard') return { lv: 'warn', title: '保护中：芯片 ' + fmtMC(L.now), sub: '按 95°C 降频；降到 ' + fmtMC(cv(conf, 'TJ_GUARD_REARM')) + ' 以下并保持 ' + cv(conf, 'TJ_GUARD_COOL') + ' 秒后恢复。' };
  return null;
}
// 运行中模块正在封顶或接管的项
function heroParts(S, kv, L){
  const parts = [];
  if (kv.rt_active === '1' && kv.p0_max) parts.push('CPU 上限 ' + cpuG(int(kv.p0_max)) + ' / ' + cpuG(int(kv.p6_max)) + ' GHz');
  if (kv.gpu_active === '1' && kv.gpu_max) parts.push('GPU 上限 ' + gpuMHz(int(kv.gpu_max)));
  const ch = chargeView(S);
  if (ch.usb && ch.mode === 'limit') parts.push('充电封顶 ' + ch.short); else if (ch.usb && ch.mode === 'bypass') parts.push('充电放行');
  if (L.tjs === 'armed') parts.push('芯片 ' + (L.tgt / 1000).toFixed(0) + '°C 降频');
  return parts;
}
// 运行中：生效的项与待生效的项
function heroRunning(S, kv, L, pend){
  const parts = heroParts(S, kv, L);
  const waits = [];
  if (pend) waits.push('刚保存的设置（后台服务尚未读取）');
  if (L.reload) waits.push('系统温控服务重新加载');
  let sub = parts.length ? parts.join('，') + '。' : '温度正常，暂无限制。';
  sub += waits.length ? '待生效：' + waits.join('；') + '。' : '没有待生效的设置。';
  if (L.layer.indexOf('skip:') === 0) return { lv: 'warn', title: '运行中', sub: (SKIP_WHY[L.layer.slice(5)] || L.layer.slice(5)) + '。' + sub };
  return { lv: pend || L.reload ? 'warn' : 'ok', title: '运行中', sub };
}
function heroState(S, nowSec){
  const kv = S.st, conf = S.cf;
  if (S.meta.alive !== '1') return { lv: 'err', title: '后台服务没有运行', sub: '所有设置都不会生效，可在「完整日志」里查原因。' };
  if (cv(conf, 'ENABLE') !== '1') return { lv: 'off', title: '已停用', sub: '总开关已关闭，温控和充电全部交给系统。' };
  if (stateStale(S, nowSec)) return { lv: 'warn', title: '状态没有更新', sub: '后台服务在运行，但状态已超过 ' + STATE_STALE_S + ' 秒没更新，下面显示的可能是旧数据。' };
  const pend = pending(S);
  if ((kv.mode || '').trim() === 'TRIPPED') return heroTripped(kv, conf);
  const L = layerInfo(S);
  return heroWarn(L, kv, conf) || heroRunning(S, kv, L, pend);
}
function chipCard(L, gl){
  if (gl) return { v: '—', b: gl, s: gl.text };
  return { v: L.tjs === 'armed' ? fmtMC(L.tgt) : '95.0°C', b: L.tjBadge,
    s: L.tjs === 'guard' ? '保护中' : L.layer === 'active' ? (L.reload ? '已接管，等服务重新加载' : L.gRemoved ? '已接管，含 GPU' : '已接管，GPU 仍由系统限频') : (L.layer.indexOf('skip:') === 0 ? '没有接管' : '系统默认') };
}
function cpuCard(S, gl){
  if (gl) return { v: '—', b: gl, s: gl.text };
  const kv = S.st, tripped = (kv.mode || '').trim() === 'TRIPPED' && (kv.trip_src || '').trim() === 'batt' && cv(S.cf, 'FUSE_CPU_KEEP') !== '1';
  const rtOn = cv(S.cf, 'RUNTIME_ENABLE') === '1';
  return { v: kv.p0_max ? cpuG(int(kv.p0_max)) + ' / ' + cpuG(int(kv.p6_max)) + ' GHz' : '—',
    b: tripped ? { cls: 'b-err', text: '交给系统' } : (kv.rt_active === '1' ? { cls: 'b-on', text: '封顶中' } : (rtOn ? { cls: 'b-off', text: '未到温度' } : { cls: 'b-off', text: '关闭' })),
    s: '性能核 / 超大核' };
}
function gpuCard(S, L, gl){
  if (gl) return { v: '—', b: gl, s: gl.text };
  const kv = S.st, gOn = cv(S.cf, 'GPU_ENABLE') === '1', act = kv.gpu_active === '1';
  const tripped = (kv.mode || '').trim() === 'TRIPPED' && (kv.trip_src || '').trim() === 'batt' && cv(S.cf, 'FUSE_CPU_KEEP') !== '1';
  return { v: kv.gpu_max ? gpuMHz(int(kv.gpu_max)) : '—',
    b: tripped && gOn ? { cls: 'b-err', text: '交给系统' } : act ? { cls: 'b-on', text: '封顶中' } : (gOn ? { cls: 'b-off', text: '未到温度' } : { cls: 'b-off', text: '关闭' }),
    s: act ? (L.gRemoved ? '模块控制，系统不再插手' : '模块控制') : '系统控制' };
}
// 保存结果文案：只有三种
function saveText(ok, errMsg, pend){
  if (!ok) return '保存失败：' + errMsg;
  return pend === false ? '已生效' : '已保存，等后台服务读取';
}

// ---- 事件 ----
function parseEvents(txt, max){
  const out = [];
  const layMap = {
    'active/nogpu-nochg': '已接管系统温控（含 GPU 与充电）',
    'active/nogpu': '已接管系统温控（含 GPU）',
    'active/nochg': '已接管系统温控（含充电）',
    'active/base': '已接管系统温控（GPU 与充电仍由系统限频）'
  };
  const lay = s => layMap[s] || (s.indexOf('off') === 0 ? '已恢复系统温控' : s.indexOf('skip:') === 0 ? '没有接管系统温控' : s);
  const rules = [
    [/^tj: guard trip \(tj=(\d+)/, m => ['err', '芯片保护触发', '芯片 ' + fmtMC(m[1])]],
    [/^tj: guard re-armed/, () => ['ok', '芯片保护解除', '']],
    [/^tj: dynamic_tj (\S+) -> (\d+) \((\w+)\)/, m => ['acc', '芯片降频温度 ' + fmtMC(m[2]), '']],
    [/^tj: trip mismatch (\d+) \(want (\d+)\): fixed (\d+) failed (\d+)/, m => [+m[4] ? 'warn' : '', +m[4] ? '降频点改正失败，稍后重试' : '降频点已改正', m[3] + ' 个，按 ' + fmtMC(m[2])]],
    [/^tj: dynamic_tj write (\d+) failed/, m => ['warn', '芯片降频温度设置失败', fmtMC(m[1])]],
    [/^layer: (\S+) -> (\S+)/, m => ['acc', lay(m[2]), '']],
    [/^layer: mi_thermald restart not confirmed/, () => ['warn', '系统温控服务重启未确认', '']],
    [/^layer: (applied|reverted)/, () => null],
    [/^layer: (skip:\S+|\S+)$/, m => m[1].indexOf('skip:') === 0 ? ['warn', '没有接管系统温控', SKIP_WHY[m[1].slice(5)] || ''] : null],
    [/^fuse trip: ([^;]*)/, () => ['err', '保护触发，已交给系统', '']],
    [/^re-arm:/, () => ['ok', '保护解除', '']],
    [/^charge: limit:(\d+) \(batt=(\d+)\)/, m => ['', '充电封顶 ' + chA(+m[1]), '电池 ' + fmtTemp(m[2])]],
    [/^charge: bypass \(batt=(\d+)\)/, m => ['', '充电放行', '电池 ' + fmtTemp(m[1])]],
    [/^charge: original/, () => ['', '充电交给系统', '']],
    [/^charge: (limit failed|restore failed|votable)/, () => ['err', '充电控制失败', '']],
    [/^runtime: cap p0=(\d+)\(s\d+\) p6=(\d+)/, m => ['', 'CPU 上限 ' + cpuG(+m[1]) + ' / ' + cpuG(+m[2]) + ' GHz', '']],
    [/^runtime: cap p0=(\d+)/, m => ['', 'CPU 上限 ' + cpuG(+m[1]) + ' GHz', '']],
    [/^runtime: withdrawn \(body=(\d+)/, m => ['warn', 'CPU 上限交给系统', '机身 ' + fmtTemp(m[1])]],
    [/^runtime: nolimit/, () => ['', 'CPU 不限制', '']],
    [/^runtime: disabled/, () => ['', 'CPU 上限已关闭', '']],
    [/^gpu: cap (\d+)/, m => ['', 'GPU 上限 ' + gpuMHz(+m[1]), '']],
    [/^gpu: withdrawn \(body=(\d+)/, m => ['warn', 'GPU 上限交给系统', '机身 ' + fmtTemp(m[1])]],
    [/^gpu: nolimit/, () => ['', 'GPU 不限制', '']],
    [/^gpu: disabled/, () => ['', 'GPU 上限已关闭', '']],
    [/^boost: (改回 1 |关闭)失败/, m => ['warn', '超大核最高两档没能' + (m[1] === '关闭' ? '关闭' : '重新开启'), '节点可能被其他软件设为只读']],
    [/^boost: (\S+)/, m => ['', '超大核最高两档' + ({ disabled: '已关闭', restored: '已恢复', corrected: '被其他软件改动，已改回' }[m[1]] || '有变化'), '']],
    [/^start /, () => ['acc', '后台服务启动', '']],
    [/^config reloaded/, () => ['', '设置已生效', '']],
    [/^disabled$/, () => ['warn', '模块已停用', '']],
    [/^(FATAL|WARN)/, m => m[1] === 'FATAL' ? ['err', '后台服务启动失败', '找不到充电控制节点'] : ['warn', '部分传感器缺失，部分功能不可用', '']],
    [/^armed$|^discover:|^ |^clean:/, () => null]
  ];
  (txt || '').split('\n').forEach(l => {
    const m0 = /^(\d{4})-(\d\d)-(\d\d) (\d\d:\d\d):\d\d \[run\] (.*)$/.exec(l);
    if (!m0) return;
    const msg = m0[5];
    const ev = firstRule(rules, msg);
    if (ev === undefined || !ev) return;
    const e = { date: m0[2] + '-' + m0[3], time: m0[4], kind: ev[0], text: ev[1], extra: ev[2], cat: eventCat(ev) };
    const last = out[out.length - 1];
    if (last && last.cat === e.cat) out[out.length - 1] = e; else out.push(e);
  });
  return out.reverse().slice(0, max || 10);
}

// 第一条匹配的规则给出的事件；没有规则匹配时为 undefined（规则返回 null 表示这条不显示）
function firstRule(rules, msg){
  for (const [re, f] of rules) { const m = re.exec(msg); if (m) return f(m); }
  return undefined;
}
// 事件类别：充电、CPU、GPU 各算一类（连续的同类事件只留最新一条），其余按种类与文字
function eventCat(ev){
  if (/^充电(封顶|放行|交给)/.test(ev[1])) return 'charge';
  if (/^CPU (上限|不限制)/.test(ev[1])) return 'cpu';
  if (/^GPU (上限|不限制)/.test(ev[1])) return 'gpu';
  return ev[0] + ev[1];
}

// ---- 档位与曲线的文字说明：页面显示的档位文字与无障碍名称同源 ----
const NAME = { rt: 'CPU 上限', gpu: 'GPU 上限', ch: '充电曲线' };
// 超大核实际上限：写明的按写明的；「跟随」取与性能核同档位的一档；不限为该簇最高频
function primeOf(r, fq){
  const f6 = fq.f6 || [], top = Math.max.apply(null, f6.concat([0]));
  if (r[2] !== '') return r[2] === 0 ? top : r[2];
  if (r[1] === 0) return top;
  const d = a => a.slice().sort((x, y) => y - x);
  const i = d(fq.f0 || []).indexOf(r[1]), s6 = d(f6);
  return i >= 0 && s6[i] ? s6[i] : r[1];
}
// 一档的内容：[名称, 值] 列表。CPU 两项（性能核、超大核），GPU 与充电一项（名称为空）
function stepParts(w, r, fq){
  if (w === 'rt') {
    const p6 = r[2] === '' ? (r[1] === 0 ? '不限' : cpuG(primeOf(r, fq)) + ' GHz（跟随）') : (r[2] === 0 ? '不限' : cpuG(r[2]) + ' GHz');
    return [['性能核', r[1] === 0 ? '不限' : cpuG(r[1]) + ' GHz'], ['超大核', p6]];
  }
  if (w === 'gpu') return [['', r[1] === 0 ? '不限制' : '封顶 ' + gpuMHz(r[1])]];
  return [['', r[1] === 0 ? '交给系统' : '封顶 ' + chA(r[1])]];
}
function stepPlain(w, r, fq){ return stepParts(w, r, fq).map(p => p[0] ? p[0] + ' ' + p[1] : p[1]).join('，'); }
// 曲线图的文字版：档数、每档管到几度按什么、交还温度、当前温度落在哪一档
function curveSummary(w, d, now, fq){
  const what = w === 'ch' ? '电池' : '机身', label = w === 'ch' ? NAME.ch : NAME[w] + '曲线';
  if (!d.rows.length) return label + '：还没有档位。';
  const parts = d.rows.map((r, i) => '第 ' + (i + 1) + ' 档，' + fmtTemp(r[0]) + ' 及以下，' + stepPlain(w, r, fq));
  let s = label + '，按' + what + '温度，共 ' + d.rows.length + ' 档。' + parts.join('；') + '。';
  if (w !== 'ch') s += d.wd > 0 ? fmtTemp(d.wd) + ' 起交给系统。' : '过热也不交给系统。';
  if (now == null || now <= 0) return s;
  const handed = w !== 'ch' && d.wd > 0 && now >= d.wd;
  return s + what + '现在 ' + fmtTemp(now) + (handed ? '，已交给系统。' : '，按第 ' + (upperStep(d.rows, now) + 1) + ' 档。');
}
