// 通用界面件：取元素、稳定写入、徽标、提示与操作记录、对话框、表单件。不含本页面的状态与业务。
// 无障碍约定都落在这里，页面各处只调用：
//   - 能点的东西一律是 <button>（或原生表单控件），名字来自可见文字或 aria-label，全页不重名；
//   - 图标是装饰（icons.js 里统一 aria-hidden）；
//   - 对话框打开时背景 inert，标题是对话框的名字，关闭后焦点回到打开它的控件；
//   - 滑块的读数（右上角那段文字）同时写进 aria-valuetext 与 aria-describedby：前者给读屏，后者保证无障碍树里读得到
//     （Chromium 的无障碍树对原生滑块只报数值）；另有「调低一档 / 调高一档」两个按钮；
//   - 提示写进 #toast（role=status），同时追加到 #oplog（role=log，保留最近 20 条，不显示在版面上）。

const $ = id => document.getElementById(id);
const esc = s => String(s == null ? '' : s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const clamp01 = x => Math.max(0, Math.min(1, x));
const badge = b => '<span class="badge ' + b.cls + '">' + esc(b.text) + '</span>';

// 稳定写入：内容没变就不动 DOM。每 5 秒刷新一次时节点与焦点都保留，自动化工具拿到的节点不会失效。
function setHtml(el, html){ if (el._html === html) return; el._html = html; el.innerHTML = html; }
function setText(el, t){ if (el.textContent !== t) el.textContent = t; }
function setAttr(el, k, v){ if (el.getAttribute(k) !== v) el.setAttribute(k, v); }
function setCls(el, c){ if (el.className !== c) el.className = c; }

// 把 index.html 里的 <span data-ic="名字" data-ic-cls="类名"> 占位换成图标
function mountIcons(root){
  root.querySelectorAll('[data-ic]').forEach(s => { s.outerHTML = icon(s.dataset.ic, s.dataset.icCls || ''); });
}

// ==================== 提示与操作记录 ====================
function logOp(msg){
  const l = $('oplog'), p = document.createElement('p');
  p.textContent = new Date().toTimeString().slice(0, 8) + ' ' + msg;
  l.appendChild(p);
  while (l.children.length > 20) l.removeChild(l.firstChild);
}
function toast(msg){
  const t = $('toast');
  t.textContent = msg; t.classList.add('show');
  // 收起后把文字清掉：留着的话，无障碍树里的「提示」会一直是上一条（操作记录在 #oplog 里另有一份）
  clearTimeout(t._h); t._h = setTimeout(() => { t.classList.remove('show'); t._h = setTimeout(() => { t.textContent = ''; }, 400); }, 3500);
  logOp(msg);
}

// ==================== 对话框 ====================
// 同一时刻只有一个。DLG 上除 onDone / onClose 外，各面板可以挂自己的回调（del、pick、tjp）。
let DLG = null;
const INERT_IDS = ['appbar', 'main', 'navwrap', 'savebar'];
function dlgButtons(list){
  return list.map(b => '<button type="button" class="btn' + (b.cls ? ' ' + b.cls : '') + '" data-act="' + b.act + '">' + esc(b.text) + '</button>').join('');
}
// o: { title, msg（HTML，可省）, body（HTML，可省）, buttons: [{act, text, cls}], alert（确认框）, onDone, onClose }
function openDialog(o){
  if (DLG) closeDialog();
  const el = $('sheet');
  el.setAttribute('role', o.alert ? 'alertdialog' : 'dialog');
  $('sheetBody').innerHTML = '<div class="dlg-head"><h2 id="sheetTitle">' + esc(o.title) + '</h2></div>' +
    (o.msg ? '<p class="dlg-msg" id="sheetMsg">' + o.msg + '</p>' : '') +
    '<p class="dlg-err" id="sheetErr" role="alert" hidden></p>' +
    '<div class="dlg-body">' + (o.body || '') + '</div><div class="dlg-btns">' + dlgButtons(o.buttons) + '</div>';
  if (o.msg) el.setAttribute('aria-describedby', 'sheetMsg'); else el.removeAttribute('aria-describedby');
  DLG = { onDone: o.onDone || null, onClose: o.onClose || null, opener: document.activeElement };
  INERT_IDS.forEach(id => { $(id).inert = true; });
  el.hidden = false; $('scrim').classList.add('on');
  el.focus();
  return DLG;
}
function closeDialog(){
  const d = DLG;
  if (!d) return;
  DLG = null;
  $('sheet').hidden = true; $('scrim').classList.remove('on');
  INERT_IDS.forEach(id => { $(id).inert = false; });
  if (d.onClose) d.onClose();
  if (d.opener && d.opener.isConnected && typeof d.opener.focus === 'function') d.opener.focus();
}
// 「完成 / 保存」：onDone 通过且对话框没被换掉才关闭
async function dialogDone(){
  const d = DLG;
  if (!d || !d.onDone) return;
  const ok = await d.onDone();
  if (ok && DLG === d) closeDialog();
}
// 对话框里的校验错误：写在对话框内（role=alert），同时走提示
function dlgError(msg){
  const e = $('sheetErr');
  if (e) { e.textContent = msg; e.hidden = false; }
  toast(msg);
}
// 页面内的确认框，代替浏览器自带的 confirm（那个不在页面里，读屏与自动化都够不着）
function confirmDialog(title, msg, okText){
  return new Promise(resolve => {
    let done = false;
    openDialog({ alert: true, title, msg: esc(msg), buttons: [{ act: 'close', text: '取消' }, { act: 'done', text: okText || '确定', cls: 'pri' }],
      onDone: () => { done = true; resolve(true); return true; }, onClose: () => { if (!done) resolve(false); } });
  });
}

// ==================== 表单件 ====================
// 数字输入：两侧加减按钮
function stepperField(id, label, v, step){
  return '<div class="fld"><label class="fl" for="' + id + '">' + esc(label) + '</label><div class="stepper">' +
    '<button type="button" class="rbtn" data-act="dec" data-for="' + id + '" aria-label="' + esc(label) + '：减少">−</button>' +
    '<input type="number" id="' + id + '" value="' + v + '" step="' + step + '" inputmode="decimal">' +
    '<button type="button" class="rbtn" data-act="inc" data-for="' + id + '" aria-label="' + esc(label) + '：增加">+</button></div></div>';
}
function bump(id, dir){
  const el = $(id), s = parseFloat(el.step) || 0.5, v = (parseFloat(el.value) || 0) + dir * s;
  el.value = (Math.round(v / s) * s).toFixed(s < 1 ? 1 : 0);
}
// 滑块：ends 是两端的说明文字；读数由 bindRange 的 fmt 给出
function rangeField(id, title, lo, hi, step, v, ends){
  return '<div class="fld"><div class="fl"><span id="' + id + '-t">' + esc(title) + '</span><b id="' + id + '-l"></b></div><div class="slider">' +
    '<button type="button" class="rbtn" data-act="sdec" data-for="' + id + '" aria-label="' + esc(title) + '：调低一档">−</button>' +
    '<input type="range" id="' + id + '" min="' + lo + '" max="' + hi + '" step="' + step + '" value="' + v + '" aria-labelledby="' + id + '-t" aria-describedby="' + id + '-l">' +
    '<button type="button" class="rbtn" data-act="sinc" data-for="' + id + '" aria-label="' + esc(title) + '：调高一档">+</button></div>' +
    '<div class="rl"><span>' + esc(ends[0]) + '</span><span>' + esc(ends[1]) + '</span></div></div>';
}
function bindRange(id, fmt){
  const el = $(id);
  const upd = () => {
    const t = fmt(parseFloat(el.value));
    $(id + '-l').textContent = t; el.setAttribute('aria-valuetext', t);
    el.style.setProperty('--p', String(clamp01((el.value - el.min) / ((el.max - el.min) || 1))));
  };
  el.addEventListener('input', upd); upd();
}
function nudgeRange(id, dir){
  const el = $(id);
  if (el.disabled) return;
  if (dir > 0) el.stepUp(); else el.stepDown();
  el.dispatchEvent(new Event('input', { bubbles: true }));
}
// 滑块连同两侧按钮一起停用
function setRangeDisabled(id, dis){
  const el = $(id);
  el.disabled = dis;
  el.parentNode.querySelectorAll('button').forEach(b => { b.disabled = dis; });
}
// 选项滑块：值是选项下标，读数是选项文字
function optField(id, opts, curVal, title){
  let i = opts.findIndex(o => o.v === curVal);
  if (i < 0) i = opts.length - 1;
  return rangeField(id, title, 0, opts.length - 1, 1, i, [opts[0].label, opts[opts.length - 1].label]);
}
function bindOpt(id, opts){ $(id)._opts = opts; bindRange(id, i => opts[i].label); }
const optVal = id => $(id)._opts[+$(id).value].v;
// 对话框里的开关行
function switchField(id, label, on){
  return '<div class="fld swf"><span class="it-t" id="' + id + '-t">' + esc(label) + '</span>' +
    '<button type="button" class="sw" role="switch" id="' + id + '" data-act="tog" aria-checked="' + (on ? 'true' : 'false') + '" aria-labelledby="' + id + '-t"></button></div>';
}
const swOn = id => $(id).getAttribute('aria-checked') === 'true';
function toggleSw(el){
  el.setAttribute('aria-checked', el.getAttribute('aria-checked') === 'true' ? 'false' : 'true');
  el.dispatchEvent(new Event('change'));
}
