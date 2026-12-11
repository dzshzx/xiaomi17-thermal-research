# WebUI 读写约定与页面结构

配置项语义、默认值与状态字段见[module.md](module.md)，验收见[safety-audit.md](safety-audit.md)。

## 读写约定

`webroot/` 下的页面脚本通过 `window.ksu.exec()` 调用 `ctl.sh`，**不监听任何端口**，仅限本机。三页：总览、性能、充电；曲线编辑先存草稿，底部保存条统一提交。

页面与 `ctl.sh` 之间只有四条命令：

| 命令 | 作用 | 说明 |
|---|---|---|
| `snapshot` | 一次返回全部：`meta.*`（存活、PID、版本、当前时间、配置文件哈希）、`st.*`（state.txt 全部字段）、`cf.*`（配置文件里的原始值，读法同 `get`；缺项或空值打印为空、不回落到默认，生效值由页面按 `defaults` 自己算）、`fq.*`（四张频率表） | 状态、配置与两个哈希来自同一时刻 |
| `apply 'KEY=VALUE' ...` | 多项原子写入：全部校验通过后一次改写文件、读取核对；任一项非法整批不写，并打印拒绝原因 | 校验规则与各单项命令一致，只在 `internal/conf` 一处 |
| `defaults` | 打印内置默认（`xtcd defaults`，与守护 `internal/conf` 同源） | 页面启动时读取，作为页面唯一的默认值来源 |
| `log N` | 日志尾部 | — |

守护把已加载配置的哈希写进 `state.txt`（`conf_sha`）。页面比较 `meta.conf_sha` 与 `st.conf_sha`：相同为「已生效」，不同为「已保存，等后台服务读取」。保存结果只有三种文案：`已生效`、`已保存，等后台服务读取`、`保存失败：<ctl.sh 原话>`。

`st.ts_epoch` 比页面当前时间落后超过 30 秒（`pure.js` 的 `STATE_STALE_S`）时，页面提示「状态没有更新」。阈值的实测依据是 v2.0.12 上一小时的只读观察（`scripts/stale_observe.sh`，每秒读一次）：3600 个样本最大间隔 19 秒，超过 30 秒 0 次；只覆盖未充电、日常使用。原始记录在 Git 历史 a5d880b:data/releases/v2.0.12/stale-observe/。

充电卡片按「模块 / 系统 / 测量」三行并排显示，不由页面推断因果；快充芯片未工作时只写「原因从现有信息无法判断」。

页面结构分四层：桥接（`run`、`apply`，同一时刻只有一个 `apply`）、状态（最近快照 `S`、曲线草稿 `D`）、推导（`pure.js`，纯函数，输入快照输出视图模型，`test_webui_units.js` 只执行这个文件）、渲染（`render()` 填 DOM，不做判断）。文案分四类不混用：模块动作（"模块已…"）、系统动作（"系统…"）、测量值、未知；全页只用五个动作词：放行、封顶、交给系统、接管、保护，不使用「限流」（它既指模块封顶也指系统限流）。

曲线卡片的「预设」只把模板填进草稿，保存后才写配置，不会改动已保存的现场配置。三组预设（CPU、GPU、充电）的数值必须取自标定表或电流可选项，温度升序，交还温度高于末档，充电末档在 48°C 前交给系统；「激进」在任何温度下都不比同组其他会交还的预设更紧（`test_webui_units.js` 逐 0.1°C 检查）。GPU 激进不从 40°C 起：那是日常待机温度，会反复封顶。预设数值在 `pure.js`。

WebUI 依赖 KernelSU 注入的 `window.ksu`，在普通浏览器里读不到真实状态、也写不了真实配置。离线验证分三层：`scripts/test_webui_units.js` 验 JS 语法、推导层与页面骨架的无障碍约定；`xtctool webui-mock` 生成带模拟桥接、可切换场景的页面（含 `applyfail`、`lag`、`stale`、`dead` 等故障场景）；`xtctool webui-agent` 在无头浏览器里按「角色 + 名字」操作这张模拟页，核对发出的写命令与无障碍树。
**凡动 WebUI 的改动，必须由用户在真实模块页面验收通过才允许发版。**

## 页面文件

`webroot/` 是平铺的一层文件，`index.html` 以经典脚本按下面的顺序加载，顶层声明共享全局作用域（`scripts/check.sh` 按这个顺序拼接后查未定义与未使用）：

