// 实际页面代码的离线测试，不涉及 KernelSU 桥接或 DOM 集成。
// 页面把「快照 -> 视图模型」的推导集中在 webroot/pure.js，本脚本把这个文件放进 vm 执行；DOM 与桥接部分做语法检查，无障碍相关的几个函数在假 DOM 上跑。
// 脚本清单按 index.html 里 `<script src>` 的顺序读取并拼接，与页面加载顺序一致。
const fs = require('fs');
const path = require('path');
const vm = require('vm');
const assert = require('assert');
const { execFileSync } = require('child_process');
const ROOT = path.join(__dirname, '..');
const MODDIR = path.join(ROOT, 'module/v3');
const WEBROOT = path.join(MODDIR, 'webroot');
const html = fs.readFileSync(path.join(WEBROOT, 'index.html'), 'utf8');
const srcs = Array.from(html.matchAll(/<script src="([^"]+)"><\/script>/g), m => m[1]);
assert(srcs.length > 0, 'index.html 没有 <script src>');
const jsFiles = srcs.map(f => fs.readFileSync(path.join(WEBROOT, f), 'utf8'));
const js = jsFiles.join('\n');
jsFiles.forEach((t, i) => new vm.Script(t, { filename: srcs[i] }));
new vm.Script(js);
console.log('PASS full page syntax');

const pureIdx = srcs.indexOf('pure.js');
assert(pureIdx >= 0, 'index.html 没有加载 pure.js');
const pure = jsFiles[pureIdx];
const ctx = {};
vm.createContext(ctx);
// 导出名逐个写出：顶层 const、let（CONF_KEYS、CONF_DEFAULT 等）不挂到 vm 的全局对象上，setDefaults 也要在同一作用域里改 CONF_DEFAULT。
vm.runInContext(pure + '\nthis.api = { parseSnapshot, parseDefaults, setDefaults: d => { CONF_DEFAULT = d; }, cv, draftOf, draftKv, fuseVals, parseCurveRt, serRt, parseCurve2, ser2, normRows, upperStep, pending, stateStale, liveBlock, layerInfo, tripLabel, chargeView, firstStepLine, heroState, chipCard, cpuCard, gpuCard, saveText, parseEvents, cpuMHz, gpuMHz, chA, CONF_KEYS, STATE_STALE_S, PRESETS, CH_MA, NAME, primeOf, stepParts, stepPlain, curveSummary };', ctx);
const P = ctx.api;

// ---- 默认值：页面运行时从 ctl defaults 取（v3 由守护二进制 xtcd 给出）；离线构建本机架构的 xtcd 取同一份 ----
const os = require('os');
const xtcd = path.join(os.tmpdir(), 'xtcd-webui-test-' + process.pid);
let defOut;
try {
  execFileSync('go', ['build', '-o', xtcd, './cmd/xtcd'], { cwd: path.join(MODDIR, 'daemon'), stdio: ['ignore', 'inherit', 'inherit'] });
  // XTC_DATA、XTC_MODDIR 指向不存在的目录：只取内置默认，不碰任何真实配置
  defOut = execFileSync(xtcd, ['defaults'], { env: { XTC_DATA: '/nonexistent', XTC_MODDIR: '/nonexistent', PATH: process.env.PATH } }).toString();
} finally { try { fs.unlinkSync(xtcd); } catch { /* 构建失败时没有文件 */ } }
const DEF = P.parseDefaults(defOut);
P.setDefaults(DEF);
const J = o => JSON.stringify(Array.isArray(o) ? Array.from(o) : Object.fromEntries(Object.keys(o).sort().map(k => [k, o[k]])));
const defKeys = defOut.split('\n').filter(Boolean).map(l => l.slice(0, l.indexOf('=')));
assert.strictEqual(JSON.stringify(Array.from(P.CONF_KEYS)), JSON.stringify(defKeys), 'page CONF_KEYS must match xtcd defaults (same keys, same order)');
assert.strictEqual(DEF.RUNTIME_HYST, '20'); assert.strictEqual(DEF.GPU_HYST, '20');
console.log('PASS xtcd defaults match page key list');

// ---- snapshot 解析 ----
const snapTxt = ['meta.alive=1', 'meta.pid=3112', 'meta.version=v2.0.13', 'meta.now=1791436306', 'meta.conf_sha=aaa',
  'st.ts=2026-10-08 13:11:46', 'st.ts_epoch=1791436306', 'st.mode=ARMED', 'st.conf_sha=aaa', 'st.ch_mode=limit:18400', 'st.ch_band=1', 'st.batt=426', 'st.body=439', 'st.usb=1',
  'st.ch_effective=DEBUG_FORCE_CLIENT type=Min v=18400', 'st.usb_uv=8887000', 'st.usb_ua=644000', 'st.bat_ua=-436000', 'st.cp_vbus=0', 'st.cp_ibus=0', 'st.wtr=0', 'st.wctrl=14',
  'cf.ENABLE=1', 'cf.CHARGE_CURVE=200:18400 430:18400 450:6000 480:2000', 'cf.CHARGE_HYST=40', 'cf.FUSE_TEMP=485',
  'fq.f0=3628800 3513600 ', 'fq.f6=4608000 4512000', 'fq.boost=4512000 4608000', 'fq.gpu=1200000000 1100000000'].join('\n');
const S0 = P.parseSnapshot(snapTxt);
assert.strictEqual(S0.meta.alive, '1'); assert.strictEqual(S0.st.ch_mode, 'limit:18400'); assert.strictEqual(S0.cf.CHARGE_HYST, '40');
assert.strictEqual(J(S0.fq.f0), J([3628800, 3513600])); assert.strictEqual(J(S0.fq.boost), J([4512000, 4608000]));
assert.strictEqual(S0.cf.TJ_TARGET, undefined); assert.strictEqual(P.cv(S0.cf, 'TJ_TARGET'), '105000');
console.log('PASS snapshot parse');

// ---- 充电三行：13:12 的真实读数 ----
const ch1 = P.chargeView(S0);
assert.strictEqual(ch1.mode, 'limit');
assert.strictEqual(ch1.mod, '模块已封顶 18.4 A（曲线第 1 档）；封顶期间系统充电温控同时参与');
assert.strictEqual(ch1.sys, '系统充电温控第 14 档参与（机身 43.9°C）；总电流上限由模块决定：18.4 A');
assert.strictEqual(ch1.meas, '输入 8.9 V × 0.64 A ≈ 5.7 W；快充芯片未工作；电池 -0.44 A');
assert.strictEqual(ch1.note, '快充芯片没有工作，原因从现有信息无法判断。');
assert.strictEqual(ch1.badge.text, '封顶 18.4 A'); assert.strictEqual(ch1.word, '封顶'); assert.strictEqual(ch1.short, '18.4 A');
assert.strictEqual(P.gpuCard(P.parseSnapshot(snapTxt + '\nst.mode=TRIPPED\nst.trip_src=batt\nst.gpu_active=0\ncf.GPU_ENABLE=1\ncf.FUSE_CPU_KEEP=0'), {}, null).b.text, '交给系统');
assert.strictEqual(P.gpuCard(P.parseSnapshot(snapTxt + '\nst.mode=TRIPPED\nst.trip_src=batt\nst.gpu_active=1\ncf.GPU_ENABLE=1'), {}, null).b.text, '封顶中');
// 放行时
const S1 = P.parseSnapshot(snapTxt.replace('st.ch_mode=limit:18400', 'st.ch_mode=bypass').replace('st.batt=426', 'st.batt=381').replace('st.wtr=0', 'st.wtr=1')
  .replace('st.ch_effective=DEBUG_FORCE_CLIENT type=Min v=18400', 'st.ch_effective=jeita type=Min v=8136').replace('st.cp_vbus=0', 'st.cp_vbus=18175').replace('st.cp_ibus=0', 'st.cp_ibus=3091')
  .replace('st.usb_uv=8887000', 'st.usb_uv=18199000').replace('st.usb_ua=644000', 'st.usb_ua=3100000').replace('st.bat_ua=-436000', 'st.bat_ua=-8600000').replace('cf.CHARGE_CURVE=200:18400', 'cf.CHARGE_CURVE=420:18400'));
