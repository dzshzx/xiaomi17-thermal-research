// Offline tests of actual page code; no KernelSU bridge or DOM integration.
// 页面把「数据 -> 文本」的换算集中在 `// ==== pure:begin ====` 与 `// ==== pure:end ====` 之间，
// 本脚本只截取这一段在 vm 中执行，DOM 与桥接部分只做语法检查。
const fs = require('fs');
const path = require('path');
const vm = require('vm');
const assert = require('assert');
const html = fs.readFileSync(path.join(__dirname, '../module/v2/webroot/index.html'), 'utf8');
const js = html.split('<script>')[1].split('</script>')[0];
new vm.Script(js);
console.log('PASS full page syntax');

const a = js.indexOf('// ==== pure:begin ===='), b = js.indexOf('// ==== pure:end ====');
assert(a >= 0 && b > a, 'pure block markers missing');
const ctx = {};
vm.createContext(ctx);
vm.runInContext(js.slice(a, b) + '\nthis.api = { tripLabel, effLabel, parseCurveRt, serRt, parseCurve2, ser2, normRows, activeStep, chargeStatus, layerInfo, heroState, parseEvents, gpuMHz, cpuMHz, chA, cv, CONF_DEFAULT, draftOf, fuseVals, guardLive, tjEff, parseKv, chipCard, cpuCard, gpuCard, STATE_STALE_S };', ctx);
const P = ctx.api;

// 曲线解析与序列化往返；旧格式「0」档被忽略；同温去重
const rt = '480:3628800/4608000 200:3628800 500:3628800/0 520:0';
const rows = P.parseCurveRt(rt);
assert.deepStrictEqual(JSON.parse(JSON.stringify(rows)), [[200, 3628800, ''], [480, 3628800, 4608000], [500, 3628800, 0]]);
assert.strictEqual(P.serRt(rows), '200:3628800 480:3628800/4608000 500:3628800/0');
assert.strictEqual(P.ser2(P.parseCurve2('450:10000 400:18400 bad 470:0')), '400:18400 450:10000 470:0');
assert.deepStrictEqual(JSON.parse(JSON.stringify(P.normRows([[450, 1], [400, 2], [450, 3]]))), [[400, 2], [450, 3]]);
assert.strictEqual(P.activeStep([[400, 1], [450, 2]], 399), -1);
assert.strictEqual(P.activeStep([[400, 1], [450, 2]], 450), 1);
console.log('PASS curve parse and serialize');

assert.strictEqual(P.gpuMHz(578000000), '578 MHz');
assert.strictEqual(P.cpuMHz(3628800), '3628.8 MHz');
assert.strictEqual(P.chA(18400), '18.4 A');
assert.strictEqual(P.chA(8000), '8 A');
console.log('PASS unit labels');

for (const [kv, text] of [[{ ch_mode: 'error' }, '交还系统失败'], [{ ch_mode: 'original' }, '由系统控制'], [{ ch_mode: 'limit:5000', usb: '1' }, '限流 5 A'],
  [{ ch_mode: 'bypass' }, '未限流'], [{ ch_mode: 'limit:9000', usb: '0' }, '未接电']]) {
  assert(P.chargeStatus(kv).text.includes(text), JSON.stringify(kv));
}
console.log('PASS charge status labels');

const L1 = P.layerInfo({ layer: 'active', layer_set: 'nogpu', tj_state: 'armed', tj_target: '105000', tj_guard: '107000', tj_max: '98200', dyntj: '105000' }, {});
assert.strictEqual(L1.tjBadge.text, '生效'); assert.strictEqual(L1.gBadge.text, '已取消'); assert.strictEqual(L1.layerBadge.text, '已接管'); assert(!L1.dtjBad);
const L2 = P.layerInfo({ layer: 'active', layer_set: 'nogpu', tj_state: 'guard', tj_max: '107400', dyntj: '95000' }, {});
assert.strictEqual(L2.tjBadge.text, '过热保护中'); assert(L2.tjLine.includes('95°C'));
const L3 = P.layerInfo({ layer: 'skip:conflict_eclipse', tj_state: 'off', dyntj: '0' }, {});
assert.strictEqual(L3.layerBadge.text, '未接管'); assert(L3.layerLine.includes('其他温控模块')); assert.strictEqual(L3.tjBadge.text, '系统默认');
const L4 = P.layerInfo({ layer: 'active', layer_set: 'base', tj_state: 'fuse', dyntj: '95000' }, {});
assert(L4.gLine.includes('暂时恢复系统 GPU 限频'));
const L5 = P.layerInfo({ layer: 'off', tj_state: 'off', dyntj: '1105105' }, { TJ_LAYER: '0' });
assert(L5.dtjBad); assert(L5.gLine.includes('需先打开'));
console.log('PASS layer and Tj status labels');