| 文件 | 职责 |
|---|---|
| `coui.css` | 颜色与尺寸变量（浅色、深色各一套）、通用组件：顶栏（一行：左边当前页标题，右边后台服务状态）、卡片与行、徽标、开关、按钮、滑块、数字输入、对话框、底部导航、保存条、提示 |
| `app.css` | 本页面专用：状态卡、仪表、保护进度条、芯片温度条、曲线图、档位行、日志 |
| `pure.js` | 推导层：解析快照、换算、全部状态文案与档位 / 曲线的文字说明；离线测试只执行这一段 |
| `icons.js` | 图标（由 `scripts/gen_webui_icons.js` 生成，不手改）与 `icon()` |
| `kit.js` | 通用界面件：取元素、稳定写入（内容没变不动 DOM）、提示与操作记录、对话框、表单件 |
| `app.js` | 桥接（`run`、`apply`）、状态（`S`、`D`）、页面切换、开关、曲线草稿与保存 |
| `charts.js` | 仪表与曲线图（SVG） |
| `pages.js` | 渲染：把视图模型填进三页，不做判断 |
| `sheets.js` | 编辑对话框：档位、过热交还、降温缓冲、预设、保护温度、芯片降频温度、完整日志 |
| `main.js` | 事件分发、读取（`refresh`）、启动与 5 秒定时刷新 |

## 视觉规格

