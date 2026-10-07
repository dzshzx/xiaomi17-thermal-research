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
vm.runInContext(js.slice(a, b) + '\nthis.api = { tripLabel, effLabel, parseCurveRt, serRt, parseCurve2, ser2, normRows, activeStep, chargeStatus, layerInfo, heroState, parseEvents, gpuMHz, cpuMHz, chA, cv };', ctx);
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