const ch2 = P.chargeView(S1);
assert.strictEqual(ch2.mode, 'bypass');
assert.strictEqual(ch2.mod, '模块已放行：系统充电温控被屏蔽');
assert.strictEqual(ch2.sys, '系统充电温控已被模块屏蔽；总电流上限由系统电池温度保护决定：8.1 A');
assert.strictEqual(ch2.meas, '输入 18.2 V × 3.10 A ≈ 56.4 W；快充芯片工作中（18.2 V / 3.1 A）；电池 -8.60 A');
assert.strictEqual(ch2.note, '');
// 未接电 / 关闭 / 错误
assert.strictEqual(P.chargeView(P.parseSnapshot(snapTxt.replace('st.usb=1', 'st.usb=0'))).badge.text, '未接电');
assert.strictEqual(P.chargeView(P.parseSnapshot(snapTxt.replace('st.usb=1', 'st.usb=0'))).meas, '未接电');
assert.strictEqual(P.chargeView(P.parseSnapshot(snapTxt.replace('st.usb=1', 'st.usb=0'))).mod, '未接电；接上充电器后按充电曲线封顶');
assert.strictEqual(P.chargeView(P.parseSnapshot(snapTxt.replace('st.usb=1', 'st.usb=0') + '\ncf.CHARGE_ENABLE=0')).mod, '模块未参与（充电曲线已关闭）');
// 实际封顶值比曲线这一档小：写明是按充电器规格取的较小值
assert.strictEqual(P.chargeView(P.parseSnapshot(snapTxt.replace('st.ch_mode=limit:18400', 'st.ch_mode=limit:8136'))).mod, '模块已封顶 8.1 A（曲线第 1 档为 18.4 A，按充电器规格或系统保护取较小值）；封顶期间系统充电温控同时参与');
// 有保存待生效时不比：曲线是新保存的，封顶值还是按旧曲线算的
assert.strictEqual(P.chargeView(P.parseSnapshot(snapTxt.replace('st.ch_mode=limit:18400', 'st.ch_mode=limit:8136').replace(/^st\.conf_sha=.*$/m, 'st.conf_sha=0000'))).mod, '模块已封顶 8.1 A（曲线第 1 档）；封顶期间系统充电温控同时参与');
assert.strictEqual(P.chargeView(P.parseSnapshot(snapTxt + '\ncf.CHARGE_ENABLE=0')).mod, '模块未参与（充电曲线已关闭）');
assert.strictEqual(P.chargeView(P.parseSnapshot(snapTxt.replace('st.ch_mode=limit:18400', 'st.ch_mode=error'))).badge.text, '交还失败');
assert.strictEqual(P.chargeView(P.parseSnapshot(snapTxt.replace('st.ch_mode=limit:18400', 'st.ch_mode=limit:5000').replace('st.ch_band=1', 'st.ch_band=3'))).mod, '模块已封顶 5 A（曲线第 3 档为 6 A，按充电器规格取较小值）；封顶期间系统充电温控同时参与');
{
  const row = m => { const u = P.chargeView(P.parseSnapshot(snapTxt.replace('st.ch_mode=limit:18400', 'st.ch_mode=' + m))); return J([u.mode, u.badge.text, u.mod, u.short, u.word]); };
  assert.strictEqual(row('weird'), J(['', '—', '—', '—', '—']));
  assert.strictEqual(row('bypass'), J(['bypass', '放行', '模块已放行：系统充电温控被屏蔽', '放行', '放行']));
}
// 旧守护没有测量字段：不编造
const S2 = P.parseSnapshot(snapTxt.split('\n').filter(l => !/^st\.(usb_uv|usb_ua|bat_ua|cp_vbus|cp_ibus|wtr|wctrl)=/.test(l)).join('\n'));
const ch3 = P.chargeView(S2);
assert.strictEqual(ch3.meas, '—'); assert.strictEqual(ch3.note, ''); assert.strictEqual(ch3.sys, '总电流上限由模块决定：18.4 A');
console.log('PASS charge card: module / system / measured kept apart');

// ---- 曲线第一档说明 ----
assert.strictEqual(P.firstStepLine([[420, 18400], [450, 6000]]), '电池 42.0°C 及以下封顶 18.4 A；超过最后一档的 45.0°C 后仍封顶 6 A，直到电池保护接手。');
assert.strictEqual(P.firstStepLine([[400, 8000], [480, 0]]), '电池 40.0°C 及以下封顶 8 A；超过最后一档的 48.0°C 后仍交给系统，直到电池保护接手。');
assert.strictEqual(P.firstStepLine([[480, 0]]), '电池任何温度都交给系统，直到电池保护接手。');
assert.strictEqual(P.firstStepLine([]), '还没有档位：模块不限制充电。');
// 充电选档：每档温度是上界，等于归该档，高于末档仍用末档
const chr = [[350, 6000], [410, 6000], [450, 5000], [470, 4000]];
assert.strictEqual(J([200, 350, 351, 450, 451, 470, 600].map(t => P.upperStep(chr, t))), J([0, 0, 1, 2, 3, 3, 3]));
assert.strictEqual(P.upperStep([], 400), -1); assert.strictEqual(P.upperStep(chr, null), -1);
console.log('PASS first step line');

// ---- 待生效与保存文案 ----
assert.strictEqual(P.pending(S0), false);
assert.strictEqual(P.pending(P.parseSnapshot(snapTxt.replace('meta.conf_sha=aaa', 'meta.conf_sha=bbb'))), true);
assert.strictEqual(P.pending(P.parseSnapshot(snapTxt.replace('st.conf_sha=aaa\n', ''))), null);
assert.strictEqual(P.saveText(true, '', false), '已生效');
assert.strictEqual(P.saveText(true, '', true), '已保存，等后台服务读取');
assert.strictEqual(P.saveText(true, '', null), '已保存，等后台服务读取');
assert.strictEqual(P.saveText(false, '曲线格式非法（应为 数字:数字，空格分隔）'), '保存失败：曲线格式非法（应为 数字:数字，空格分隔）');
console.log('PASS pending and save text');

// ---- 顶部状态 ----
const full = snapTxt + '\nst.rt_active=1\nst.p0_max=3628800\nst.p6_max=4608000\nst.gpu_active=1\nst.gpu_max=1200000000\nst.layer=active\nst.layer_set=nogpu\nst.tj_state=armed\nst.tj_target=105000\nst.tj_guard=110000\nst.tj_max=56200\nst.dyntj=105000';
const now = 1791436310;
let h = P.heroState(P.parseSnapshot(full), now);
assert.strictEqual(h.title, '运行中'); assert.strictEqual(h.lv, 'ok');
assert.strictEqual(h.sub, 'CPU 上限 3.63 / 4.61 GHz，GPU 上限 1200 MHz，充电封顶 18.4 A，芯片 105°C 降频。没有待生效的设置。');
h = P.heroState(P.parseSnapshot(full.replace('meta.conf_sha=aaa', 'meta.conf_sha=bbb')), now);
assert.strictEqual(h.lv, 'warn'); assert(h.sub.endsWith('待生效：刚保存的设置（后台服务尚未读取）。'));
h = P.heroState(P.parseSnapshot(full + '\nst.layer_reload=1'), now);
assert(h.sub.includes('待生效：系统温控服务重新加载。'));
h = P.heroState(P.parseSnapshot(full.replace('st.mode=ARMED', 'st.mode=TRIPPED') + '\nst.trip_src=batt\nst.batt=486\ncf.REARM_TEMP=430\ncf.REARM_HOLD=120\ncf.FUSE_CPU_KEEP=0'), now);
assert.strictEqual(h.title, '保护中：电池 48.6°C');
assert.strictEqual(h.sub, '超过 48.5°C。CPU、GPU 上限已撤，充电交给系统，芯片按 95°C 降频。电池降到 43.0°C 并保持 120 秒后恢复。');
h = P.heroState(P.parseSnapshot(full.replace('st.mode=ARMED', 'st.mode=TRIPPED') + '\nst.trip_src=batt\nst.batt=486\ncf.REARM_TEMP=430\ncf.REARM_HOLD=120'), now);
assert.strictEqual(h.sub, '超过 48.5°C。充电已交给系统，CPU/GPU 上限保留，芯片按 95°C 降频。电池降到 43.0°C 并保持 120 秒后恢复。');
h = P.heroState(P.parseSnapshot(full.replace('st.mode=ARMED', 'st.mode=TRIPPED') + '\nst.trip_src=tdie\nst.tdie=1260\ncf.TDIE_FUSE=1250'), now);
assert.strictEqual(h.title, '保护中：充电芯片 126.0°C'); assert(h.sub.startsWith('超过 125.0°C。充电已交给系统'));
assert.strictEqual(P.heroState(P.parseSnapshot(full.replace('meta.alive=1', 'meta.alive=0')), now).title, '后台服务没有运行');
assert.strictEqual(P.heroState(P.parseSnapshot(full + '\ncf.ENABLE=0'), now).title, '已停用');
assert.strictEqual(P.heroState(P.parseSnapshot(full), now + P.STATE_STALE_S + 1).title, '状态没有更新');
assert.strictEqual(P.heroState(P.parseSnapshot(full.replace('st.tj_state=armed', 'st.tj_state=guard') + '\ncf.TJ_GUARD_REARM=95000'), now).title, '保护中：芯片 56.2°C');
assert.strictEqual(P.heroState(P.parseSnapshot(full.replace('st.tj_state=armed', 'st.tj_state=fault')), now).title, '芯片温度读不到');
assert.strictEqual(P.heroState(P.parseSnapshot(full.replace('st.layer=active', 'st.layer=skip:conflict_eclipse')), now).lv, 'warn');
console.log('PASS hero state');

