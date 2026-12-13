// 桥接、页面状态、页面切换、开关与曲线草稿。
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
      if (ok) resolve(val); else reject(asError(val));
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
// 失败原因统一成 Error：已是 Error 的原样用，其余转成文字
function asError(val){ return val instanceof Error ? val : new Error(String(val)); }
// 单引号包住每个 KEY=VALUE：ctl.sh 已拒绝引号、$、反引号、反斜杠与换行，这里再过一次
function shq(s){ if (/['"$`\\\n\r]/.test(s)) throw new Error('含非法字符'); return "'" + s + "'"; }
// 保存开始时使在途快照失效，避免旧响应覆盖保存后的状态。
let snapshotSeq = 0;
let APPLYING = false;
async function apply(kv){
  if (APPLYING) throw new Error('正在保存，请稍候');
  APPLYING = true;
  snapshotSeq++;
  $('main').setAttribute('aria-busy', 'true');
  try {
    const args = Object.keys(kv).map(k => shq(k + '=' + kv[k])).join(' ');
    await run(CTLQ + ' apply ' + args);
    await refresh();
    return pending(S);
  } finally { APPLYING = false; $('main').setAttribute('aria-busy', 'false'); }
}

// ==================== 状态 ====================
let S = { meta: {}, st: {}, cf: {}, fq: {} };   // 最近一次快照
let LOGTXT = '', LAST_LOG = 0;
const D = { rt: null, gpu: null, ch: null };     // 曲线草稿；null = 与配置一致
function showErr(msg){ $('errtext').textContent = msg; $('errbox').hidden = false; }
function clearErr(){ $('errbox').hidden = true; }

// ==================== 页面切换 ====================
const TAB_NAME = { ov: '总览', perf: '性能', chg: '充电' };
const TAB_TITLE = { ov: 'Xiaomi 17 温控', perf: '性能', chg: '充电' };
// 顶栏的模糊底：页面离开页首后才出现
function syncBar(){ $('appbar').classList.toggle('scrolled', window.scrollY > 4); }
// to：切过去后滚到这一节（元素 id），不给就回到页首
function showTab(name, to){
  if (!TAB_NAME[name]) return;
  document.querySelectorAll('#nav [role="tab"]').forEach(b => b.setAttribute('aria-selected', b.dataset.tab === name ? 'true' : 'false'));
  document.querySelectorAll('.page').forEach(s => { s.hidden = s.id !== 'pg-' + name; });
  $('barTitle').textContent = TAB_TITLE[name];
  try { localStorage.setItem('xtc_tab', name); } catch (e) { /* 存储不可用只影响下次打开时停在哪一页 */ }
  if (to && $(to)) $(to).scrollIntoView({ block: 'start' }); else window.scrollTo(0, 0);
  syncBar();
  if (name === 'ov') loadLog();
}
// 导航项右上角的「有未保存更改」圆点。导航项的名字不变（自动化按名字找它），未保存状态写在说明里
function tabDirty(name, on){
  const t = $('tab-' + name), d = t.querySelector('.dot');
  if (on && !d) { const s = document.createElement('span'); s.className = 'dot'; s.setAttribute('aria-hidden', 'true'); t.appendChild(s); }
  if (!on && d) d.remove();
  if (on) setAttr(t, 'aria-describedby', 'dirtyNote'); else t.removeAttribute('aria-describedby');
}

// ==================== 开关 ====================
// 开关直接对应配置项；文案只说模块做了什么，生效与否由 refresh 后的待生效判断给出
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
// 关闭前、打开前要确认的开关：[标题, 说明, 确认按钮文字]
const SW_CONFIRM_OFF = {
  ENABLE: ['停用模块？', '停用后温控和充电全部交给系统。', '停用'],
  TJ_LAYER: ['交还系统温控？', '交还后，芯片会回到 95°C 就降频。', '交还']
};
const SW_CONFIRM_ON = {
  CHG_STOCK_OFF: ['不再让系统按机身温度压充电？', '打开后，充电热量只靠电池温度曲线、电池/充电芯片保护和系统 48°C 停充兜底，机身会比现在热。', '打开']
};
// 配置层开关：配置已被守护读取不等于载荷已切换（还要等系统温控服务重新加载），只说「已保存」
const LAYER_KEYS = ['TJ_LAYER', 'GPU_STOCK_OFF', 'CHG_STOCK_OFF'];
async function flip(key){
  const el = $('sw-' + key);
  if (el.disabled || el.getAttribute('aria-busy') === 'true') return;
  const on = cv(S.cf, key) === '1';
  const ask = on ? SW_CONFIRM_OFF[key] : SW_CONFIRM_ON[key];
  if (ask && !(await confirmDialog(ask[0], ask[1], ask[2]))) return;
  el.setAttribute('aria-busy', 'true');
  try {
    const kv = {}; kv[key] = on ? '0' : '1';
    const pend = await apply(kv);
    toast(SW_MSG[key][on ? 1 : 0] + '（' + (LAYER_KEYS.indexOf(key) >= 0 && pend === false ? '已保存' : saveText(true, '', pend)) + '）');
  } catch (e) { toast(saveText(false, e.message)); }
  finally { el.removeAttribute('aria-busy'); render(); }
}
function setSw(key, on, disabled){
  const el = $('sw-' + key);
  if (!el || el.getAttribute('aria-busy') === 'true') return;
  setAttr(el, 'aria-checked', on ? 'true' : 'false');
  el.disabled = !!disabled;
}

// ==================== 草稿 ====================
const baseDraft = w => draftOf(w, S.cf);
const curDraft = w => D[w] || baseDraft(w);
function edit(w, fn){
  const d = JSON.parse(JSON.stringify(curDraft(w)));
  fn(d);
  d.rows = normRows(d.rows);
  D[w] = JSON.stringify(d) === JSON.stringify(baseDraft(w)) ? null : d;
  renderCurve(w); renderSavebar();
}
function renderSavebar(){
  const ws = Object.keys(D).filter(w => D[w]);
  $('savebar').hidden = ws.length === 0;
  setText($('saveTx'), ws.map(w => NAME[w]).join('、') + ' 未保存');
  tabDirty('perf', !!(D.rt || D.gpu));
  tabDirty('chg', !!D.ch);
  Object.keys(D).forEach(w => setHtml($('dirty-' + w), D[w] ? badge({ cls: 'b-warn', text: '未保存' }) : ''));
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