assert.strictEqual(P.heroState({}, {}, false).title, '后台服务没有运行');
assert.strictEqual(P.heroState({}, { ENABLE: '0' }, true).title, '已停用');
assert(P.heroState({ mode: 'TRIPPED', trip_src: 'batt' }, { REARM_TEMP: '430', REARM_HOLD: '120' }, true).sub.includes('43.0°C'));
assert(P.heroState({ mode: 'TRIPPED', trip_src: 'tdie' }, {}, true).title.includes('充电芯片'));
assert.strictEqual(P.heroState({ mode: 'ARMED', tj_state: 'guard' }, {}, true).lv, 'warn');
const ok = P.heroState({ mode: 'ARMED', layer: 'active', tj_state: 'armed', tj_target: '105000', rt_active: '1', ch_mode: 'limit:9000', usb: '1' }, {}, true);
assert.strictEqual(ok.lv, 'ok'); assert(ok.sub.includes('105°C') && ok.sub.includes('限流 9 A'), ok.sub);
console.log('PASS overall status');

const log = [
  '2026-10-07 18:40:13 [run] start v: ENABLE=1',
  '2026-10-07 18:40:13 [run]   RT_CURVE=x',
  '2026-10-07 18:40:34 [run] layer: applied 105 files (nogpu)',
  '2026-10-07 18:40:34 [run] layer: off/ -> active/nogpu',
  '2026-10-07 18:43:46 [run] tj: guard trip (tj=107000 >= 107000 for 6s)',
  '2026-10-07 18:45:56 [run] charge: limit:12000 (batt=439)',
  '2026-10-07 18:46:00 [run] charge: limit:15000 (batt=430)',
  '2026-10-07 18:46:25 [run] charge: limit:12000 (batt=441)',
  '2026-10-07 18:47:22 [run] runtime: cap p0=3628800(s0) p6=4396800(s2) body=502',
  '2026-10-07 18:49:26 [run] tj: guard re-armed (tj=55800 <= 95000 for 60s)',
  'garbage line'
].join('\n');
const ev = P.parseEvents(log, 10);
assert.deepStrictEqual(Array.from(ev, e => e.text), ['芯片过热保护解除', 'CPU 上限 3.63 / 4.40 GHz', '充电限流 12 A', '芯片过热保护触发', '已接管系统温控（含 GPU）', '后台服务启动']);
assert.strictEqual(ev[2].extra, '电池 44.1°C');   // 连续三次充电档变化合并为最新一条
assert.strictEqual(ev[3].kind, 'err');
console.log('PASS event timeline');

assert.strictEqual(P.effLabel('DEBUG_FORCE_CLIENT type=Min v=10000'), '10 A · 本模块设定');
assert.strictEqual(P.effLabel('jeita type=Min v=12204'), '12.2 A · 系统电池温度保护');
assert.strictEqual(P.effLabel(''), '—');
// 页面可见文字不得出现内部术语（注释与代码标识符除外：只查引号内中文串与 HTML 文本）
const visible = html.replace(/<!--[\s\S]*?-->/g, '').replace(/^\s*\/\/.*$/gm, '');
const strs = (visible.match(/'[^'\n]*[\u4e00-\u9fff][^'\n]*'|>[^<>]*[\u4e00-\u9fff][^<>]*</g) || []).join('\n');
for (const w of ['原厂', '守护', '武装', '保险丝', '阈值', '持有', '载荷', '配置层', 'Prime', '体感', '回差', 'CP die', '台账', 'MONITOR', 'mi_thermald', 'Tj 保险', '放行']) {
  assert(!strs.includes(w), '界面文字含内部术语：' + w);
}
console.log('PASS plain-language labels');

assert.strictEqual(P.tripLabel({ tj_state: 'armed', trip_bad: '0', trip_fixes: '0' }).text, '全部生效');
assert(P.tripLabel({ tj_state: 'armed', trip_bad: '0', trip_fixes: '2' }).text.includes('改正 2 次'));
assert.strictEqual(P.tripLabel({ tj_state: 'guard', trip_bad: '1', trip_fixes: '0' }).cls, 'b-warn');
assert.strictEqual(P.tripLabel({ tj_state: 'off', trip_bad: '0' }).text, '未接管，不核对');
console.log('PASS trip readback label');

const ev2 = P.parseEvents('2026-10-07 20:30:01 [run] tj: trip mismatch 1 (want 105000): fixed 1 failed 0\n', 5);
assert.strictEqual(ev2[0].text, '降频点已自动改正'); assert.strictEqual(ev2[0].extra, '1 个，按 105.0°C');
console.log('PASS trip repair event');