// ---- 状态不可信时不按旧值显示 ----
const Sd = P.parseSnapshot(full.replace('meta.alive=1', 'meta.alive=0'));
assert.strictEqual(P.liveBlock(Sd, now).text, '后台未运行');
assert.strictEqual(P.cpuCard(Sd, P.liveBlock(Sd, now)).v, '—');
assert.strictEqual(P.liveBlock(P.parseSnapshot(full + '\ncf.ENABLE=0'), now).text, '已停用');
assert.strictEqual(P.liveBlock(P.parseSnapshot(full), now), null);
console.log('PASS live block');

// ---- 配置层 / 芯片 ----
const L1 = P.layerInfo(P.parseSnapshot(full));
assert.strictEqual(L1.tjBadge.text, '生效'); assert.strictEqual(L1.gBadge.text, '已取消'); assert.strictEqual(L1.layerBadge.text, '已接管'); assert(!L1.dtjBad);
assert.strictEqual(L1.tjLine, '模块已设定：105.0°C 降频，110.0°C 触发保护');
const L2 = P.layerInfo(P.parseSnapshot(full.replace('st.tj_state=armed', 'st.tj_state=guard').replace('st.dyntj=105000', 'st.dyntj=95000')));
assert.strictEqual(L2.tjBadge.text, '保护中'); assert(L2.tjLine.includes('95°C'));
const L3 = P.layerInfo(P.parseSnapshot(full.replace('st.layer=active', 'st.layer=skip:conflict_eclipse').replace('st.tj_state=armed', 'st.tj_state=off')));
assert.strictEqual(L3.layerBadge.text, '未接管'); assert(L3.layerLine.includes('其他温控模块'));
const L4 = P.layerInfo(P.parseSnapshot(full.replace('st.layer_set=nogpu', 'st.layer_set=base').replace('st.tj_state=armed', 'st.tj_state=fuse')));
assert(L4.gLine.includes('暂时恢复系统 GPU 限频'));
const L5 = P.layerInfo(P.parseSnapshot(full.replace('st.layer=active', 'st.layer=off').replace('st.tj_state=armed', 'st.tj_state=off').replace('st.dyntj=105000', 'st.dyntj=1105105') + '\ncf.TJ_LAYER=0'));
assert(L5.dtjBad); assert(L5.gLine.includes('需先打开'));
assert.strictEqual(P.layerInfo(P.parseSnapshot(full + '\nst.layer_reload=1')).layerBadge.text, '待生效');
assert.strictEqual(L1.layerLine, '芯片降频温度由本模块设定'); assert.strictEqual(L1.gLine, '系统不再按场景压低 GPU 频率（硬件自保护仍在）');
assert.strictEqual(L2.tjLine, '保护中：芯片按 95°C 降频，降温后恢复');
assert.strictEqual(P.tripLabel({ tj_state: 'armed', trip_bad: '0', trip_fixes: '2' }).text, '全部生效（已改正 2 次）');
assert.strictEqual(P.tripLabel({ tj_state: 'armed', trip_bad: '3' }).text, '3 个未生效，正在重试');
assert.strictEqual(P.tripLabel({ tj_state: 'off' }).text, '未接管，不核对');
// 充电段：载荷集名含 nochg 即已移除；保护期间换回
const Lc = P.layerInfo(P.parseSnapshot(full.replace('st.layer_set=nogpu', 'st.layer_set=nogpu-nochg')));
assert.strictEqual(Lc.cBadge.text, '已取消'); assert(Lc.gRemoved); assert(Lc.cRemoved); assert.strictEqual(Lc.gBadge.text, '已取消');
assert(Lc.cLine.startsWith('系统不再按机身温度压充电'));
const Lc2 = P.layerInfo(P.parseSnapshot(full));   // nogpu only, CHG_STOCK_OFF 默认 1 但载荷未切
assert.strictEqual(Lc2.cBadge.text, '系统默认'); assert(!Lc2.cRemoved); assert(Lc2.cLine.includes('接管未生效'));
const Lc3 = P.layerInfo(P.parseSnapshot(full.replace('st.mode=ARMED', 'st.mode=TRIPPED') + '\nst.trip_src=tdie'));
assert(Lc3.cLine.includes('保护期间暂时恢复'));
{ const St = P.parseSnapshot(full + '\nst.trip_src=tdie'); St.st.mode = ' TRIPPED\n'; assert.strictEqual(P.layerInfo(St).cLine, '保护期间暂时恢复系统按机身温度压充电'); }
assert.strictEqual(P.layerInfo(P.parseSnapshot(full + '\ncf.CHG_STOCK_OFF=0')).cLine, '系统照常按机身温度压充电（45.5°C 起压到 1 A 以下）');
assert.strictEqual(P.layerInfo(P.parseSnapshot(full.replace('st.layer_set=nogpu', 'st.layer_set=nochg'))).gBadge.text, '系统默认');
const chL = P.chargeView(P.parseSnapshot(snapTxt + '\nst.layer=active\nst.layer_set=nogpu-nochg'));
assert(chL.sys.startsWith('系统按机身温度压充电的规则已取消；'));
console.log('PASS layer and Tj labels');

// ---- 配置层 / 芯片：每种状态的徽标与文案 ----
{
  const LI = extra => P.layerInfo(P.parseSnapshot(full + extra));
  let L = LI('\nst.layer=error:restore');
  assert.strictEqual(J(L.layerBadge), J({ cls: 'b-warn', text: '待恢复' }));
  assert.strictEqual(L.layerLine, '模块已撤回温控文件，系统温控恢复还没确认，稍后自动重试');
  assert.strictEqual(L.gLine, '接管未生效，系统 GPU 限频仍在'); assert.strictEqual(L.cLine, '接管未生效，系统充电温控仍在');
  L = LI('\nst.layer=error:copy');
  assert(L.rvErr); assert.strictEqual(J(L.layerBadge), J({ cls: 'b-err', text: '撤回失败' }));
  assert.strictEqual(L.layerLine, '模块没能撤回温控文件，芯片暂按 95°C 降频，30 秒后自动重试');
  L = LI('\nst.layer=skip:weird\nst.tj_state=off');
  assert.strictEqual(J(L.layerBadge), J({ cls: 'b-warn', text: '未接管' }));
  assert.strictEqual(L.layerLine, 'weird'); assert.strictEqual(L.tjLine, 'weird');
  L = LI('\nst.layer=off\nst.tj_state=off');
  assert.strictEqual(J(L.layerBadge), J({ cls: 'b-off', text: '系统默认' }));
  assert.strictEqual(L.layerLine, '模块正在接管，稍等几秒'); assert.strictEqual(L.tjLine, '系统默认：95°C');
  L = LI('\nst.layer=off\nst.tj_state=off\ncf.TJ_LAYER=0');
  assert.strictEqual(L.layerLine, '系统默认：芯片 95°C 降频'); assert.strictEqual(L.cLine, '需先打开「接管系统温控」');
  // 重新加载期间：GPU 段与充电段各自待生效
  L = LI('\nst.layer_reload=1');
  assert.strictEqual(L.layerLine, '模块已放好温控文件，系统温控服务还没确认重新加载，稍后自动重试');
  assert.strictEqual(J(L.gBadge), J({ cls: 'b-warn', text: '待生效' })); assert.strictEqual(L.gLine, '取消系统 GPU 限频还没生效，等系统温控服务重新加载');
  assert.strictEqual(J(L.cBadge), J({ cls: 'b-warn', text: '待生效' })); assert.strictEqual(L.cLine, '保护中，正在恢复系统充电温控，等系统温控服务重新加载');
  L = LI('\nst.layer_reload=1\nst.layer_set=base');
  assert.strictEqual(J(L.gBadge), J({ cls: 'b-warn', text: '待生效' })); assert.strictEqual(L.gLine, '电池保护中，正在恢复系统 GPU 限频，等系统温控服务重新加载');
  L = LI('\nst.layer_reload=1\nst.layer_set=nogpu-nochg');
  assert(!L.gRemoved); assert(!L.cRemoved);
  assert.strictEqual(L.cLine, '取消系统按机身温度压充电还没生效，等系统温控服务重新加载');
  assert.strictEqual(LI('\nst.layer_set=base\ncf.GPU_STOCK_OFF=0').gLine, '系统照常按场景压低 GPU 频率');
  // 芯片阈值：接管中的四种状态
  assert.strictEqual(J(['armed', 'guard', 'fuse', 'fault', 'off'].map(t => LI('\nst.tj_state=' + t).own)), J([true, true, true, true, false]));
  L = LI('\nst.tj_state=fuse');
  assert.strictEqual(J(L.tjBadge), J({ cls: 'b-err', text: '电池保护中' })); assert.strictEqual(L.tjLine, '电池保护期间芯片按 95°C 降频');
  L = LI('\nst.tj_state=fault');
  assert.strictEqual(J(L.tjBadge), J({ cls: 'b-err', text: '温度读不到' })); assert.strictEqual(L.tjLine, '芯片温度读不到，按 95°C 降频，读数恢复后恢复');
}
console.log('PASS layer and Tj labels: every state');

