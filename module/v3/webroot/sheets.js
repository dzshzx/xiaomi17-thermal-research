// 编辑对话框：档位、过热交还、降温缓冲、预设、保护温度、芯片降频温度、完整日志。
// 都经 kit.js 的 openDialog 打开；校验不过时用 dlgError 把原因写在对话框里。
const BTN_CANCEL = { act: 'close', text: '取消' };
const BTN_DONE = { act: 'done', text: '完成', cls: 'pri' };
const BTN_SAVE = { act: 'done', text: '保存', cls: 'pri' };
function withCur(list, v){ return (v != null && v !== 0 && v !== '' && list.indexOf(v) < 0) ? list.concat([v]) : list; }
const asc = a => a.slice().sort((x, y) => x - y);
// 读一个数字输入；不在 [lo, hi] 内时报错并返回 null
function numIn(id, lo, hi, msg){
  const v = parseFloat($(id).value);
  if (!isFinite(v) || v < lo || v > hi) { dlgError(msg); return null; }
  return v;
}

// ==================== 档位 ====================
// CPU 档：性能核、超大核两个滑块与「跟随」开关
function stepFieldsRt(r, q){
  const o0 = asc(withCur(q.f0, r && r[1])).map(v => ({ v, label: cpuMHz(v) })).concat([{ v: 0, label: '不限制' }]);
  const o6 = asc(withCur(q.f6, r && r[2])).map(v => ({ v, label: cpuMHz(v) + (q.boost.indexOf(v) >= 0 ? '（需开最高两档）' : '') })).concat([{ v: 0, label: '不限制' }]);
  const html = optField('sh-v0', o0, r ? r[1] : 2745600, '性能核最高') +
    switchField('sh-fol', '超大核跟随性能核自动选择', !r || r[2] === '') +
    optField('sh-v6', o6, r && r[2] !== '' ? r[2] : 3859200, '超大核最高');
  const bind = () => {
    bindOpt('sh-v0', o0); bindOpt('sh-v6', o6);
    const sync = () => setRangeDisabled('sh-v6', swOn('sh-fol'));
    $('sh-fol').addEventListener('change', sync); sync();
  };
  return { html, bind, row: T => [T, optVal('sh-v0'), swOn('sh-fol') ? '' : optVal('sh-v6')] };
}
// GPU 档：一个滑块
function stepFieldsGpu(r, q){
  const o0 = asc(withCur(q.gpu, r && r[1])).map(v => ({ v, label: gpuMHz(v) })).concat([{ v: 0, label: '不限制' }]);
  return { html: optField('sh-v0', o0, r ? r[1] : 826000000, 'GPU 最高'), bind: () => bindOpt('sh-v0', o0), row: T => [T, optVal('sh-v0')] };
}
// 充电档：「交给系统」开关、封顶电流滑块与说明
function stepFieldsCh(r){
  const oc = asc(withCur(CH_MA, r && r[1])).map(v => ({ v, label: chA(v) + '（' + v + 'mA）' }));
  const html = switchField('sh-orig', '这一段交给系统', !!r && r[1] === 0) + optField('sh-v0', oc, r && r[1] ? r[1] : 8000, '封顶电流') +
    '<p class="hint">封顶期间系统充电温控同时参与；电池比第一档还凉时，实际电流取本模块上限与系统低温限流中较小的一个。</p>';
  const bind = () => {
    bindOpt('sh-v0', oc);
    const sync = () => setRangeDisabled('sh-v0', swOn('sh-orig'));
    $('sh-orig').addEventListener('change', sync); sync();
  };
  return { html, bind, row: T => [T, swOn('sh-orig') ? 0 : optVal('sh-v0')] };
}
function stepSheet(w, i){
  const d = curDraft(w), r = i >= 0 ? d.rows[i] : null, q = F();
  const t = r ? r[0] : (d.rows.length ? Math.min(900, d.rows[d.rows.length - 1][0] + 30) : (w === 'ch' ? 420 : 450));
  const f = w === 'rt' ? stepFieldsRt(r, q) : (w === 'gpu' ? stepFieldsGpu(r, q) : stepFieldsCh(r));
  const dlg = openDialog({
    title: NAME[w] + '：' + (r ? '修改第 ' + (i + 1) + ' 档' : '添加一档'),
    msg: (w === 'ch' ? '电池' : '机身') + '温度高于上一档、不超过这个值时，按这一档；最后一档在更热时仍然有效。',
    body: stepperField('sh-t', '温度 (°C)', (t / 10).toFixed(1), '0.5') + f.html,
    buttons: (r ? [{ act: 'delstep', text: '删除', cls: 'dng' }] : []).concat([BTN_CANCEL, BTN_DONE]),
    onDone: () => {
      const tv = numIn('sh-t', 20, 90, '温度应在 20–90°C');
      if (tv == null) return false;
      const row = f.row(Math.round(tv * 10));
      edit(w, x => { if (i >= 0) x.rows.splice(i, 1); x.rows.push(row); });
      return true;
    }
  });
  f.bind();
  dlg.del = () => { edit(w, x => x.rows.splice(i, 1)); closeDialog(); };
}