视觉取 ColorOS 的界面规范，数值对照 [COUI-Kit](https://github.com/ItosEO/COUI-Kit)（Jetpack Compose 组件库，MPL-2.0）的源码重新用 CSS 写出，没有复制它的代码；具体数值以 `coui.css` 为准。`index.html` 引用管理器提供的 `internal/insets.css`，页面因此铺到状态栏与手势条下面，顶栏、底部导航、保存条与对话框按 `--window-inset-*` 留出安全区。

图标的权利归属见 `icons.js` 文件头（权利属于 OPPO，不在 COUI-Kit 的 MPL-2.0 许可之内）。本仓库是自用模块，可以使用；模块若要公开分发，应先换成自绘或许可明确的图标（改 `gen_webui_icons.js` 的清单或直接替换 `icons.js`，页面其余部分不用动）。

## 无障碍与自动化

页面要能被读屏使用，也要能被 agent 不看截图直接操作和验收，所以无障碍树就是页面的操作接口。约定如下，`index.html` 里写死的部分由 `test_webui_units.js` 静态核对，脚本生成的部分由 `xtctool webui-agent audit` 在浏览器里核对：

- 能点的东西一律是 `<button>` 或原生表单控件；名字来自可见文字或 `aria-label`，同一角色下全页不重名。重复出现的控件用所属卡片做前缀，如「CPU 上限：添加一档」「GPU 上限：预设」。
- 开关是 `role="switch"` 的按钮，`aria-checked` 表示状态，`aria-describedby` 指向它下面那行实时说明；处理中为 `aria-busy="true"`。
- 底部导航是 `tablist` / `tab`（`aria-selected`、`aria-controls`），三页是 `tabpanel`，未显示的页带 `hidden`。导航项的名字固定不变；该页有未保存的更改时，它的说明（`aria-describedby`）为「有未保存的更改」。
- 对话框是 `role="dialog"`（确认框为 `alertdialog`），`aria-modal`，名字是标题；打开时背景 `inert`（不在无障碍树里），关闭后焦点回到打开它的控件，Esc 等于取消。不使用浏览器自带的 `confirm`。校验不通过的原因写在对话框里的 `role="alert"` 段。
- 仪表、保护行、「现在」各行都是按钮，名字把读数写全，如「电池保护：监视中，现在 38.4°C，上限 50.0°C。点按调整」。档位行的名字如「CPU 上限第 2 档：46.0°C 及以下，性能核 3.51 GHz，超大核 4.51 GHz」，当前温度所在的一档带 `aria-current`。
- 曲线图是 `role="img"`，名字是 `pure.js` 的 `curveSummary()` 给出的文字版（档数、每档管到几度按什么、交还温度、当前落在哪一档）；图形本身 `aria-hidden`。图标一律 `aria-hidden`。
- 滑块是原生 `<input type="range">`，读数同时写进 `aria-valuetext` 与 `aria-describedby`（Chromium 的无障碍树对原生滑块只报数值，读数要从说明里取），两侧另有「调低一档 / 调高一档」按钮。
- `<main>` 的 `aria-busy`：读取或保存期间为 `true`，页面按最新快照填好后为 `false`。自动化先等它变回 `false` 再读页面。
- 提示写进 `#toast`（`role="status"`），同时追加到不显示的 `#oplog`（`role="log"`），提示消失后仍能读到结果。读不到模块状态时 `#errbox`（`role="alert"`）出现。
- 渲染只在内容变化时改 DOM（`setHtml` / `setText` / `setAttr`），5 秒一次的刷新不会让已取得的节点失效，也不打断焦点。

自动化工具是 `xtctool webui-agent`（源码在 `tools/internal/webuiagent`），命令、连接目标与副作用见 `xtctool webui-agent --help`。离线用法（在仓库根运行）：

```bash
# 离线：模拟页 + 无头 Chromium
go -C tools run ./cmd/xtctool webui-mock <采集目录> <输出目录>
chrome-headless-shell --no-sandbox --remote-debugging-port=9222 "file://<输出目录>/index.html" &
go -C tools run ./cmd/xtctool webui-agent --endpoint tcp:127.0.0.1:9222 script <<'EOF'
viewport 393 852 3
click tab 性能
click button "CPU 上限第 2 档" --contains
click button 性能核最高：调低一档
click button 完成
click button 保存更改
wait
text log 模拟：已发出的写命令
audit
EOF
```

真机上的模块页面也能用同一个工具操作：在 KernelSU 管理器（如 SukiSU）设置里打开「WebView 调试」，把模块页面开在前台，然后在手机的 Debian 里以 root 运行 `xtctool webui-agent --endpoint webview tree`。手机上的 xtctool 在手机 Debian 的仓库 checkout 里构建：`go -C tools build -o /usr/local/bin/xtctool ./cmd/xtctool`；那里没有 Go 时在本机交叉编译 `GOOS=linux GOARCH=arm64 go -C tools build -o /tmp/xtctool-arm64 ./cmd/xtctool` 再传过去。连上的是真实页面，`click`、`set`、`key`、`eval` 会真的改配置。这条路只用于辅助验收，不替代用户在真实页面上的验收。两点要知道：模块页面退到后台后 WebView 被系统暂停，命令会超时，页面必须在前台（或用下面的后台虚拟屏）；`shot` 在真机 WebView 上对带背景模糊的图层会截歪（顶栏的状态胶囊被压扁），要看真实像素用 Android 一侧的 `screencap -p`。

### 后台虚拟屏

`xtctool webui-vd`（源码在 `tools/internal/webuivd`）在手机上建一块看不见的虚拟屏，把模块页面另开一份到上面，用户在主屏上照常用别的应用。命令、副作用与它和实体屏的差异见 `xtctool webui-vd --help`。在手机 Debian 的仓库 checkout 里运行（`build` 要找到 `scripts/vdisplay/VdHold.java`）。

```sh
xtctool webui-vd start                    # 建屏（带状态栏）并打开模块页面（管理器里要先打开过一次模块页面，之后可以退到后台）
sudo xtctool webui-agent --endpoint webview audit   # 同一页面开了两份时自动取正在显示的那份
xtctool webui-vd tap 266 773              # 真实触摸，坐标是页面的 CSS 像素
xtctool webui-vd shot /tmp/page.png       # 虚拟屏的真实像素
xtctool webui-vd stop                     # 关页面、释放虚拟屏、核对没有留下东西
```

要知道的几点：

- 连上的是真实页面和真实守护，拨开关、保存都会真的写配置。验收时每一步以守护一侧的实际读数为准（`ctl.sh snapshot` 的配置值与两个 `conf_sha`、`engine.log`），改动经页面改回，结束后核对配置文件与开始前相同。页面保存时会把配置里原本缺省的项按默认值写成显式的一行（见过 `GPU_HYST=20`、`CHG_STOCK_OFF=1`），经页面改回后哈希仍对不上；先确认只多出这几行、值都等于默认，再从配置文件里去掉。
- 带状态栏时页面是从桌面放大进场的，进场期间窗口接收触摸的区域跟着缩放，点下去会偏；`start` 等这个区域铺满并稳定后才返回。出过一次点偏的触摸关掉了「CPU 上限」开关，所以哪怕只是试工具，结束后也要核对配置文件的哈希与 `engine.log` 里有没有多出来的 `config reloaded`。页面这时可能还在读第一次数据，核对前先跑一条 `xtctool webui-agent ... wait`。
- 打开页面用的网址带令牌，令牌不要写进记录。
- 这条路由 agent 操作，不等于用户在自己屏幕上的验收；发布前的确认照旧由用户给出。
