// 由 index.html 最后加载：事件分发、读取与启动；启动代码在本文件末尾，前面的脚本此时都已就绪。

// ==================== 事件分发 ====================
// 对话框里的按钮（data-act），a 是被点的元素
const DIALOG_ACTS = {
  close: () => closeDialog(),
  done: () => { dialogDone(); },
  delstep: () => { if (DLG && DLG.del) DLG.del(); },
  pick: a => { if (DLG && DLG.pick) DLG.pick(+a.dataset.i); },
  tjp: a => { if (DLG && DLG.tjp) DLG.tjp(+a.dataset.t, +a.dataset.g); },
  inc: a => bump(a.dataset.for, 1),
  dec: a => bump(a.dataset.for, -1),
  sinc: a => nudgeRange(a.dataset.for, 1),
  sdec: a => nudgeRange(a.dataset.for, -1),
  tog: a => toggleSw(a)
};
// 页面上的按钮（data-act）：打开对话框、保存与放弃
const PAGE_ACTS = {
  step: a => stepSheet(a.dataset.w, +a.dataset.i),
  add: a => stepSheet(a.dataset.w, -1),
  preset: a => presetSheet(a.dataset.w),
  wd: a => wdSheet(a.dataset.w),
  hyst: a => hystSheet(a.dataset.w),
  fuse: () => fuseSheet(),
  tj: () => tjSheet(),
  log: () => { logSheet(); },
  help: a => helpSheet(a),
  save: () => { save(); },
  discard: () => discard()
};
document.addEventListener('click', e => {
  const t = e.target;
  const tab = t.closest('[role="tab"]');
  if (tab) { showTab(tab.dataset.tab); return; }
  const a = t.closest('[data-act]');
  if (a) {
    const fn = DIALOG_ACTS[a.dataset.act] || PAGE_ACTS[a.dataset.act];
    if (fn) fn(a);
    return;
  }
  const sw = t.closest('[data-sw]');
  if (sw) { flip(sw.dataset.sw); return; }
  const go = t.closest('[data-go]');
  if (go) showTab(go.dataset.go, go.dataset.to);
});
// 键盘：Esc 关对话框；导航项之间用左右方向键移动
document.addEventListener('keydown', e => {
  if (e.key === 'Escape' && DLG) { closeDialog(); return; }
  if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
  const tab = e.target.closest ? e.target.closest('#nav [role="tab"]') : null;
  if (!tab) return;
  const tabs = Array.from(document.querySelectorAll('#nav [role="tab"]'));
  const next = tabs[(tabs.indexOf(tab) + (e.key === 'ArrowRight' ? 1 : tabs.length - 1)) % tabs.length];
  next.focus(); showTab(next.dataset.tab);
});
// 页面离开页首后顶栏出现模糊底（syncBar 在 app.js，切页时也调用）
window.addEventListener('scroll', syncBar, { passive: true });

// ==================== 读取 ====================
let loadingLog = false;
async function loadLog(){
  if (loadingLog) return;
  loadingLog = true;
  try { LOGTXT = await run(CTLQ + ' log 80'); LAST_LOG = Date.now(); renderEvents(); } catch (e) { /* 只影响事件列表：保持原样，LAST_LOG 不更新，停在总览时下次 refresh 再读；桥接故障由 snapshot 的错误框提示 */ }
  finally { loadingLog = false; }
}
// 一次 snapshot 取全部：状态、配置与哈希来自同一时刻。
// main 的 aria-busy 在读取期间为 true，页面填好后为 false：自动化工具等它变回 false 再读页面。
async function refresh(){
  const seq = ++snapshotSeq;
  $('main').setAttribute('aria-busy', 'true');
  try {
    const raw = await run(CTLQ + ' snapshot');
    if (seq !== snapshotSeq) return;
    S = parseSnapshot(raw); clearErr();
  } catch (e) {
    if (seq !== snapshotSeq) return;
    showErr('snapshot: ' + e.message); S.meta.alive = '0';
  }
  render();
  if (!APPLYING) $('main').setAttribute('aria-busy', 'false');
  if (!$('pg-ov').hidden && Date.now() - LAST_LOG > 9000) loadLog();
}
async function loadDefaults(){
  try { CONF_DEFAULT = parseDefaults(await run(CTLQ + ' defaults')); } catch (e) { showErr('defaults: ' + e.message); }
}

// ==================== 启动 ====================
mountIcons(document);
(async () => {
  try { const t = localStorage.getItem('xtc_tab'); if (t && $('pg-' + t)) showTab(t); } catch (e) { /* 存储不可用时停在默认的总览页 */ }
  await loadDefaults(); await refresh();
})();
// 慢请求跨过下一次定时刷新时，等它完成，避免每次响应都被后来的请求作废。
setInterval(() => {
  if (!document.hidden && !APPLYING && $('main').getAttribute('aria-busy') !== 'true') refresh();
}, 5000);