// ==================== 过热交还、降温缓冲、预设 ====================
function wdSheet(w){
  const d = curDraft(w);
  openDialog({
    title: NAME[w] + '：过热时交给系统',
    msg: '机身温度到这个值后，模块撤掉 ' + (w === 'rt' ? 'CPU' : 'GPU') + ' 上限，交给系统自己的温控。',
    body: switchField('sh-on', '过热时交给系统', d.wd > 0) + stepperField('sh-t', '温度 (°C)', ((d.wd > 0 ? d.wd : 570) / 10).toFixed(1), '0.5'),
    buttons: [BTN_CANCEL, BTN_DONE],
    onDone: () => {
      if (!swOn('sh-on')) { edit(w, x => { x.wd = 0; }); return true; }
      const v = numIn('sh-t', 30, 90, '温度应在 30–90°C');
      if (v == null) return false;
      edit(w, x => { x.wd = Math.round(v * 10); });
      return true;
    }
  });
}
function hystSheet(w){
  const d = curDraft(w);
  openDialog({
    title: NAME[w] + '：降温缓冲',
    msg: '升温时一超过某档温度就换到下一档；降温时要比那一档的温度再低这么多才换回来。',
    body: stepperField('sh-t', '缓冲 (°C)，0–5', (d.hyst / 10).toFixed(1), '0.1'),
    buttons: [BTN_CANCEL, BTN_DONE],
    onDone: () => {
      const v = numIn('sh-t', 0, 5, '缓冲应在 0–5°C');
      if (v == null) return false;
      edit(w, x => { x.hyst = Math.round(v * 10); });
      return true;
    }
  });
}
function presetSheet(w){
  const dlg = openDialog({
    title: NAME[w] + '预设',
    msg: '选中后只是填进曲线，确认无误后再点「保存」。',
    body: '<div class="plist">' + PRESETS[w].map((p, i) => '<button type="button" data-act="pick" data-i="' + i + '" aria-label="' + esc('预设「' + p.name + '」：' + p.desc) + '">' + esc(p.name) + '<span>' + esc(p.desc) + '</span></button>').join('') + '</div>',
    buttons: [BTN_CANCEL]
  });
  dlg.pick = i => {
    const p = PRESETS[w][i];
    edit(w, x => { x.rows = p.rows.map(r => r.slice()); if (w !== 'ch') x.wd = p.wd; });
    closeDialog();
    toast('已填入「' + p.name + '」，记得保存');
  };
}

// ==================== 保护温度 ====================
// 电池与充电芯片上限的取值规则；不通过时返回原因
function fuseProblem(b, d, rb, rd){
  if (!isFinite(b) || !isFinite(d)) return '请输入数字';
  if (b < 30 || b > 60) return '电池上限应在 30–60°C';
  if (d < 60 || d > 125) return '充电芯片上限应在 60–125°C';
  if (d <= b) return '充电芯片上限必须高于电池上限';
  if (b <= rb) return '电池上限要高于恢复温度 ' + rb.toFixed(1) + '°C';
  if (d <= rd) return '充电芯片上限要高于恢复温度 ' + rd.toFixed(1) + '°C';
  return '';
}
function fuseSheet(){
  const fv = fuseVals(S.cf);
  const rb = int(cv(S.cf, 'REARM_TEMP')) / 10, rd = int(cv(S.cf, 'TDIE_REARM')) / 10;
  openDialog({
    title: '保护温度',
    msg: '优先级最高。电池超过上限：充电交给系统，CPU、GPU 上限是否保留，由总览页的「电池保护时保留 CPU/GPU 上限」开关决定；充电芯片超过上限：只把充电交给系统。降温后恢复。',
    body: stepperField('sh-b', '电池温度上限 (°C)，30–60', fv.b.toFixed(1), '0.5') + stepperField('sh-d', '充电芯片温度上限 (°C)，60–125', fv.d.toFixed(1), '1') +
      '<p class="hint">充电芯片（电荷泵）由充电本身加热，厂商上限 125°C。触发后电池降到 ' + rb.toFixed(1) + '°C、充电芯片降到 ' + rd.toFixed(1) + '°C 以下才恢复，所以上限要分别高于这两个温度。</p>',
    buttons: [BTN_CANCEL, BTN_SAVE],
    onDone: async () => {
      const b = parseFloat($('sh-b').value), d = parseFloat($('sh-d').value);
      const bad = fuseProblem(b, d, rb, rd);
      if (bad) { dlgError(bad); return false; }
      try { const pend = await apply({ FUSE_TEMP: String(Math.round(b * 10)), TDIE_FUSE: String(Math.round(d * 10)) }); toast(saveText(true, '', pend) + '：电池 ' + b + '°C，充电芯片 ' + d + '°C'); }
      catch (e) { dlgError(saveText(false, e.message)); return false; }
      render(); return true;
    }
  });
}

