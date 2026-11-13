// 生成 WebUI 图标文件 module/v3/webroot/icons.js。
// 用法：node scripts/gen_webui_icons.js <COUI-Kit 仓库目录>
// 读 COUI-Kit 的 Pages/data.js（91 个图标的 SVG），按下面的清单取出几何，颜色换成 currentColor 由页面样式决定。
// 清单里的名字写成「图标名:Filled」或「图标名:Outlined」；页面里用 icon('图标名') 取，同名两种样式时 Outlined 记作「图标名O」。
// 图标来源与权利说明写在生成文件的头部注释里（见 HEADER）。
const fs = require('fs');
const path = require('path');
const { execFileSync } = require('child_process');

const WANT = [
  // 底部导航：总览、性能、充电
  'Grid:Filled', 'Fan:Filled', 'Battery:Filled',
  // 总览「现在」各行的前导图标（充电一行与导航共用 Battery）
  'Sun:Filled', 'GridSliders:Filled', 'Gamepad:Filled',
  // 行尾箭头与操作
  'Next:Filled', 'Add:Outlined', 'WandSpark:Outlined',
];

function fail(msg) {
  console.error('gen_webui_icons: ' + msg);
  process.exit(1);
}

// 一个图标的 SVG 文本 -> { vb, body }：去掉裁剪到画布的 clipPath，带染色标记的填充与描边换成 currentColor
function convert(name, svg) {
  const vb = (/viewBox="([^"]+)"/.exec(svg) || [])[1];
  if (!vb) fail(name + ' 没有 viewBox');
  let body = svg.replace(/^<svg[^>]*>/, '').replace(/<\/svg>\s*$/, '');
  body = body.replace(/<defs>.*?<\/defs>/g, '').replace(/<g clip-path="[^"]*">/g, '<g>');
  body = body.replace(/<path [^>]*\/>/g, tag => {
    let t = tag;
    if (/data-coui-fill="true"/.test(t)) t = t.replace(/ fill="#[0-9A-Fa-f]{6}"/, ' fill="currentColor"');
    if (/data-coui-stroke="true"/.test(t)) t = t.replace(/ stroke="#[0-9A-Fa-f]{6}"/, ' stroke="currentColor"');
    return t.replace(/ data-coui-(fill|stroke)="true"/g, '');
  });
  // 去掉只剩一层的空分组
  while (/^<g>(.*)<\/g>$/.test(body)) body = body.replace(/^<g>(.*)<\/g>$/, '$1');
  if (/url\(#|<(linearGradient|radialGradient)/.test(body)) fail(name + ' 带渐变或引用，不能直接染色，换一个图标');
  if (/#[0-9A-Fa-f]{6}/.test(body)) fail(name + ' 还有写死的颜色：' + body.match(/#[0-9A-Fa-f]{6}/)[0]);
  return { vb, body };
}

function main(argv) {
  const repo = argv[2];
  if (!repo) fail('用法：node scripts/gen_webui_icons.js <COUI-Kit 仓库目录>');
  const dataJs = path.join(repo, 'Pages', 'data.js');
  if (!fs.existsSync(dataJs)) fail('找不到 ' + dataJs);
  // data.js 只做一件事：给 window.COUI_ICON_DATA 赋值。在隔离的上下文里执行，取出数据。
  const vm = require('vm');
  const box = { window: {} };
  vm.createContext(box);
  vm.runInContext(fs.readFileSync(dataJs, 'utf8'), box, { filename: 'data.js' });
  const data = box.window.COUI_ICON_DATA;
  if (!data || !Array.isArray(data.icons)) fail('data.js 里没有 COUI_ICON_DATA.icons');
  let commit;
  try { commit = execFileSync('git', ['-C', repo, 'log', '-1', '--format=%h %cs'], { stdio: ['ignore', 'pipe', 'ignore'] }).toString().trim(); } catch { commit = '未知'; }

  const out = {};
  for (const w of WANT) {
    const [name, style] = w.split(':');
    const it = data.icons.find(i => i.name === name && i.style === style);
    if (!it) fail('COUI-Kit 里没有 ' + w);
    if (it.mode !== 'tint') fail(w + ' 不是可染色图标（mode=' + it.mode + '）');
    const key = style === 'Outlined' && WANT.indexOf(name + ':Filled') >= 0 ? name + 'O' : name;
    out[key] = convert(w, it.day);
  }

  const HEADER = [
    '// 本文件由 scripts/gen_webui_icons.js 生成，不要手改；要增减图标改脚本里的清单后重新生成。',
    '// 图标几何取自 COUI-Kit（https://github.com/ItosEO/COUI-Kit，提交 ' + commit + '）的 Pages/data.js。',
    '// 这些图标是 COUI-Kit 从 ColorOS 系统应用里取出的矢量，权利属于 OPPO 及上游；COUI-Kit 的 NOTICE 写明它们',
    '// 不适用该项目的 MPL-2.0 许可，也不另外授权。本仓库只在自用模块的页面里使用，不对它们主张或授予任何权利。',
    '// 用到的图标：' + WANT.join('、') + '。',
  ].join('\n');
  const lines = Object.keys(out).map(k => '  ' + k + ': [' + JSON.stringify(out[k].vb) + ', ' + JSON.stringify(out[k].body) + ']');
  const js = HEADER + '\nconst ICONS = {\n' + lines.join(',\n') + '\n};\n' +
    '// 图标一律是装饰：aria-hidden，名字由所在的按钮或行给出。cls 追加到 class 上（颜色、尺寸）。\n' +
    'function icon(name, cls){\n' +
    '  const it = ICONS[name];\n' +
    "  if (!it) return '';\n" +
    "  return '<svg class=\"ic' + (cls ? ' ' + cls : '') + '\" viewBox=\"' + it[0] + '\" fill=\"none\" aria-hidden=\"true\" focusable=\"false\">' + it[1] + '</svg>';\n" +
    '}\n';
  const dst = path.join(__dirname, '..', 'module', 'v3', 'webroot', 'icons.js');
  fs.writeFileSync(dst, js);
  console.log('written ' + dst + ' (' + Object.keys(out).length + ' icons, ' + js.length + ' bytes)');
}

main(process.argv);
