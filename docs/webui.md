# WebUI 读写约定与页面结构

配置项语义、默认值与状态字段见[module.md](module.md)，验收见[safety-audit.md](safety-audit.md)。

## 读写约定

`webroot/` 下的页面脚本通过 `window.ksu.exec()` 调用 `ctl.sh`，**不监听任何端口**，仅限本机。三页：总览、性能、充电；曲线编辑先存草稿，底部保存条统一提交。

状态过期阈值 30 秒（`pure.js` 的 `STATE_STALE_S`）的依据：v2.0.12 上一小时每秒只读观察（`scripts/stale_observe.sh`），3600 个样本最大间隔 19 秒、超过 30 秒 0 次；只覆盖未充电、日常使用。原始记录在 Git 历史 a5d880b:data/releases/v2.0.12/stale-observe/。

充电卡片按「模块 / 系统 / 测量」三行并排显示，不由页面推断因果；快充芯片未工作时只写「原因从现有信息无法判断」。

页面结构分四层：桥接（`run`、`apply`，同一时刻只有一个 `apply`）、状态（最近快照 `S`、曲线草稿 `D`）、推导（`pure.js`，纯函数）、渲染（`render()` 填 DOM，不做判断）。文案不使用「限流」（它既指模块封顶也指系统限流）。

曲线卡片的「预设」只把模板填进草稿，保存后才写配置，不改已保存的现场配置。充电预设末档在 48°C 前。GPU 激进不从 40°C 起：那是日常待机温度，会反复封顶。

WebUI 依赖 KernelSU 注入的 `window.ksu`，普通浏览器里读写不了真实状态与配置。离线验证分三层：`scripts/test_webui_units.js`（语法、推导层、页面骨架无障碍）、`xtctool webui-mock`（带模拟桥接与故障场景的页面）、`xtctool webui-agent`（在无头浏览器里按「角色 + 名字」操作模拟页并核对）；用法见各自 `--help`。
**凡动 WebUI 的改动，必须由用户在真实模块页面验收通过才允许发版。**

## 视觉规格

视觉取 ColorOS 的界面规范，数值对照 [COUI-Kit](https://github.com/ItosEO/COUI-Kit)（Jetpack Compose 组件库，MPL-2.0）的源码重新用 CSS 写出，没有复制它的代码；具体数值以 `coui.css` 为准。`index.html` 引用管理器提供的 `internal/insets.css`，页面因此铺到状态栏与手势条下面，顶栏、底部导航、保存条与对话框按 `--window-inset-*` 留出安全区。

图标权利不在 COUI-Kit 的 MPL-2.0 之内（见 `icons.js` 文件头），自用可以；模块若要公开分发，应先换成自绘或许可明确的图标（改 `gen_webui_icons.js` 的清单或直接替换 `icons.js`）。

## 无障碍与自动化

页面要能被读屏使用，也要能被 agent 不看截图直接操作和验收，所以无障碍树就是页面的操作接口。约定如下，`index.html` 里写死的部分由 `test_webui_units.js` 静态核对，脚本生成的部分由 `xtctool webui-agent audit` 在浏览器里核对：

- 开关是 `role="switch"` 的按钮，`aria-checked` 表示状态，`aria-describedby` 指向它下面那行实时说明；处理中为 `aria-busy="true"`。
- 底部导航是 `tablist` / `tab`（`aria-selected`、`aria-controls`），三页是 `tabpanel`，未显示的页带 `hidden`。导航项的名字固定不变；该页有未保存的更改时，它的说明（`aria-describedby`）为「有未保存的更改」。
- 对话框是 `role="dialog"`（确认框为 `alertdialog`），`aria-modal`，名字是标题；打开时背景 `inert`（不在无障碍树里），关闭后焦点回到打开它的控件，Esc 等于取消。不使用浏览器自带的 `confirm`。校验不通过的原因写在对话框里的 `role="alert"` 段。
- 仪表、保护行、「现在」各行都是按钮，名字把读数写全，如「电池保护：监视中，现在 38.4°C，上限 50.0°C。点按调整」。档位行的名字如「CPU 上限第 2 档：46.0°C 及以下，性能核 3.51 GHz，超大核 4.51 GHz」，当前温度所在的一档带 `aria-current`。

真机上的模块页面也能用 `xtctool webui-agent`（源码在 `tools/internal/webuiagent`）操作：在 KernelSU 管理器（如 SukiSU）设置里打开「WebView 调试」，模块页面开在前台，在手机的 Debian 里以 root 运行 `xtctool webui-agent --endpoint webview tree`。手机上的 xtctool 在手机 Debian 的仓库 checkout 里用 `go -C tools build -o /usr/local/bin/xtctool ./cmd/xtctool` 构建，没有 Go 时在本机 `GOOS=linux GOARCH=arm64` 交叉编译后传过去。这条路只辅助验收。`shot` 在真机 WebView 上对带背景模糊的图层会截歪（顶栏状态胶囊被压扁），看真实像素用 Android 一侧的 `screencap -p`。

### 后台虚拟屏

`xtctool webui-vd`（源码在 `tools/internal/webuivd`，用法见 `--help`）在手机上建一块看不见的虚拟屏，把模块页面另开一份到上面，页面退到后台也能操作。

要知道的几点：

- 连上的是真实页面和真实守护，保存会真的写配置。验收时每一步以守护一侧读数为准（`ctl.sh snapshot` 的配置值与两个 `conf_sha`、`engine.log`），改动经页面改回，结束后核对配置文件与开始前相同。页面保存会把缺省项按默认值写成显式行（见过 `GPU_HYST=20`、`CHG_STOCK_OFF=1`），改回后哈希仍对不上：确认只多出这几行且值等于默认，再从配置文件里去掉。
- 带状态栏时页面是从桌面放大进场的，进场期间窗口接收触摸的区域跟着缩放，点下去会偏；`start` 等这个区域铺满并稳定后才返回。出过一次点偏的触摸关掉了「CPU 上限」开关，所以哪怕只是试工具，结束后也要核对配置文件的哈希与 `engine.log` 里有没有多出来的 `config reloaded`。页面这时可能还在读第一次数据，核对前先跑一条 `xtctool webui-agent ... wait`。
- 打开页面用的网址带令牌，令牌不要写进记录。
