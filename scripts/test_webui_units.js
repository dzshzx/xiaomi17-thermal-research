// Offline tests of actual page code; no KernelSU bridge or DOM integration.
const fs = require('fs');
const path = require('path');
const vm = require('vm');
const assert = require('assert');
const html = fs.readFileSync(path.join(__dirname, '../module/v2/webroot/index.html'), 'utf8');
const js = html.split('<script>')[1].split('</script>')[0];
new vm.Script(js);
console.log('PASS full page syntax');
const optsCode = js.slice(js.indexOf('function gpuOpts('), js.indexOf('function gpuAddRow('));
const ctx = { GPU_F: [1200000000, 1100000000] };
vm.createContext(ctx);
vm.runInContext(optsCode, ctx);
const opts = ctx.gpuOpts(578000000);
assert.strictEqual(opts[1].label, '1200 MHz');
assert.strictEqual(opts[3].label, '578 MHz（当前值）');
console.log('PASS GPU frequency labels');
const displayCode = js.slice(js.indexOf('  const chMode ='), js.indexOf("  document.getElementById('s-batt')"));
for (const [mode, text] of [['error', '恢复失败'], ['original', '已回原厂'], ['limit:5000', '5000mA'], ['bypass', '放行']]) {
  const el = {};
  vm.runInNewContext(displayCode, { kv: { ch_mode: mode }, document: { getElementById: () => el } });
  assert(el.innerHTML.includes(text), el.innerHTML);
}
console.log('PASS charge status labels');
