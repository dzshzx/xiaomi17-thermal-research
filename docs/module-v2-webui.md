# 模块 v2.0：WebUI 读写约定与页面结构

> 本页从[模块 v2.0 实现说明](module-v2.md)同名一节原样移出；配置项语义、默认值与状态字段以原文为准，验收见[safety-audit.md](safety-audit.md)。

## 4. WebUI（KernelSU 内置，不开端口）
`webroot/` 下的页面脚本通过 `window.ksu.exec()` 调用 `ctl.sh`，**不监听任何端口**，仅限本机。
四页：总览、芯片、性能、充电。页面跟随 `prefers-color-scheme`，用 `--window-inset-*` 预留安全区；曲线编辑先存草稿，底部保存条统一提交。

v2.0.13 起页面与 `ctl.sh` 之间只有四条命令，构成读写约定：

| 命令 | 作用 | 说明 |
|---|---|---|
| `snapshot` | 一次返回全部：`meta.*`（存活、PID、版本、当前时间、配置文件哈希）、`st.*`（state.txt 全部字段）、`cf.*`（31 个配置项的生效值，规则同 `get`）、`fq.*`（四张频率表） | 状态、配置与两个哈希来自同一时刻 |
| `apply 'KEY=VALUE' ...` | 多项原子写入：全部校验通过后一次改写文件、读回确认；任一项非法整批不写，并打印 `ctl.sh` 的拒绝原因 | 校验规则（`conf_check`）与各单项命令一致；配置项必须在 `CONF_KEYS` 内 |
| `defaults` | 打印内置默认（`xtcd defaults`，与守护 `internal/conf` 同源，`test_webui_units.js` 核对页面配置项清单与之一致） | 页面启动时读取，作为页面唯一的默认值来源 |
| `log N` | 日志尾部 | — |

v3（守护改 Go，见 [daemon-v3.md](daemon-v3.md)）起 `ctl.sh` 只转发给 `xtcd ctl`，四条命令不变，文案沿用 v2（报错里的「键」改称「配置项」）；配置项增至 33 个（新增 `RUNTIME_HYST`、`GPU_HYST`，CPU 与 GPU 曲线的降温缓冲），`defaults` 与 `snapshot` 的 `cf.*` 同步 33 项，性能页的 CPU 卡片与 GPU 卡片各多一个「降温缓冲」入口，`scripts/test_webui_units.js` 的默认值改从本机构建的 `xtcd defaults` 取。

守护把已加载配置的哈希写进 `state.txt`（`conf_sha`）。页面比较 `meta.conf_sha` 与 `st.conf_sha`：相同为「已生效」，不同为「已保存，等待守护读取」；旧守护没有该字段时不提示。保存结果只有三种文案：`已生效`、`已保存，等待守护读取`、`保存失败：<ctl.sh 原话>`。

`state.txt` 同时增加充电测量：`usb_uv`、`usb_ua`、`bat_ua`、`cp_vbus`、`cp_ibus`、`wtr`、`wctrl`（系统充电温控档位）。充电卡片按「模块 / 系统 / 测量」三行并排显示，不由页面推断因果；快充芯片未工作时只写「原因页面现有信息不能判断」。

页面结构分四层：桥接（`run`、`apply`，同一时刻只有一个 `apply`）、状态（最近快照 `S`、曲线草稿 `D`）、推导（`// ==== pure:begin ====` 到 `// ==== pure:end ====`，纯函数，输入快照输出视图模型，`test_webui_units.js` 只执行这一段）、渲染（`render()` 填 DOM，不做判断）。文案分四类不混用：模块动作（"模块已…"）、系统动作（"系统…"）、测量值、未知；全页只用五个动作词：放行、封顶、交给系统、接管、保护，不使用「限流」（它既指模块封顶也指系统限流）。

- 曲线卡片的「预设」只把模板填进草稿，保存后才写配置，不会改动已保存的现场配置。三组预设（CPU、GPU、充电）的数值必须取自标定表或电流可选项，温度升序，交还温度高于末档，充电末档在 48°C 前交给系统；「激进」在任何温度下都不比同组其他会交还的预设更紧（`test_webui_units.js` 逐 0.1°C 检查）。2026-10-20 调整：CPU 激进改为 50°C 起只削 Prime 最高几档、62°C 交给系统；GPU 激进由 40°C（日常待机温度，会反复封顶）改为 48°C 起；充电激进改为 43°C 12A、46°C 9A；CPU 仅保护改为 50°C 以下不管，与 GPU 仅保护一致。
- 版本号**不在页面里写死**：来自 `snapshot` 的 `meta.version`（读 `module.prop`）。
  `scripts/check.sh` 第 9 项会机械拦住"页面里出现 `vX.Y.Z` 字面量"的回退。
- 配置mtime在下一轮自动检测并热重载，无需重启；每轮为两秒等待加工作耗时，不承诺两秒内完成。

注意：WebUI 依赖 KernelSU 注入的 `window.ksu`，**无法在普通浏览器端到端验证**；
离线只能验 JS 语法与推导层（`scripts/test_webui_units.js`）；`scripts/webui_mock_test.py` 生成带模拟桥接、可切换场景的页面（含 `applyfail`、`lag`、`stale`、`dead` 等故障场景），用于离屏浏览器查看与操作。
**凡动 WebUI 的改动，必须由用户在真实模块页面验收通过才允许发版。**