// ---- 充电三行：每种模式与缺读数 ----
{
  const CV = extra => P.chargeView(P.parseSnapshot(snapTxt + extra));
  const drop = re => snapTxt.split('\n').filter(l => !re.test(l)).join('\n');
  let c = P.chargeView(P.parseSnapshot(drop(/^st\.usb=/)));
  assert.strictEqual(c.usb, false); assert.strictEqual(c.badge.text, '未接电');
  assert.strictEqual(CV('\nst.ch_mode=limit:').badge.text, '封顶 0 A');
  assert.strictEqual(CV('\nst.ch_band=').mod, '模块已封顶 18.4 A；封顶期间系统充电温控同时参与');
  c = CV('\nst.ch_mode=original');
  assert.strictEqual(c.mod, '模块未参与（曲线在这个温度段设为交给系统，或读不到电池温度）'); assert.strictEqual(J(c.badge), J({ cls: 'b-off', text: '交给系统' }));
  assert.strictEqual(CV('\nst.ch_mode=error').mod, '模块交还系统失败，请看日志');
  c = CV('\nst.ch_mode=');
  assert.strictEqual(c.mod, '—'); assert.strictEqual(c.short, '—');
  assert(CV('\nst.wctrl=0').sys.startsWith('系统充电温控未介入（第 0 档）；'));
  assert(P.chargeView(P.parseSnapshot(drop(/^st\.body=/))).sys.startsWith('系统充电温控第 14 档参与；'));
  assert(CV('\nst.ch_effective=jeita type=Min v=0').sys.endsWith('总电流上限由系统电池温度保护决定：不限'));
  assert(CV('\nst.ch_effective=foo type=Min v=5000').sys.endsWith('总电流上限由系统（foo）决定：5 A'));
  assert.strictEqual(P.chargeView(P.parseSnapshot(drop(/^st\.(wtr|wctrl|ch_effective)=/))).sys, '—');
  c = P.chargeView(P.parseSnapshot(drop(/^st\.cp_ibus=/).replace('st.cp_vbus=0', 'st.cp_vbus=18175').replace('st.bat_ua=-436000', 'st.bat_ua=1200000')));
  assert.strictEqual(c.meas, '输入 8.9 V × 0.64 A ≈ 5.7 W；快充芯片工作中（18.2 V）；电池 +1.20 A');
  assert.strictEqual(CV('\ncf.CHARGE_ENABLE=0').note, '');
}
console.log('PASS charge card: every mode and missing readings');

// ---- 顶部状态：每种提醒与运行中文案 ----
{
  const HS = (extra, t) => P.heroState(P.parseSnapshot(full + extra), t == null ? now : t);
  let h = P.heroState(P.parseSnapshot(full), now + P.STATE_STALE_S + 1);
  assert.strictEqual(h.lv, 'warn'); assert.strictEqual(h.sub, '后台服务在运行，但状态已超过 30 秒没更新，下面显示的可能是旧数据。');
  const trip = '\nst.mode=TRIPPED\nst.trip_src=batt\nst.batt=486\ncf.REARM_TEMP=430\ncf.REARM_HOLD=120\ncf.FUSE_CPU_KEEP=0\nst.layer_reload=1';
  assert.strictEqual(HS(trip).sub, '超过 48.5°C。CPU 上限和充电已交给系统，芯片按 95°C 降频；系统 GPU 限频等温控服务重新加载后恢复。电池降到 43.0°C 并保持 120 秒后恢复。');
  assert.strictEqual(HS(trip + '\ncf.GPU_STOCK_OFF=0').sub, '超过 48.5°C。CPU、GPU 上限已撤，充电交给系统，芯片按 95°C 降频。电池降到 43.0°C 并保持 120 秒后恢复。');
  assert.strictEqual(HS('\nst.mode=TRIPPED\nst.trip_src=tdie\nst.tdie=1260\ncf.TDIE_FUSE=1250').sub, '超过 125.0°C。充电已交给系统，CPU/GPU 照常；降到 75.0°C 后恢复。');
  // 保护中但没有触发源与配置层字段：按电池保护说明
  const noLayer = full.split('\n').filter(l => !/^st\.(layer|layer_set)=/.test(l)).join('\n') + '\nst.mode=TRIPPED\ncf.FUSE_CPU_KEEP=0';
  h = P.heroState(P.parseSnapshot(noLayer), now);
  assert.strictEqual(h.title, '保护中：电池 42.6°C');
  assert.strictEqual(h.sub, '超过 48.5°C。CPU、GPU 上限已撤，充电交给系统，芯片按 95°C 降频。电池降到 43.0°C 并保持 120 秒后恢复。');
  // 重新加载只在配置层已接管时算数
  assert.strictEqual(P.heroState(P.parseSnapshot(noLayer + '\nst.layer_reload=1'), now).sub, h.sub);
  h = HS('\nst.layer=error:restore');
  assert.strictEqual(h.title, '系统温控还没确认恢复'); assert.strictEqual(h.sub, '模块已撤回温控文件，恢复还没确认，稍后自动重试。');
  h = HS('\nst.layer=error:copy');
  assert.strictEqual(h.title, '没能撤回系统温控文件'); assert.strictEqual(h.sub, '芯片暂按 95°C 降频，30 秒后自动重试，可在「完整日志」里查原因。');
  h = HS('\nst.rt_desc=release_error');
  assert.strictEqual(h.title, 'CPU 没能交还系统'); assert.strictEqual(h.sub, '每 2 秒重试，可在「完整日志」里查原因。');
  h = HS('\nst.rt_desc=error');
  assert.strictEqual(h.title, 'CPU 上限没能写入'); assert.strictEqual(h.sub, 'CPU 已交给系统，每 2 秒重试，可在「完整日志」里查原因。');
  assert.strictEqual(HS('\nst.tj_state=guard\ncf.TJ_GUARD_REARM=95000').sub, '按 95°C 降频；降到 95.0°C 以下并保持 60 秒后恢复。');
  assert(HS('\nst.ch_mode=bypass').sub.includes('，充电放行，'));
  assert.strictEqual(HS('\nst.rt_active=0\nst.gpu_active=0\nst.usb=0\nst.tj_state=off').sub, '温度正常，暂无限制。没有待生效的设置。');
  assert(HS('\nst.layer=skip:weird').sub.startsWith('weird。'));
  assert(HS('\nst.layer=skip:conflict_eclipse').sub.startsWith('检测到其他温控模块，没有接管。'));
  assert.strictEqual(HS('\nst.layer_reload=1').lv, 'warn');
}
console.log('PASS hero state: every warning and running text');

// ---- 生效值：与守护共用一张用例表（Go 侧 internal/conf 的 conf_test.go 读同一份），回落规则只在表里写一次 ----
// js_skip 列出页面不读、cv 原样返回的配置项，只由 Go 侧核对。
const EFF = JSON.parse(fs.readFileSync(path.join(MODDIR, 'daemon/internal/conf/testdata/effective_cases.json'), 'utf8'));
let effN = 0;
for (const c of EFF.cases) {
  for (const k of Object.keys(c.eff)) {
    if (k in EFF.js_skip) continue;
    assert.strictEqual(P.cv(c.raw, k), c.eff[k], c.note + '：' + k + '，原始值 ' + JSON.stringify(c.raw));
    effN++;
  }
}
assert(effN > 0, '用例表没有页面要比对的项');
// 空配置：每一项的生效值就是守护的默认值（DEF 取自 xtcd defaults），不在表里再抄一遍
for (const k of P.CONF_KEYS) {
  if (k in EFF.js_skip) continue;
  assert.strictEqual(P.cv({}, k), DEF[k], '空配置：' + k);
}
console.log('PASS effective values match shared case table (' + effN + ' checks)');

// ---- 页面自己的部分：快照值的首尾空白、保护温度换算、草稿序列化 ----
assert.strictEqual(J(P.fuseVals({ TDIE_FUSE: '1250', FUSE_TEMP: '485' })), J({ b: 48.5, d: 125 }));
assert.strictEqual(P.cv({ CHARGE_CURVE: ' 400:1 ' }, 'CHARGE_CURVE'), '400:1');
const dch = P.draftOf('ch', { CHARGE_CURVE: '' });
assert.strictEqual(P.ser2(dch.rows), '400:18400 450:8000 480:5000'); assert.strictEqual(dch.hyst, 10);
assert.strictEqual(P.serRt(P.draftOf('rt', {}).rows), DEF.RUNTIME_CURVE);
assert.strictEqual(J(P.draftKv('ch', { rows: [[200, 18400], [430, 18400]], hyst: 40 })), J({ CHARGE_CURVE: '200:18400 430:18400', CHARGE_HYST: '40' }));
assert.strictEqual(J(P.draftKv('rt', { rows: [[200, 3628800, 4608000]], wd: 0, hyst: 20 })), J({ RUNTIME_CURVE: '200:3628800/4608000', RUNTIME_WITHDRAW: '0', RUNTIME_HYST: '20' }));
assert.strictEqual(J(P.draftKv('gpu', { rows: [], wd: 580, hyst: 0 })), J({ GPU_CURVE: '', GPU_WITHDRAW: '580', GPU_HYST: '0' }));
console.log('PASS draft serialization');