// ==================== 芯片降频温度与保护 ====================
// 降频温度、保护温度、触发秒数、解除温度、解除秒数的取值规则；不通过时返回原因
function tjProblem(t, gd, h, r, c){
  if (gd <= t) return '保护温度要高于降频温度';
  if (!isFinite(r) || r < 60 || r >= gd) return '解除温度应在 60°C 以上，且低于保护温度';
  if (!isFinite(h) || h < 2 || h > 60) return '触发秒数应在 2–60';
  if (!isFinite(c) || c < 10 || c > 900) return '解除秒数应在 10–900';
  return '';
}
const TJ_PRESETS = [['极限', 105, 107], ['均衡', 100, 103], ['系统默认', 95, 100]];
function tjSheet(){
  const g = k => int(cv(S.cf, k));
  const degC = v => v.toFixed(1) + '°C';
  const dlg = openDialog({
    title: '芯片降频温度与保护',
    body: '<div class="fld"><div class="acts" role="group" aria-label="预设">' + TJ_PRESETS.map(p => '<button type="button" class="chip" data-act="tjp" data-t="' + p[1] + '" data-g="' + p[2] + '" aria-label="预设：' + p[0] + '，' + p[1] + '°C 降频，' + p[2] + '°C 保护">' + p[0] + ' ' + p[1] + ' / ' + p[2] + '</button>').join('') + '</div></div>' +
      rangeField('sh-tt', '到多少度开始降频', 80, 105, 0.5, g('TJ_TARGET') / 1000, ['80°C', '105°C 处理器上限']) +
      rangeField('sh-tg', '超过多少度触发保护', 81, 115, 0.5, g('TJ_GUARD') / 1000, ['81°C', '115°C']) +
      stepperField('sh-h', '持续几秒才触发', g('TJ_GUARD_HOLD'), '1') +
      stepperField('sh-r', '降到多少度以下解除 (°C)', (g('TJ_GUARD_REARM') / 1000).toFixed(1), '0.5') +
      stepperField('sh-c', '并保持几秒才解除', g('TJ_GUARD_COOL'), '10'),
    buttons: [BTN_CANCEL, BTN_SAVE],
    onDone: async () => {
      const t = parseFloat($('sh-tt').value), gd = parseFloat($('sh-tg').value), h = parseInt($('sh-h').value, 10), r = parseFloat($('sh-r').value), c = parseInt($('sh-c').value, 10);
      const bad = tjProblem(t, gd, h, r, c);
      if (bad) { dlgError(bad); return false; }
      const mc = v => String(Math.round(v * 1000));
      try { const pend = await apply({ TJ_TARGET: mc(t), TJ_GUARD: mc(gd), TJ_GUARD_HOLD: String(h), TJ_GUARD_REARM: mc(r), TJ_GUARD_COOL: String(c) }); toast(saveText(true, '', pend) + '：' + t + '°C 降频，' + gd + '°C 保护'); }
      catch (e) { dlgError(saveText(false, e.message)); return false; }
      render(); return true;
    }
  });
  bindRange('sh-tt', degC); bindRange('sh-tg', degC);
  dlg.tjp = (t, g2) => {
    $('sh-tt').value = t; $('sh-tg').value = g2;
    ['sh-tt', 'sh-tg'].forEach(id => $(id).dispatchEvent(new Event('input', { bubbles: true })));
  };
}

// ==================== 完整日志 ====================
// 分组标题右侧的「说明」：正文写在页面里（index.html 的 .help），这里只负责放进对话框
function helpSheet(a){
  const src = $(a.dataset.help);
  if (!src) return;
  openDialog({ title: a.getAttribute('aria-label'), body: '<div class="hint help-body">' + src.innerHTML + '</div>', buttons: [{ act: 'close', text: '知道了', cls: 'pri' }] });
}
async function logSheet(){
  openDialog({
    title: '完整日志',
    msg: '后台服务最近 120 行记录，最新在底部。',
    body: '<pre class="log" id="sh-log" tabindex="0" aria-label="日志内容">读取中</pre>',
    buttons: [{ act: 'close', text: '关闭' }]
  });
  let txt;
  try { txt = await run(CTLQ + ' log 120'); } catch (e) { txt = e.message; }
  const el = $('sh-log');
  if (el) { el.textContent = txt; el.scrollTop = el.scrollHeight; }
}