// 有效配置合同：页面默认值必须与 run.sh load_conf 的内置默认逐键一致（空值、缺键、0 回落同义）
const runSh = fs.readFileSync(path.join(__dirname, '../module/v2/run.sh'), 'utf8');
const lc = runSh.split('\nload_conf() {\n')[1].split('  [ -f "$CONF" ]')[0];
const runDef = {};
for (const m of lc.matchAll(/([A-Z_]+)=("[^"]*"|[^;\s]*)/g)) runDef[m[1]] = m[2].replace(/^"|"$/g, '');
assert(Object.keys(runDef).length >= 25, 'load_conf defaults not parsed: ' + Object.keys(runDef).length);
assert.deepStrictEqual(JSON.parse(JSON.stringify(P.CONF_DEFAULT)), runDef);
console.log('PASS page defaults match run.sh');

// 未写值的字段按守护实际生效值显示，原样保存不改变保护
assert.deepStrictEqual(JSON.parse(JSON.stringify(P.fuseVals({ TDIE_FUSE: '', FUSE_TEMP: '' }))), { b: 48, d: 85 });
assert.deepStrictEqual(JSON.parse(JSON.stringify(P.fuseVals({}))), { b: 48, d: 85 });
assert.deepStrictEqual(JSON.parse(JSON.stringify(P.fuseVals({ TDIE_FUSE: '0', FUSE_TEMP: 'x' }))), { b: 48, d: 85 });
assert.deepStrictEqual(JSON.parse(JSON.stringify(P.fuseVals({ TDIE_FUSE: '850', FUSE_TEMP: '485' }))), { b: 48.5, d: 85 });
assert.deepStrictEqual(JSON.parse(JSON.stringify(P.fuseVals({ TDIE_FUSE: '1100', FUSE_TEMP: '480' }))), { b: 48, d: 110 });
const dch = P.draftOf('ch', { CHARGE_CURVE: '' });
assert.strictEqual(P.ser2(dch.rows), '400:8000 450:5000 480:0'); assert.strictEqual(dch.hyst, 10);
assert.strictEqual(P.ser2(P.draftOf('ch', { CHARGE_CURVE: '400:18400' }).rows), '400:18400');
assert.strictEqual(P.draftOf('rt', { RUNTIME_WITHDRAW: '' }).wd, 570);
assert.strictEqual(P.draftOf('rt', { RUNTIME_WITHDRAW: '0' }).wd, 0);
assert.strictEqual(P.serRt(P.draftOf('rt', {}).rows), runDef.RUNTIME_CURVE);
assert.strictEqual(P.draftOf('gpu', { GPU_WITHDRAW: '580', GPU_CURVE: '200:1200000000' }).wd, 580);
console.log('PASS effective values for unset fields');

// 芯片温度读不到、CPU 上限没写进去：明确提示，不显示为正常
const Lf = P.layerInfo({ layer: 'active', layer_set: 'nogpu', tj_state: 'fault', tj_max: '', dyntj: '95000' }, {});
assert(Lf.own); assert.strictEqual(Lf.tjBadge.cls, 'b-err'); assert(Lf.tjBadge.text.includes('读不到')); assert(Lf.tjLine.includes('95°C'));
const hf = P.heroState({ mode: 'ARMED', layer: 'active', tj_state: 'fault' }, {}, true);
assert.strictEqual(hf.lv, 'warn'); assert(hf.title.includes('读不到'));
const hr4 = P.heroState({ mode: 'ARMED', layer: 'active', tj_state: 'armed', tj_target: '105000', rt_desc: 'release_error', rt_active: '0' }, {}, true);
assert.strictEqual(hr4.lv, 'warn'); assert(hr4.title.includes('交还'), hr4.title);
const Lrf = P.layerInfo({ layer: 'skip:record_failed', tj_state: 'off' }, {});
assert(Lrf.layerLine.includes('没有接管') && !Lrf.layerLine.includes('record'), Lrf.layerLine);
const he = P.heroState({ mode: 'ARMED', layer: 'active', tj_state: 'armed', tj_target: '105000', rt_desc: 'error', rt_active: '0' }, {}, true);
assert.strictEqual(he.lv, 'warn'); assert(he.title.includes('CPU'));
console.log('PASS sensor fault and cap failure labels');

// 配置层撤不净：明确报错，不显示为「系统默认」
const Le = P.layerInfo({ layer: 'error:revert', tj_state: 'off', dyntj: '95000' }, {});
assert.strictEqual(Le.layerBadge.cls, 'b-err'); assert(Le.layerLine.includes('95°C'), Le.layerLine);
const hr = P.heroState({ mode: 'ARMED', layer: 'error:revert', tj_state: 'off' }, {}, true);
assert.strictEqual(hr.lv, 'warn'); assert(hr.title.includes('没能撤回'), hr.title);
const Lr = P.layerInfo({ layer: 'error:restore', tj_state: 'off', dyntj: '95000' }, {});
assert.strictEqual(Lr.layerBadge.text, '待恢复'); assert.strictEqual(Lr.layerBadge.cls, 'b-warn'); assert(Lr.layerLine.includes('已撤回'), Lr.layerLine);
assert.strictEqual(Le.layerBadge.text, '撤回失败');
console.log('PASS layer revert failure label');

// 第五轮 W2：页面回落规则与守护一致（开关只认 0/1、芯片阈值范围与相互关系、缓冲非数字）
assert.strictEqual(P.cv({ ENABLE: 'yes' }, 'ENABLE'), '1');
assert.strictEqual(P.heroState({ mode: 'ARMED' }, { ENABLE: 'yes' }, true).title, '运行中');
assert.strictEqual(P.cv({ GPU_ENABLE: '2' }, 'GPU_ENABLE'), '0');
assert.strictEqual(P.cv({ TJ_TARGET: 'abc' }, 'TJ_TARGET'), '105000');
assert.strictEqual(P.cv({ TJ_TARGET: '100000', TJ_GUARD: '99000' }, 'TJ_GUARD'), '102000');
assert.strictEqual(P.cv({ TJ_TARGET: '105000', TJ_GUARD: '103000' }, 'TJ_GUARD'), '107000');
assert.strictEqual(P.cv({ TJ_TARGET: '95000', TJ_GUARD: '100000', TJ_GUARD_REARM: '100000' }, 'TJ_GUARD_REARM'), '95000');
assert.strictEqual(P.cv({ TJ_TARGET: '0100000' }, 'TJ_TARGET'), '100000');
assert.strictEqual(P.cv({ CHARGE_HYST: 'abc' }, 'CHARGE_HYST'), '10');
assert.strictEqual(P.cv({ CHARGE_HYST: '80' }, 'CHARGE_HYST'), '50');
assert.strictEqual(P.cv({ CHARGE_HYST: '08' }, 'CHARGE_HYST'), '8');
assert.strictEqual(P.draftOf('ch', { CHARGE_HYST: 'abc' }).hyst, 10);
assert.strictEqual(P.cv({ RUNTIME_WITHDRAW: 'x' }, 'RUNTIME_WITHDRAW'), '0');
assert.strictEqual(P.cv({ FUSE_TEMP: '0485' }, 'FUSE_TEMP'), '485');
console.log('PASS page fallback matches daemon');

// 与 run.sh tj_conf_check 逐组对照：同一组输入，页面与守护得出同样的生效值
{
  const cp = require('child_process');
  const fnSrc = name => { const m = runSh.match(new RegExp('^' + name + '\\(\\).*?^}\\n', 'ms')); assert(m, name); return m[0]; };
  const groups = [{}, { TJ_TARGET: 'abc' }, { TJ_TARGET: '120000', TJ_GUARD: '90000', TJ_GUARD_REARM: '200000', TJ_GUARD_HOLD: '0' },
    { TJ_TARGET: '100000', TJ_GUARD: '100000' }, { TJ_TARGET: '105000', TJ_GUARD: '103000' }, { TJ_GUARD: '115000', TJ_GUARD_REARM: '59000', TJ_GUARD_COOL: '1' },
    { TJ_TARGET: '0090000', TJ_GUARD: '91000', TJ_GUARD_REARM: '91000' }];
  for (const g of groups) {
    const keys = ['TJ_TARGET', 'TJ_GUARD', 'TJ_GUARD_HOLD', 'TJ_GUARD_REARM', 'TJ_GUARD_COOL'];
    const def = { TJ_TARGET: '105000', TJ_GUARD: '107000', TJ_GUARD_HOLD: '4', TJ_GUARD_REARM: '95000', TJ_GUARD_COOL: '60' };
    const set = keys.map(k => k + '=' + (g[k] !== undefined ? g[k] : def[k])).join('; ');
    const out = cp.execFileSync('sh', [], { input: fnSrc('dec_norm') + fnSrc('tj_conf_check') + 'TJ_LAYER=1; GPU_STOCK_OFF=1; ' + set + '\ntj_conf_check; echo "$TJ_TARGET $TJ_GUARD $TJ_GUARD_HOLD $TJ_GUARD_REARM $TJ_GUARD_COOL"\n' }).toString().trim();
    const e = P.tjEff(g);
    assert.strictEqual(keys.map(k => e[k]).join(' '), out, JSON.stringify(g));
  }
  console.log('PASS tj effective values match run.sh');

  // W1：曲线面板序列化后交给 run.sh curve_lookup_rt，「不限制 + 跟随」不能被当作旧格式交还档跳过
  const rows = [[420, 3187200, 4262400], [460, 2745600, 3859200], [500, 0, '']];
  const ser = P.serRt(rows);
  assert.strictEqual(ser, '420:3187200/4262400 460:2745600/3859200 500:0/0');
  assert(/^[0-9:\/ ]+$/.test(ser), 'ctl rt-curve 字符集');
  assert.deepStrictEqual(JSON.parse(JSON.stringify(P.parseCurveRt(ser))), [[420, 3187200, 4262400], [460, 2745600, 3859200], [500, 0, 0]]);
  const look = t => cp.execFileSync('sh', [], { input: fnSrc('curve_lookup_rt') + 'curve_lookup_rt ' + t + ' "' + ser + '"; echo "hit=$CURVE_HIT v0=$CURVE_V0 v6=$CURVE_V6"\n' }).toString().trim();
  assert.strictEqual(look(520), 'hit=1 v0=0 v6=0');
  assert.strictEqual(look(470), 'hit=1 v0=2745600 v6=3859200');
  assert.strictEqual(P.serRt([[420, 2745600, '']]), '420:2745600');
  console.log('PASS rt curve round trip through run.sh');
}

// W3：后台没运行、总开关关闭或状态过期时，保护行不显示「监视中」
assert.strictEqual(P.guardLive({}, {}, false, 1000).text, '后台未运行');
assert.strictEqual(P.guardLive({}, { ENABLE: '0' }, true, 1000).text, '未开启');
assert.strictEqual(P.guardLive({ ts_epoch: '900' }, {}, true, 1000).text, '状态没更新');
assert.strictEqual(P.guardLive({ ts_epoch: '995' }, {}, true, 1000), null);
assert.strictEqual(P.heroState({ mode: 'ARMED', ts_epoch: '900' }, {}, true, 1000).title, '状态没有更新');
assert.strictEqual(P.heroState({ mode: 'ARMED', ts_epoch: '995' }, {}, true, 1000).title, '运行中');
console.log('PASS guard rows follow daemon liveness');

// L1/W5：文件已放好但服务没确认重载显示「待生效」；待恢复文案不再写死 30 秒
const Lrl = P.layerInfo({ layer: 'active', layer_set: 'nogpu', layer_reload: '1', tj_state: 'armed' }, {});
assert.strictEqual(Lrl.layerBadge.text, '待生效'); assert(Lrl.layerLine.includes('重新加载'), Lrl.layerLine);
assert(!Lr.layerLine.includes('30 秒'), Lr.layerLine);
assert(!P.heroState({ mode: 'ARMED', layer: 'error:restore', tj_state: 'off' }, {}, true).sub.includes('30 秒'));
console.log('PASS reload pending and restore wording');

// R6-2：待重载时服务仍按上一套规则运行，GPU 行与总状态不能宣称已经切换（两个方向）
{
  // 电池过热 nogpu -> base，服务未确认重载：不能说「暂时恢复系统 GPU 限频」「已全部交给系统」
  const kvF = { mode: 'TRIPPED', trip_src: 'batt', layer: 'active', layer_set: 'base', layer_reload: '1', tj_state: 'fuse' };
  const Lf2 = P.layerInfo(kvF, {});
  assert.strictEqual(Lf2.gBadge.cls, 'b-warn'); assert.strictEqual(Lf2.gBadge.text, '待生效');
  assert(!Lf2.gLine.includes('暂时恢复系统 GPU 限频'), Lf2.gLine); assert(Lf2.gLine.includes('重新加载'), Lf2.gLine);
  assert(!Lf2.gRemoved);
  const hF = P.heroState(kvF, { REARM_TEMP: '430', REARM_HOLD: '120' }, true);
  assert.strictEqual(hF.lv, 'err'); assert(!hF.title.includes('已全部交给系统'), hF.title); assert(hF.sub.includes('重新加载'), hF.sub);
  // 对照：已确认重载时仍按原文案
  const hF0 = P.heroState(Object.assign({}, kvF, { layer_reload: '0' }), { REARM_TEMP: '430', REARM_HOLD: '120' }, true);
  assert(hF0.title.includes('已全部交给系统'), hF0.title);
  // 反方向 base -> nogpu 未重载：不能显示「已取消 / 系统不再插手」，总状态不能是 ok
  const kvN = { mode: 'ARMED', layer: 'active', layer_set: 'nogpu', layer_reload: '1', tj_state: 'armed', tj_target: '105000' };
  const Ln = P.layerInfo(kvN, {});
  assert.strictEqual(Ln.gBadge.text, '待生效'); assert.strictEqual(Ln.gBadge.cls, 'b-warn');
  assert(!Ln.gLine.includes('不再'), Ln.gLine); assert(!Ln.gRemoved);
  const hN = P.heroState(kvN, {}, true);
  assert.strictEqual(hN.lv, 'warn'); assert(hN.sub.includes('重新加载'), hN.sub);
  // 已确认时 GPU 行回到「已取消」
  assert.strictEqual(P.layerInfo(Object.assign({}, kvN, { layer_reload: '0' }), {}).gBadge.text, '已取消');
  console.log('PASS reload pending GPU row and hero');
}

// R6-2 补：base 待重载时按 GPU_STOCK_OFF 区分。gOff=0 首次接管时 GPU 限频从没取消过，
// GPU 行维持「系统默认」；电池过热总状态只在 gOff=1 时提 GPU，且两种都带恢复条件
{
  const kvB = { mode: 'ARMED', layer: 'active', layer_set: 'base', layer_reload: '1', tj_state: 'armed', tj_target: '105000' };
  const Lb0 = P.layerInfo(kvB, { GPU_STOCK_OFF: '0' });
  assert.strictEqual(Lb0.gBadge.text, '系统默认'); assert.strictEqual(Lb0.gBadge.cls, 'b-off');
  assert(!Lb0.gLine.includes('恢复系统 GPU 限频'), Lb0.gLine); assert.strictEqual(Lb0.gLine, '系统照常按场景压低 GPU 频率');
  const Lb1 = P.layerInfo(Object.assign({}, kvB, { mode: 'TRIPPED', trip_src: 'batt', tj_state: 'fuse' }), { GPU_STOCK_OFF: '1' });
  assert.strictEqual(Lb1.gBadge.text, '待生效'); assert(Lb1.gLine.includes('重新加载'), Lb1.gLine);
  const kvT = { mode: 'TRIPPED', trip_src: 'batt', layer: 'active', layer_set: 'base', layer_reload: '1', tj_state: 'fuse' };
  const rc = { REARM_TEMP: '430', REARM_HOLD: '120' };
  const h0 = P.heroState(kvT, Object.assign({ GPU_STOCK_OFF: '0' }, rc), true);
  assert(!h0.sub.includes('GPU 限频要等'), h0.sub); assert(!h0.title.includes('正在交给系统'), h0.title);
  assert(h0.sub.includes('电池降到 43.0°C 并保持 120 秒后自动恢复'), h0.sub);
  const h1 = P.heroState(kvT, Object.assign({ GPU_STOCK_OFF: '1' }, rc), true);
  assert(h1.sub.includes('GPU') && h1.sub.includes('重新加载'), h1.sub);
  assert(h1.sub.includes('电池降到 43.0°C 并保持 120 秒后自动恢复'), h1.sub);
  console.log('PASS base reload pending follows GPU_STOCK_OFF');
}

// R6-6：与守护 load_conf 一致，空值不覆盖前面的值，同名多处取最后一个非空值
{
  const c = P.parseKv('FUSE_TEMP=500\nFUSE_TEMP=\nTDIE_FUSE=   # 留空\nTJ_TARGET=100000\nTJ_TARGET=101000 # 注释\n');
  assert.strictEqual(P.cv(c, 'FUSE_TEMP'), '500');
  assert.strictEqual(P.fuseVals(c).b, 50);
  assert.strictEqual(P.cv(c, 'TDIE_FUSE'), '850');   // 只有空值：等同缺键，回落默认
  assert.strictEqual(P.cv(c, 'TJ_TARGET'), '101000');
  assert.strictEqual(P.fuseVals(P.parseKv('FUSE_TEMP=\n')).b, 48);
  console.log('PASS config parse skips empty values like daemon');
}

// R6-10a：芯片卡与表盘底部文字随存活与过期判断，不按旧状态显示「生效 / 105°C 降频」
{
  const La = P.layerInfo({ layer: 'active', layer_set: 'nogpu', tj_state: 'armed', tj_target: '105000', tj_guard: '107000' }, {});
  const live = P.chipCard(La, null);
  assert.strictEqual(live.b.text, '生效'); assert.strictEqual(live.foot, '105°C 降频'); assert.strictEqual(live.v, '105.0°C');
  for (const [kv, conf, alive] of [[{ ts_epoch: '900' }, {}, true], [{}, {}, false], [{}, { ENABLE: '0' }, true]]) {
    const gl = P.guardLive(kv, conf, alive, 1000);
    const cc = P.chipCard(La, gl);
    assert.notStrictEqual(cc.b.text, '生效'); assert(!cc.foot.includes('105'), cc.foot); assert.strictEqual(cc.v, '—');
  }
  console.log('PASS chip card follows daemon liveness');
}

// R7-1：总览 CPU / GPU 卡随存活与过期判断；守护退出后不再显示「生效」「本模块控制，系统不再插手」
{
  const kv = { rt_active: '1', gpu_active: '1', p0_max: '3628800', p6_max: '4608000', gpu_max: '1200000000', layer: 'active', layer_set: 'nogpu', tj_state: 'armed' };
  const La = P.layerInfo(kv, {});
  assert.strictEqual(P.cpuCard(kv, {}, null).b.text, '生效');
  assert.strictEqual(P.gpuCard(kv, {}, La, null).s, '本模块控制，系统不再插手');
  assert.strictEqual(P.cpuCard({ mode: 'TRIPPED', trip_src: 'batt' }, {}, null).b.text, '交给系统');
  for (const [k2, conf, alive] of [[{ ...kv, ts_epoch: '900' }, {}, true], [kv, {}, false], [kv, { ENABLE: '0' }, true]]) {
    const gl = P.guardLive(k2, conf, alive, 1000);
    const uc = P.cpuCard(k2, conf, gl), gc = P.gpuCard(k2, conf, La, gl);
    for (const c of [uc, gc]) { assert.notStrictEqual(c.b.text, '生效'); assert.strictEqual(c.v, '—'); assert(!c.s.includes('本模块'), c.s); }
  }
  console.log('PASS cpu/gpu cards follow daemon liveness');
}

// R6-10b：正常长轮次（服务重启确认约 10 秒 + 完整核对 + 2 秒间隔）不能误报过期
assert(P.STATE_STALE_S >= 30, String(P.STATE_STALE_S));
assert.strictEqual(P.guardLive({ ts_epoch: '980' }, {}, true, 1000), null);
assert.strictEqual(P.heroState({ mode: 'ARMED', ts_epoch: '980' }, {}, true, 1000).title, '运行中');
assert.strictEqual(P.guardLive({ ts_epoch: '960' }, {}, true, 1000).text, '状态没更新');
console.log('PASS stale threshold tolerates long daemon rounds');

// 保存流程：截取页面里真实的 草稿/保存 函数，桥接用可控 Promise，DOM 用最小替身
(async () => {
  const pick = name => {
    const m = js.match(new RegExp('^(?:async )?function ' + name + '\\(.*?^}\\n', 'ms'));
    assert(m, 'function not found: ' + name); return m[0];
  };
  const line = re => { const m = js.match(re); assert(m, String(re)); return m[0] + '\n'; };
  const src = js.slice(a, b) + line(/^const D = .*$/m) + line(/^const NAME = .*$/m) + line(/^let SAVING = .*$/m) + line(/^const INFLIGHT = .*$/m)
    + line(/^let WSEQ = .*$/m) + pick('confRun') + pick('loadConf') + line(/^const stepper = .*$/m) + pick('tjSheet') + pick('fuseSheet')
    + pick('baseDraft') + line(/^const cur = .*$/m) + pick('edit') + pick('renderSavebar') + pick('saveAll');
  const mk = () => {
    const cls = new Set();
    return { textContent: '', value: '', step: '', addEventListener: () => {}, classList: { toggle: (c, on) => (on ? cls.add(c) : cls.delete(c)), add: c => cls.add(c), remove: c => cls.delete(c), contains: c => cls.has(c) } };
  };
  const make = () => {
    const els = {}, sent = [], toasts = [], pend = [], sheets = [];
    const c = { CONF: { CHARGE_CURVE: '400:8000 450:5000 480:0', CHARGE_HYST: '10' }, CTLQ: 'sh ctl.sh',
      $: id => (els[id] = els[id] || mk()), toast: m => toasts.push(m), renderCurve: () => {}, refresh: () => {},
      SHEET: null, openSheet: (html, onDone) => { sheets.push(html); c.SHEET = { onDone }; },
      setTimeout: () => 0, JSON, Object, Math, String, parseInt, isNaN, Error,
      run: cmd => new Promise((res, rej) => { sent.push(cmd); pend.push({ res, rej }); }) };
    vm.createContext(c);
    vm.runInContext(src + '\nthis.T = { D, edit, saveAll, PRESETS, loadConf, tjSheet, fuseSheet };', c);
    return { c, T: c.T, sent, toasts, pend, els, sheets };
  };
  const tick = () => new Promise(r => setImmediate(r));
  const aggressive = [[430, 9000], [460, 6000], [480, 0]];

  // 1. 等待保存回调期间又改了缓冲：新草稿保留，不显示「全部已保存」
  let t = make();
  t.T.edit('ch', d => { d.rows = aggressive.map(r => r.slice()); });
  const p1 = t.T.saveAll(); await tick();
  t.T.edit('ch', d => { d.hyst = 20; });
  t.pend[0].res(''); await p1;
  assert.strictEqual(t.sent.length, 1); assert(t.sent[0].includes('ch-curve "430:9000 460:6000 480:0"') && t.sent[0].includes('CHARGE_HYST 10'), t.sent[0]);
  assert(t.T.D.ch && t.T.D.ch.hyst === 20, 'draft edited during save was dropped');
  assert(t.els.savebar.classList.contains('on'), 'savebar hidden while a draft is unsaved');
  assert(!t.toasts.includes('已保存，2 秒内生效'), t.toasts.join('|'));
  // 2. 再次保存把新改动写出去
  const p2 = t.T.saveAll(); await tick(); t.pend[1].res(''); await p2;
  assert(t.sent[1].includes('CHARGE_HYST 20')); assert.strictEqual(t.T.D.ch, null);
  console.log('PASS edit during pending save is kept');

  // 3. 保存进行中重复点击：不发第二条命令
  t = make();
  t.T.edit('ch', d => { d.hyst = 30; });
  const p3 = t.T.saveAll(); await tick();
  await t.T.saveAll(); await tick();
  assert.strictEqual(t.sent.length, 1, 'duplicate save sent ' + t.sent.length + ' commands');
  t.pend[0].res(''); await p3;
  assert.strictEqual(t.T.D.ch, null); assert(t.toasts.includes('已保存，2 秒内生效'));
  assert(!t.els.savebar.classList.contains('on'));
  console.log('PASS duplicate save ignored');

  // 4. 中途失败：成功的清掉，失败的保留，保存栏照实显示
  t = make();
  t.c.CONF.RUNTIME_CURVE = '420:3187200'; t.c.CONF.RUNTIME_WITHDRAW = '570';
  t.T.edit('rt', d => { d.wd = 600; });
  t.T.edit('ch', d => { d.hyst = 30; });
  const p4 = t.T.saveAll(); await tick();
  t.pend[0].res(''); await tick(); await tick();
  t.pend[1].rej(new Error('退出码 1')); await p4;
  assert.strictEqual(t.T.D.rt, null); assert(t.T.D.ch && t.T.D.ch.hyst === 30);
  assert(t.els.savebar.classList.contains('on')); assert(t.els.saveTx.textContent.includes('充电限流'), t.els.saveTx.textContent);
  console.log('PASS partial save failure keeps the failed draft');

  // 5. 保存等待期间选回原值：这是一次新的修改，不能被当作「没改动」丢掉
  const STD = [[400, 8000], [450, 5000], [480, 0]];
  t = make();
  t.T.edit('ch', d => { d.rows = aggressive.map(r => r.slice()); });
  const p5 = t.T.saveAll(); await tick();
  t.T.edit('ch', d => { d.rows = STD.map(r => r.slice()); });
  t.pend[0].res(''); await p5;
  assert(t.T.D.ch, 'revert-to-old edit during save was dropped');
  assert.strictEqual(P.ser2(t.T.D.ch.rows), '400:8000 450:5000 480:0');
  assert(t.els.savebar.classList.contains('on'));
  assert(!t.toasts.includes('已保存，2 秒内生效'), t.toasts.join('|'));
  const p5b = t.T.saveAll(); await tick(); t.pend[1].res(''); await p5b;
  assert(t.sent[1].includes('ch-curve "400:8000 450:5000 480:0"'), t.sent[1]); assert.strictEqual(t.T.D.ch, null);
  console.log('PASS revert to old value during save is kept');

  // 6. 保存成功后、页面刷新前只改缓冲：以刚保存的曲线为基准，不把曲线覆盖回旧值
  t = make();
  t.T.edit('ch', d => { d.rows = aggressive.map(r => r.slice()); });
  const p6 = t.T.saveAll(); await tick(); t.pend[0].res(''); await p6;
  assert.strictEqual(t.c.CONF.CHARGE_CURVE, '430:9000 460:6000 480:0');
  t.T.edit('ch', d => { d.hyst = 20; });
  const p6b = t.T.saveAll(); await tick(); t.pend[1].res(''); await p6b;
  assert(t.sent[1].includes('ch-curve "430:9000 460:6000 480:0"') && t.sent[1].includes('CHARGE_HYST 20'), t.sent[1]);
  console.log('PASS saved values become the new baseline before refresh');

  // 7. 保存等待期间点「放弃」：不再显示未保存，已发出的保存照常生效
  t = make();
  t.T.edit('ch', d => { d.hyst = 30; });
  const p7 = t.T.saveAll(); await tick();
  t.T.D.ch = null;   // discard() 的效果
  t.pend[0].res(''); await p7;
  assert.strictEqual(t.T.D.ch, null); assert(!t.els.savebar.classList.contains('on'));
  console.log('PASS discard during save');

  // 8. 失败的那一项不更新基准
  t = make();
  t.T.edit('ch', d => { d.hyst = 30; });
  const p8 = t.T.saveAll(); await tick(); t.pend[0].rej(new Error('x')); await p8;
  assert.strictEqual(t.c.CONF.CHARGE_HYST, '10');
  console.log('PASS failed save keeps the old baseline');

  // 9. 保存前发出的读配置请求在保存确认后才返回：旧快照不得覆盖刚保存的基准
  t = make();
  const pl = t.T.loadConf(); await tick();                     // list 请求挂起（pend[0]）
  t.T.edit('ch', d => { d.rows = aggressive.map(r => r.slice()); });
  const p9 = t.T.saveAll(); await tick(); t.pend[1].res(''); await p9;
  t.pend[0].res('CHARGE_CURVE=400:8000 450:5000 480:0\nCHARGE_HYST=10\n'); await pl;
  assert.strictEqual(t.c.CONF.CHARGE_CURVE, '430:9000 460:6000 480:0', 'stale list overwrote the saved baseline');
  t.T.edit('ch', d => { d.hyst = 20; });
  const p9b = t.T.saveAll(); await tick(); t.pend[2].res(''); await p9b;
  assert(t.sent[2].includes('ch-curve "430:9000 460:6000 480:0"'), t.sent[2]);
  console.log('PASS stale config snapshot discarded');

  // 10. 保存确认之后才发出的读配置照常生效
  t = make();
  t.T.edit('ch', d => { d.hyst = 30; });
  const p10 = t.T.saveAll(); await tick(); t.pend[0].res(''); await p10;
  const pl10 = t.T.loadConf(); await tick(); t.pend[1].res('CHARGE_CURVE=400:18400\nCHARGE_HYST=30\n'); await pl10;
  assert.strictEqual(t.c.CONF.CHARGE_CURVE, '400:18400');
  console.log('PASS fresh config snapshot applied');

  // 11. 芯片面板保存成功后立即更新基准，刷新前重开显示新值
  t = make();
  Object.assign(t.c.CONF, { TJ_TARGET: '105000', TJ_GUARD: '107000', TJ_GUARD_HOLD: '4', TJ_GUARD_REARM: '95000', TJ_GUARD_COOL: '60' });
  t.T.tjSheet();
  Object.assign(t.c.$('sh-tt'), { value: '100' }); t.c.$('sh-tg').value = '103'; t.c.$('sh-h').value = '4'; t.c.$('sh-r').value = '95'; t.c.$('sh-c').value = '60';
  const s11 = t.c.SHEET.onDone(); await tick(); t.pend[0].res(''); assert.strictEqual(await s11, true);
  assert.strictEqual(t.c.CONF.TJ_TARGET, '100000'); assert.strictEqual(t.c.CONF.TJ_GUARD, '103000');
  t.T.tjSheet();
  assert(/id="sh-tt"[^>]*value="100"/.test(t.sheets[1]), 'reopened chip sheet shows old value');
  console.log('PASS chip sheet updates baseline');

  // 12. 过热保护面板：成功更新基准，失败不更新
  t = make();
  Object.assign(t.c.CONF, { FUSE_TEMP: '485', TDIE_FUSE: '1250' });
  t.T.fuseSheet(); t.c.$('sh-b').value = '50'; t.c.$('sh-d').value = '110';
  const s12 = t.c.SHEET.onDone(); await tick(); t.pend[0].res(''); assert.strictEqual(await s12, true);
  assert.strictEqual(t.c.CONF.FUSE_TEMP, '500'); assert.strictEqual(t.c.CONF.TDIE_FUSE, '1100');
  t.T.fuseSheet(); t.c.$('sh-b').value = '45'; t.c.$('sh-d').value = '100';
  const s12b = t.c.SHEET.onDone(); await tick(); t.pend[1].rej(new Error('保存失败')); assert.strictEqual(await s12b, false);
  assert.strictEqual(t.c.CONF.FUSE_TEMP, '500');
  console.log('PASS fuse sheet updates baseline only on success');
})().catch(e => { console.error(e); process.exit(1); });