// ---- CPU / GPU 曲线的降温缓冲：草稿往返（配置 -> 草稿 -> apply 参数），两项原样带回 ----
const confH = { RUNTIME_CURVE: '420:3187200/4262400 500:2227200', RUNTIME_WITHDRAW: '570', RUNTIME_HYST: '35', GPU_CURVE: '480:578000000', GPU_WITHDRAW: '0', GPU_HYST: '5' };
const drt = P.draftOf('rt', confH), dgp = P.draftOf('gpu', confH);
assert.strictEqual(drt.hyst, 35); assert.strictEqual(dgp.hyst, 5);
assert.strictEqual(J(P.draftKv('rt', drt)), J({ RUNTIME_CURVE: '420:3187200/4262400 500:2227200', RUNTIME_WITHDRAW: '570', RUNTIME_HYST: '35' }));
assert.strictEqual(J(P.draftKv('gpu', dgp)), J({ GPU_CURVE: '480:578000000', GPU_WITHDRAW: '0', GPU_HYST: '5' }));
assert.strictEqual(P.draftOf('rt', {}).hyst, 20); assert.strictEqual(P.draftOf('gpu', { GPU_HYST: '80' }).hyst, 50);
assert.strictEqual(P.draftKv('rt', P.draftOf('rt', {})).RUNTIME_HYST, '20');
console.log('PASS runtime / gpu cooling buffer draft round trip');

let saveDone;
// ---- 保存链路：截取 app.js 里真实的 save()，三条草稿合成一次 apply，CPU/GPU 的降温缓冲随草稿写入 ----
{
  const sa = js.indexOf('async function save(){'), sb = js.indexOf('\nfunction discard(', sa);
  assert(sa >= 0 && sb > sa, 'save() 截取锚点缺失');
  const sctx = { calls: [], toasts: [] };
  vm.createContext(sctx);
  vm.runInContext(pure + js.slice(sa, sb) + `
    CONF_DEFAULT = ${JSON.stringify(DEF)};
    const S = { cf: {} };
    const D = { rt: null, gpu: null, ch: null };
    const baseDraft = w => draftOf(w, S.cf);
    async function apply(kv){ calls.push(kv); return false; }
    function toast(t){ toasts.push(t); }
    function render(){}
    this.D = D; this.save = save;`, sctx);
  sctx.D.rt = Object.assign(P.draftOf('rt', {}), { hyst: 35 });
  sctx.D.gpu = Object.assign(P.draftOf('gpu', {}), { rows: [[480, 578000000]], hyst: 0 });
  saveDone = sctx.save().then(() => {
    assert.strictEqual(sctx.calls.length, 1, '一次保存只发一次 apply');
    const kv = sctx.calls[0];
    assert.strictEqual(kv.RUNTIME_HYST, '35'); assert.strictEqual(kv.GPU_HYST, '0');
    assert.strictEqual(kv.GPU_CURVE, '480:578000000'); assert.strictEqual(kv.RUNTIME_CURVE, DEF.RUNTIME_CURVE);
    assert.strictEqual(kv.CHARGE_HYST, undefined, '未改的充电草稿不写');
    assert.strictEqual(sctx.D.rt, null); assert.strictEqual(sctx.D.gpu, null);
    assert.strictEqual(sctx.toasts[0], '已生效');
    console.log('PASS save sends RUNTIME_HYST / GPU_HYST with the curve drafts');
  });
}

// ---- 桥接：截取 app.js 里真实的 run()，假的 ksu.exec 与计时器在 vm 里定义（Error 与页面同一个 realm） ----
let bridgeDone;
{
  const ra = js.indexOf('function run(cmd){'), rb = js.indexOf('\nfunction shq(', ra);
  assert(ra >= 0 && rb > ra, 'run() 截取锚点缺失');
  // win：window 的初始值（源码）；ksu：window.ksu 的源码；fire：调用后立刻触发超时计时器。结果序列化后带回
  const call = (ksu, cmd, opt = {}) => {
    const c = {};
    vm.createContext(c);
    vm.runInContext(js.slice(ra, rb) + `
      var window = ${opt.win || '{}'};
      const timers = [], cleared = [];
      function setTimeout(f, ms){ timers.push({ f, ms }); return 7; }
      function clearTimeout(id){ cleared.push(id); }
      window.ksu = ${ksu};
      const left = () => Object.keys(window).filter(k => k.indexOf('ksu_cb_') === 0).length;
      const p = run(${JSON.stringify(cmd || 'cmd')});
      ${opt.fire ? 'timers[0].f();' : ''}
      this.out = p.then(v => ({ ok: true, v }), e => ({ ok: false, v: e.message, err: e instanceof Error }))
        .then(r => JSON.stringify(Object.assign(r, { left: left(), ms: timers.map(t => t.ms), cleared })));`, c);
    return c.out.then(JSON.parse);
  };
  const ok = (v, extra) => Object.assign({ ok: true, v, left: 0, ms: [15000], cleared: [7] }, extra);
  const bad = (v, extra) => Object.assign({ ok: false, v, err: true, left: 0, ms: [15000], cleared: [7] }, extra);
  const cb = body => '{ exec(cmd, opts, name){ ' + body + ' } }';
  const long = 'x'.repeat(70);
  const cases = [
    ['no ksu', call('undefined'), bad('KernelSU WebUI 接口不可用（请从 KernelSU 管理器的模块页面打开本页）', { ms: [], cleared: [] })],
    ['exec not a function', call('{ exec: 1 }'), bad('KernelSU WebUI 接口不可用（请从 KernelSU 管理器的模块页面打开本页）', { ms: [], cleared: [] })],
    ['callback ok', call(cb('if (opts !== "{}" || cmd !== "c1") throw new Error("args"); window[name](0, "out", "");'), 'c1'), ok('out')],
    ['callback code "0" without stdout', call(cb('window[name]("0", undefined, "e");')), ok('')],
    ['callback code null', call(cb('window[name](null, "o", "");')), ok('o')],
    ['callback fail: stderr first', call(cb('window[name](1, "o", " e \\n");')), bad('e')],
    ['callback fail: stdout when stderr empty', call(cb('window[name](2, " reason ", "");')), bad('reason')],
    ['callback fail: exit code', call(cb('window[name](3, "", undefined);')), bad('退出码 3')],
    ['late callback ignored', call(cb('const f = window[name]; f(0, "first", ""); f(1, "", "late");')), ok('first')],
    ['promise json ok', call(cb('return Promise.resolve(\'{"errno":0,"stdout":"js"}\');')), ok('js')],
    ['promise json ok without stdout', call(cb('return Promise.resolve(\'{"errno":0}\');')), ok('')],
    ['promise json errno: stderr', call(cb('return Promise.resolve(\'{"errno":2,"stderr":" bad ","stdout":"x"}\');')), bad('bad')],
    ['promise json errno: stdout', call(cb('return Promise.resolve(\'{"errno":2,"stdout":" why "}\');')), bad('why')],
    ['promise json errno: exit code', call(cb('return Promise.resolve(\'{"errno":5}\');')), bad('退出码 5')],
    ['promise plain text', call(cb('return Promise.resolve("plain");')), ok('plain')],
    ['promise null', call(cb('return Promise.resolve(null);')), ok('')],
    ['promise number parses as json without stdout', call(cb('return Promise.resolve(42);')), ok('')],
    ['promise rejects with Error', call(cb('return Promise.reject(new Error("boom"));')), bad('boom')],
    ['promise rejects with string', call(cb('return Promise.reject("raw");')), bad('raw')],
    ['sync json string', call(cb('return \'{"errno":0,"stdout":"sync"}\';')), ok('sync')],
    ['sync json errno', call(cb('return \'{"errno":4,"stderr":"no"}\';')), bad('no')],
    ['exec throws', call(cb('throw new Error("thrown");')), bad('thrown')],
    ['timeout', call(cb(''), long, { fire: true }), bad('命令超时：' + 'x'.repeat(60))],
    ['sync non-json string waits for timeout', call(cb('return "x";'), 'c2', { fire: true }), bad('命令超时：c2')],
    ['broken sync json waits for timeout', call(cb('return "{bad";'), 'c3', { fire: true }), bad('命令超时：c3')],
    ['callback name cannot be deleted', call(cb('window[name](0, "kept", "");'), 'c4', { win: 'new Proxy({}, { deleteProperty(){ throw new Error("locked"); } })' }), ok('kept', { left: 1 })],
  ];
  bridgeDone = Promise.all(cases.map(([name, got, want]) => got.then(g => assert.deepStrictEqual(g, want, name)))).then(() => console.log('PASS bridge run(): callback, promise, json, timeout and failure paths'));
}

// ---- 降频点读数：截取 pages.js 里真实的 renderTripCells() 与 kit.js 的 setText / setCls ----
{
  const ta = js.indexOf('function renderTripCells(kv, L){'), tb = js.indexOf('\nfunction renderChipSection(', ta);
  assert(ta >= 0 && tb > ta, 'renderTripCells() 截取锚点缺失');
  const line = name => js.split('\n').find(l => l.startsWith('function ' + name + '('));
  const tctx = {};
  vm.createContext(tctx);
  vm.runInContext(pure + js.slice(ta, tb) + '\n' + line('setText') + '\n' + line('setCls') + `
    let els = {};
    function $(id){ return els[id] || (els[id] = { textContent: '', className: '' }); }
    this.cells = (kv, L) => { els = {}; renderTripCells(kv, L); return JSON.stringify(['c-dyntj', 'c-hw', 'c-gt'].map(id => [els[id].textContent, els[id].className])); };`, tctx);
  const cells = (kv, L) => JSON.parse(tctx.cells(kv, L));
  assert.deepStrictEqual(cells({ dyntj: '100000', hwtrip: '100000', gpu_trip: '95000' }, { tjs: 'armed', tgt: 100000, own: true, dtjBad: false }),
    [['100000', 'num okc'], ['100.0°C', 'sv num okc'], ['95.0°C', 'sv num']]);
  assert.deepStrictEqual(cells({ dyntj: '120000', hwtrip: '95000' }, { tjs: 'guard', tgt: 100000, own: true, dtjBad: true }),
    [['120000', 'num bad'], ['95.0°C', 'sv num okc'], ['—', 'sv num']]);
  assert.deepStrictEqual(cells({ dyntj: 'x', hwtrip: '95000', gpu_trip: '0' }, { tjs: 'off', tgt: null, own: false, dtjBad: false }),
    [['—', 'num'], ['95.0°C', 'sv num'], ['—', 'sv num']]);
  assert.deepStrictEqual(cells({ hwtrip: '98000', gpu_trip: '98000' }, { tjs: 'armed', tgt: 98000, own: true, dtjBad: true }),
    [['—', 'num'], ['98.0°C', 'sv num okc'], ['98.0°C', 'sv num okc']]);
  assert.deepStrictEqual(cells({ dyntj: '95000', hwtrip: '95000' }, { tjs: 'fuse', tgt: 100000, own: true, dtjBad: false }),
    [['95000', 'num okc'], ['95.0°C', 'sv num okc'], ['—', 'sv num']]);
  console.log('PASS trip cells: text and highlight of every reading');
}

// ---- 曲线解析 ----
const rows = P.parseCurveRt('480:3628800/4608000 200:3628800 500:3628800/0 520:0');
assert.strictEqual(JSON.stringify(rows), JSON.stringify([[200, 3628800, ''], [480, 3628800, 4608000], [500, 3628800, 0], [520, 0, '']]));
assert.strictEqual(P.serRt(rows), '200:3628800 480:3628800/4608000 500:3628800/0 520:0/0');
assert.strictEqual(P.ser2(P.parseCurve2('450:10000 400:18400 bad 470:0')), '400:18400 450:10000 470:0');
assert.strictEqual(JSON.stringify(P.normRows([[450, 1], [400, 2], [450, 3]])), JSON.stringify([[400, 2], [450, 3]]));
assert.strictEqual(P.upperStep([[400, 1], [450, 2]], 399), 0);
assert.strictEqual(P.upperStep([[400, 1], [450, 2]], 450), 1);
assert.strictEqual(P.upperStep([[400, 1], [450, 2]], 451), 1);
assert.strictEqual(P.gpuMHz(578000000), '578 MHz'); assert.strictEqual(P.cpuMHz(3628800), '3628.8 MHz'); assert.strictEqual(P.chA(18400), '18.4 A'); assert.strictEqual(P.chA(8000), '8 A');
console.log('PASS curve parse and unit labels');

// ---- 事件 ----
const ev = P.parseEvents(['2026-10-08 11:55:17 [run] tj: dynamic_tj 95000 -> 105000 (armed)', '2026-10-08 11:55:17 [run] armed', '2026-10-08 11:55:19 [run] charge: bypass (batt=373)',
  '2026-10-08 13:04:30 [run] charge: limit:18400 (batt=420)', '2026-10-08 13:08:28 [run] config reloaded: RT=1 CH=1 TJ=1/105000'].join('\n'), 10);
// 新到旧；连续的充电事件只保留最新一条（放行被后来的封顶合并）
assert.strictEqual(ev[0].text, '设置已生效'); assert.strictEqual(ev[1].text, '充电封顶 18.4 A'); assert.strictEqual(ev[1].extra, '电池 42.0°C'); assert.strictEqual(ev[2].text, '芯片降频温度 105.0°C');
assert.strictEqual(ev.length, 3);
{
  const ev = P.parseEvents(['2026-11-13 16:45:50 [run] boost: 改回 1 失败（读回 0，节点可能被设为只读）', '2026-11-13 16:46:50 [run] boost: 关闭失败（读回 1，节点可能被设为只读）',
    '2026-11-13 16:47:50 [run] boost: disabled (Prime 上限降至 4396800)'].join('\n'), 8);
  assert.strictEqual(ev.map(e => e.text).join('|'), '超大核最高两档已关闭|超大核最高两档没能关闭|超大核最高两档没能重新开启');
  assert.strictEqual(ev[2].kind, 'warn'); assert.strictEqual(ev[2].extra, '节点可能被其他软件设为只读');
}
{
  // 非日志行跳过；充电、CPU、GPU 三类各自把连续的事件合成最新一条（含交给系统与不限制）
  const ev = P.parseEvents(['不是日志行', '2026-10-09 08:00:00 [run] charge: limit:6000 (batt=400)', '2026-10-09 08:01:00 [run] charge: original',
    '2026-10-09 08:02:00 [run] runtime: cap p0=3628800(s3) p6=4608000', '2026-10-09 08:03:00 [run] runtime: nolimit',
    '2026-10-09 08:04:00 [run] gpu: cap 578000000', '2026-10-09 08:05:00 [run] gpu: nolimit', ''].join('\n'), 10);
  assert.strictEqual(J(ev.map(e => [e.date, e.time, e.cat, e.text])), J([['10-09', '08:05', 'gpu', 'GPU 不限制'], ['10-09', '08:03', 'cpu', 'CPU 不限制'], ['10-09', '08:01', 'charge', '充电交给系统']]));
}
console.log('PASS events');

// ---- 预设：数值取自标定表、温度升序、交还温度高于末档；「激进」在任何温度都不比同组其他封顶预设更紧 ----
const tab = (f, k) => fs.readFileSync(path.join(MODDIR, f), 'utf8').split('\n').find(l => l.startsWith(k + '=')).slice(k.length + 1).trim().split(/\s+/).map(Number);
const F0 = tab('freq_table.conf', 'F0'), F6 = tab('freq_table.conf', 'F6'), G0 = tab('gpu_freq_table.conf', 'G0');
for (const w of ['rt', 'gpu', 'ch']) for (const p of P.PRESETS[w]) {
  const ts = p.rows.map(r => r[0]);
  assert(ts.every((t, i) => i === 0 || t > ts[i - 1]), w + ' ' + p.name + ' 温度须升序');
  for (const r of p.rows) {
    if (w === 'rt') assert((r[1] === 0 || F0.includes(r[1])) && (r[2] === 0 || F6.includes(r[2])), 'rt ' + p.name + ' 频率不在标定表 ' + r);
    if (w === 'gpu') assert(r[1] === 0 || G0.includes(r[1]), 'gpu ' + p.name + ' 频率不在标定表 ' + r);
    if (w === 'ch') assert(r[1] === 0 || P.CH_MA.includes(r[1]), 'ch ' + p.name + ' 电流不在可选项 ' + r);
  }
  // 每档温度是上界：末档管到交还温度为止，交还温度不低于末档温度；末档须真正封顶
  if (w !== 'ch') assert(p.wd === 0 || p.wd >= ts[ts.length - 1], w + ' ' + p.name + ' 交还温度不得低于末档');
  if (w !== 'ch') assert(p.rows[p.rows.length - 1][1] > 0, w + ' ' + p.name + ' 末档须封顶');
  if (w === 'ch') {
    // 高于末档仍按末档：末档须是非零封顶，且电流随温度不增
    assert(p.rows[p.rows.length - 1][1] > 0, 'ch ' + p.name + ' 末档须封顶');
    assert(p.rows.every((r, i) => i === 0 || r[1] <= p.rows[i - 1][1]), 'ch ' + p.name + ' 电流须随温度不增');
  }
}
// 某温度下的上限（每档温度是上界）：CPU/GPU 的 0 档为不限（Infinity）；到达交还温度或充电零值档为交给系统（-1，按最紧计）
const capAt = (w, p, t) => {
  const k = w === 'rt' ? 2 : 1;   // CPU 两簇，GPU 与充电各一个值
  if (w !== 'ch' && p.wd > 0 && t >= p.wd) return Array(k).fill(-1);
  const r = p.rows[P.upperStep(p.rows, t)];
  if (w === 'ch') return [r[1] === 0 ? -1 : r[1]];
  return r.slice(1).map(v => v === 0 ? Infinity : v);   // CPU/GPU 的 0 = 不限
};
const byName = (w, n) => { const p = P.PRESETS[w].find(x => x.name === n); assert(p, w + ' 缺少预设 ' + n); return p; };
for (const [w, others] of [['rt', ['温和', '保守']], ['gpu', ['温和', '平衡']], ['ch', ['标准', '保守']]]) {
  const hot = byName(w, '激进');
  for (const n of others) for (let t = 300; t <= 700; t++) {
    const x = capAt(w, hot, t), y = capAt(w, byName(w, n), t);
    x.forEach((v, i) => assert(v >= y[i], w + ' 激进在 ' + t / 10 + '°C 比' + n + '更紧'));
  }
}
console.log('PASS presets');

// ---- 档位与曲线的文字说明：页面上的档位文字、档位按钮的名字、曲线图的文字版都出自这几个函数 ----
{
  const fq = { f0: [3628800, 3513600, 3398400], f6: [4608000, 4512000, 4396800] };
  // 超大核「跟随」取与性能核同档位的一档；性能核不限时超大核也不限
  assert.strictEqual(P.primeOf([430, 3513600, ''], fq), 4512000);
  assert.strictEqual(P.primeOf([430, 0, ''], fq), 4608000);
  assert.strictEqual(P.primeOf([430, 3513600, 0], fq), 4608000);
  assert.strictEqual(P.primeOf([430, 3513600, 4396800], fq), 4396800);
  assert.strictEqual(P.stepPlain('rt', [430, 3513600, ''], fq), '性能核 3.51 GHz，超大核 4.51 GHz（跟随）');
  assert.strictEqual(P.stepPlain('rt', [430, 0, ''], fq), '性能核 不限，超大核 不限');
  assert.strictEqual(P.stepPlain('rt', [430, 3513600, 4396800], fq), '性能核 3.51 GHz，超大核 4.40 GHz');
  assert.strictEqual(P.stepPlain('gpu', [480, 1200000000], fq), '封顶 1200 MHz');
  assert.strictEqual(P.stepPlain('gpu', [480, 0], fq), '不限制');
  assert.strictEqual(P.stepPlain('ch', [420, 18400], fq), '封顶 18.4 A');
  assert.strictEqual(P.stepPlain('ch', [480, 0], fq), '交给系统');
  assert.strictEqual(P.curveSummary('ch', { rows: [[420, 18400], [450, 6000]], hyst: 20 }, 426, fq),
    '充电曲线，按电池温度，共 2 档。第 1 档，42.0°C 及以下，封顶 18.4 A；第 2 档，45.0°C 及以下，封顶 6 A。电池现在 42.6°C，按第 2 档。');
  assert.strictEqual(P.curveSummary('gpu', { rows: [[480, 1200000000]], wd: 620, hyst: 20 }, 392, fq),
    'GPU 上限曲线，按机身温度，共 1 档。第 1 档，48.0°C 及以下，封顶 1200 MHz。62.0°C 起交给系统。机身现在 39.2°C，按第 1 档。');
  assert.strictEqual(P.curveSummary('rt', { rows: [[430, 3513600, '']], wd: 600, hyst: 20 }, 615, fq),
    'CPU 上限曲线，按机身温度，共 1 档。第 1 档，43.0°C 及以下，性能核 3.51 GHz，超大核 4.51 GHz（跟随）。60.0°C 起交给系统。机身现在 61.5°C，已交给系统。');
  assert.strictEqual(P.curveSummary('rt', { rows: [[430, 0, '']], wd: 0, hyst: 20 }, null, fq),
    'CPU 上限曲线，按机身温度，共 1 档。第 1 档，43.0°C 及以下，性能核 不限，超大核 不限。过热也不交给系统。');
  assert.strictEqual(P.curveSummary('ch', { rows: [], hyst: 20 }, 400, fq), '充电曲线：还没有档位。');
}
console.log('PASS step and curve text');

// ---- 页面骨架的无障碍约定（docs/webui.md「无障碍与自动化」）：只查 index.html 里写死的部分， ----
// ---- 脚本生成的部分（档位、保护行、对话框）由 xtctool webui-agent audit 在浏览器里查 ----
{
  const tags = Array.from(html.matchAll(/<([a-z0-9]+)((?:\s+[a-z-]+(?:="[^"]*")?)*)\s*>/g), m => {
    const attrs = {};
    for (const a of m[2].matchAll(/([a-z-]+)(?:="([^"]*)")?/g)) attrs[a[1]] = a[2] === undefined ? '' : a[2];
    return { tag: m[1], attrs, at: m.index, end: m.index + m[0].length };
  });
  const ids = tags.filter(t => t.attrs.id !== undefined).map(t => t.attrs.id);
  assert.strictEqual(new Set(ids).size, ids.length, 'index.html 里有重复的 id：' + ids.filter((x, i) => ids.indexOf(x) !== i).join(' '));
  const idSet = new Set(ids);
  // 引用别的元素的属性都指向存在的 id
  for (const t of tags) for (const k of ['aria-labelledby', 'aria-describedby', 'aria-controls', 'for']) {
    if (t.attrs[k] === undefined || t.attrs[k].indexOf('sheetTitle') >= 0) continue;   // sheetTitle 在对话框打开时才生成
    for (const ref of t.attrs[k].split(/\s+/)) assert(idSet.has(ref), '<' + t.tag + ' ' + k + '="' + t.attrs[k] + '"> 指向不存在的 id ' + ref);
  }
  // 能点的东西是 <button>：带 data-act / data-go / data-tab 的元素（#scrim 是遮罩，点它等于「取消」，对话框里另有取消按钮）
  for (const t of tags) {
    if (t.attrs['data-act'] === undefined && t.attrs['data-go'] === undefined && t.attrs['data-tab'] === undefined) continue;
    if (t.attrs.id === 'scrim') continue;
    assert.strictEqual(t.tag, 'button', '可点击的元素必须是 <button>：<' + t.tag + ' id="' + (t.attrs.id || '') + '">');
  }
  // 每个按钮有名字：aria-label，或标签里的文字；全页不重名
  const names = [];
  for (const t of tags.filter(x => x.tag === 'button')) {
    const inner = html.slice(t.end, html.indexOf('</button>', t.end)).replace(/<[^>]+>/g, '').replace(/\s+/g, ' ').trim();
    const name = t.attrs['aria-label'] || inner;
    assert(name && name !== '—', '按钮没有名字：id="' + (t.attrs.id || '') + '"');
    names.push((t.attrs.role || 'button') + ' ' + name);
  }
  assert.strictEqual(new Set(names).size, names.length, '按钮重名：' + names.filter((x, i) => names.indexOf(x) !== i).join('；'));
  // 开关：role=switch、有 aria-checked 与 aria-label；所在的行带同名 data-sw，或开关自己带（总开关）
  const sws = tags.filter(t => t.attrs.role === 'switch');
  assert.strictEqual(sws.length, 9, '开关应有 9 个');
  for (const t of sws) {
    assert(t.tag === 'button' && t.attrs['aria-checked'] !== undefined && t.attrs['aria-label'], '开关不完整：' + t.attrs.id);
    const key = t.attrs.id.replace(/^sw-/, '');
    assert(tags.some(x => x.attrs['data-sw'] === key), '开关 ' + key + ' 没有对应的 data-sw');
    assert(js.indexOf('  ' + key + ": ['") >= 0, '开关 ' + key + ' 没有提示文案（SW_MSG）');
  }
  // 导航：每个 tab 对应一个 tabpanel，互相指向
  const tabs = tags.filter(t => t.attrs.role === 'tab'), panels = tags.filter(t => t.attrs.role === 'tabpanel');
  assert(tabs.length === panels.length && tabs.length > 1);
  for (const t of tabs) {
    const p = panels.find(x => x.attrs.id === t.attrs['aria-controls']);
    assert(p && p.attrs['aria-labelledby'] === t.attrs.id && p.attrs.id === 'pg-' + t.attrs['data-tab'], '导航项与页面不对应：' + t.attrs.id);
    assert(js.indexOf(t.attrs['data-tab'] + ": '") >= 0, 'TAB_NAME 缺少 ' + t.attrs['data-tab']);
  }
  assert.strictEqual(tabs.filter(t => t.attrs['aria-selected'] === 'true').length, 1);
  assert.strictEqual(panels.filter(p => p.attrs.hidden === undefined).length, 1, '初始只显示一页');
  // 跳转目标存在
  for (const t of tags) {
    if (t.attrs['data-go'] !== undefined) assert(idSet.has('pg-' + t.attrs['data-go']), 'data-go 指向不存在的页面 ' + t.attrs['data-go']);
    if (t.attrs['data-to'] !== undefined) assert(idSet.has(t.attrs['data-to']), 'data-to 指向不存在的 id ' + t.attrs['data-to']);
  }
  // 对话框、提示、操作记录、读取状态的固定节点
  const byId = id => tags.find(t => t.attrs.id === id);
  assert(byId('sheet').attrs.role === 'dialog' && byId('sheet').attrs['aria-modal'] === 'true' && byId('sheet').attrs.hidden !== undefined);
  assert.strictEqual(byId('toast').attrs.role, 'status');
  assert.strictEqual(byId('oplog').attrs.role, 'log');
  assert.strictEqual(byId('errbox').attrs.role, 'alert');
  assert.strictEqual(byId('main').attrs['aria-busy'], 'true', 'main 初始为读取中');
  // 图标：页面与脚本里用到的名字都在 icons.js 里；icons.js 里没有用不到的
  const iconSrc = fs.readFileSync(path.join(WEBROOT, 'icons.js'), 'utf8');
  const have = new Set(Array.from(iconSrc.matchAll(/^ {2}([A-Za-z]+): \[/gm), m => m[1]));
  const used = new Set(Array.from(html.matchAll(/data-ic="([A-Za-z]+)"/g), m => m[1]).concat(Array.from(js.matchAll(/\bicon\('([A-Za-z]+)'/g), m => m[1])));
  assert.strictEqual(JSON.stringify(Array.from(used).sort()), JSON.stringify(Array.from(have).sort()), '用到的图标与 icons.js 不一致');
  assert(iconSrc.indexOf('aria-hidden="true"') >= 0, '图标必须 aria-hidden');
}
console.log('PASS page skeleton accessibility contract');

// ---- 脚本生成部分的无障碍行为：把页面函数放进 vm，配一个只记属性与焦点的假 DOM 跑一遍 ----
// 这里核对的是页面代码做了什么（写哪些属性、把焦点交给谁、Esc 调不调关闭）；inert 与焦点在真实浏览器里的效果靠真机验收。
{
  const srcOf = f => jsFiles[srcs.indexOf(f)];
  // fnSrc：取出顶层函数（含 async）的源码，到下一个行首的 } 为止
  const fnSrc = (src, name) => {
    const at = src.search(new RegExp('^(async )?function ' + name + '\\(', 'm'));
    assert(at >= 0, '找不到函数 ' + name);
    return src.slice(at, src.indexOf('\n}', at) + 2);
  };
  const fakeDom = () => {
    const doc = { els: {}, activeElement: null };
    const el = id => {
      const attrs = {}, kids = [];
      const e = { id, className: '', hidden: false, inert: false, isConnected: true, innerHTML: '', textContent: '', children: kids,
        getAttribute: k => (k in attrs ? attrs[k] : null), setAttribute: (k, v) => { attrs[k] = String(v); }, removeAttribute: k => { delete attrs[k]; },
        focus: () => { doc.activeElement = e; }, classList: { add() {}, remove() {} },
        querySelector: sel => kids.find(c => '.' + c.className === sel) || null,
        appendChild: c => { c.remove = () => kids.splice(kids.indexOf(c), 1); kids.push(c); } };
      return e;
    };
    doc.getElementById = id => doc.els[id] || (doc.els[id] = el(id));
    doc.createElement = () => el('');
    return doc;
  };
  // 开关：每个 role=switch 都有 aria-describedby（上面已核对它指向存在的 id）；处理中 aria-busy=true，结束后去掉
  for (const t of Array.from(html.matchAll(/<button\b[^>]*\brole="switch"[^>]*>/g), m => m[0])) {
    assert(/\saria-describedby="[^"]+"/.test(t), '开关缺 aria-describedby（指向它的实时说明）：' + (t.match(/id="([^"]+)"/) || [])[1]);
  }
  {
    const document = fakeDom(), c = { document, busy: [] };
    vm.createContext(c);
    vm.runInContext('const $ = id => document.getElementById(id); const S = { cf: {} }; const SW_CONFIRM_OFF = {}, SW_CONFIRM_ON = {}, LAYER_KEYS = [];' +
      'const SW_MSG = { K: ["开", "关"] }; const cv = () => "0", toast = () => {}, render = () => {}, saveText = () => "";' +
      'async function apply(){ busy.push($("sw-K").getAttribute("aria-busy")); return false; }\n' + fnSrc(srcOf('app.js'), 'flip') + '\nthis.flip = flip;', c);
    c.flip('K').then(() => {
      assert.strictEqual(c.busy[0], 'true', '开关处理中须设 aria-busy="true"');
      assert.strictEqual(document.getElementById('sw-K').getAttribute('aria-busy'), null, '开关处理完须去掉 aria-busy');
      console.log('PASS switch aria-busy while saving');
    }, e => { console.error(e); process.exitCode = 1; });
  }
  // 导航：tablist 下的 tab；有未保存的更改时说明指向「有未保存的更改」，保存后去掉
  assert(/<[^>]+\brole="tablist"/.test(html), '底部导航须是 role="tablist"');
  assert(/<span id="dirtyNote" hidden>有未保存的更改<\/span>/.test(html), '#dirtyNote 的文字须为「有未保存的更改」');
  {
    const document = fakeDom(), c = { document };
    vm.createContext(c);
    vm.runInContext('const $ = id => document.getElementById(id);' + fnSrc(srcOf('kit.js'), 'setAttr') + '\n' + fnSrc(srcOf('app.js'), 'tabDirty') + '\nthis.tabDirty = tabDirty;', c);
    const tab = document.getElementById('tab-perf');
    c.tabDirty('perf', true);
    assert.strictEqual(tab.getAttribute('aria-describedby'), 'dirtyNote', '有未保存的更改时导航项须 aria-describedby="dirtyNote"');
    c.tabDirty('perf', false);
    assert.strictEqual(tab.getAttribute('aria-describedby'), null, '保存后导航项须去掉 aria-describedby');
  }
  // 对话框：role 为 dialog / alertdialog，打开时背景 inert、焦点进对话框，校验原因在 role=alert 段，关闭后焦点回到打开它的控件
  {
    const document = fakeDom(), c = { document };
    vm.createContext(c);
    vm.runInContext(srcOf('kit.js') + '\nthis.openDialog = openDialog; this.closeDialog = closeDialog; this.INERT_IDS = INERT_IDS;', c);
    const opener = document.getElementById('opener'), sheet = document.getElementById('sheet');
    opener.focus();
    for (const alert of [false, true]) {
      c.openDialog({ title: '标题', buttons: [{ act: 'close', text: '取消' }], alert });
      assert.strictEqual(sheet.getAttribute('role'), alert ? 'alertdialog' : 'dialog', '对话框 role 须为 dialog，确认框为 alertdialog');
      assert(c.INERT_IDS.length > 0 && c.INERT_IDS.every(id => document.getElementById(id).inert), '对话框打开时背景须 inert');
      assert.strictEqual(document.activeElement, sheet, '对话框打开时焦点须进对话框');
      assert(/id="sheetErr" role="alert"/.test(document.getElementById('sheetBody').innerHTML), '校验原因须写在对话框内 role="alert" 的段落');
      c.closeDialog();
      assert(c.INERT_IDS.every(id => !document.getElementById(id).inert) && sheet.hidden, '对话框关闭后须隐藏并解除背景 inert');
      assert.strictEqual(document.activeElement, opener, '对话框关闭后焦点须回到打开它的控件');
    }
  }
  // Esc 等于取消：页面的 keydown 处理在有对话框时调用 closeDialog
  {
    const main = srcOf('main.js'), at = main.indexOf("document.addEventListener('keydown', ");
    assert(at >= 0, 'main.js 须有 keydown 处理（Esc 关闭对话框）');
    const handler = main.slice(at + "document.addEventListener('keydown', ".length, main.indexOf('\n});', at) + 2);
    const c = { closed: 0 };
    vm.createContext(c);
    vm.runInContext('var DLG = {}; function closeDialog(){ closed++; }\nthis.h = ' + handler + ';', c);
    c.h({ key: 'Escape', target: {} });
    assert.strictEqual(c.closed, 1, '有对话框时按 Esc 须调用 closeDialog（等于取消）');
  }
  // 不用浏览器自带的 confirm：确认一律走 confirmDialog
  srcs.forEach((f, i) => {
    const hit = jsFiles[i].split('\n').findIndex(l => /(^|[^\w.$]|window\.)confirm\s*\(/.test(l.replace(/\/\/.*$/, '')));
    assert(hit < 0, f + ':' + (hit + 1) + ' 用了浏览器自带的 confirm()，改用 kit.js 的 confirmDialog');
  });
}
console.log('PASS scripted accessibility behaviour');

// 保存链路与桥接用例是异步的：都通过后才算全部通过；有 Promise 一直不落定时进程也会以 0 退出，退出前补查
let allPass = false;
process.on('exit', code => { if (code === 0 && !allPass) { console.error('FAIL 异步用例没有落定'); process.exitCode = 1; } });
Promise.all([saveDone, bridgeDone]).then(() => { allPass = true; console.log('ALL PASS'); }, e => { console.error(e); process.exitCode = 1; });
