# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## 项目与权威入口

Xiaomi 17（pudding，SM8850/canoe，Android 16）的温控机制研究与 KernelSU 模块 `xiaomi17_charge_thermal`。交付状态先读 README，再按 docs/README.md 定位主题。

- 模块行为与验收：docs/module-v2.md、docs/safety-audit.md（候选验收与开放问题的唯一清单）。
- LMH 研究：docs/lmh-mechanism.md。发布步骤：docs/release-flow.md。
- 正式包与部署身份见 data/releases/<现役版本>/；Git 与工作区收尾凭证见 data/knowledge-closeout/ 下最新一份，操作前重新核对。
- 带「当前结论速览」的研究文档先读速览，再按需读证据章节；历史段带日期，不能当作当前行为。
- scripts/README.md 登记每个工具及其副作用（新工具先登记）；data/README.md 登记证据主题。

## 常用命令

交付前六项离线检查（均不触碰真实 sysfs）；CI 与 release.sh 使用相同六项：

```sh
bash scripts/check.sh            # 9 项仓库守卫，--quiet 只出结论
uv run --locked --script scripts/test_safety.py   # 守护状态机：充电/GPU/保险丝/清理分支
uv run --locked --script scripts/test_tj_layer.py # 配置层与芯片降频温度
uv run --locked --script scripts/test_daemon_overhead.py # 常态批量校验与读取兼容性
node scripts/test_webui_units.js # WebUI 语法与 pure 段换算
uv run --locked --script scripts/test_deploy_inplace.py # 隔离部署与回滚
```

- 测试脚本没有单用例选择器，整文件运行只需数秒。`TEST_SHELL=dash`（或 busybox sh）可换执行 shell；`EXPORT_SHELL=<文件> uv run --locked --script scripts/test_safety.py` 导出可在手机上跑的 Android shell 版用例。
- 构建：`uv run --locked --script scripts/build_module_zip.py [--suffix <标记>]`，产物在已忽略的 `module/release/`；候选用 `--suffix` 带改动哈希，与同版本号正式包区分。
- 固件回放：`pdp_window_trace.py`（21 项）与 `pdp_plm_trace.py`（140 项）分别运行，输入镜像须匹配记录的 SHA-256，参数见 scripts/README.md。
- WebUI 离线预览：`uv run --locked --script scripts/webui_mock_test.py <采集目录> <输出目录>`，`?sc=` 切换场景。
- 改 `scripts/deploy_inplace.sh` 后另跑 `uv run --locked --script scripts/test_deploy_inplace.py`（临时目录运行真实脚本并注入复制故障，不碰真实模块）。
- `scripts/test_module.sh` 是设备实验：会停真机守护并写 sysfs，需另行授权，不属于离线测试。

## 模块架构（module/v2/）

`module/v2/` 是现役源码；`module/` 顶层是 v1.0 历史。

- 启动链：`service.sh`（late_start）→ `run.sh` 守护，单实例由 run.sh 的 mkdir 原子锁保证。守护约 2 秒一轮，按配置文件 mtime 热重载。
- `run.sh` 由 `# ============` 段（默认配置、节点发现、体感温度合成、曲线查表、动作、配置层、芯片温度阈值、启动）和主循环里的 `# ---- ①…⑤` 段组成：保险丝 → boost → 配置层/dynamic_tj → CPU 曲线 → GPU 曲线 → 充电曲线 → 写 state.txt → 状态机。
- `test_safety.py` 与 `test_tj_layer.py` 按这些段标题注释和函数名从 run.sh 截取真实代码，在临时目录替身上执行。改段标题、函数名或段顺序时同步更新两个测试的截取锚点。
- `ctl.sh` 是 WebUI、终端和 action.sh 共用的命令入口（status/get/set/fuse/freqs/version/restart 等），set 只改配置文件，守护热重载生效。
- WebUI 唯一源是 `webroot/index.html`：经 `ksu.exec` 回调调用 ctl.sh，读 state.txt 渲染；版本号运行时取自 `ctl.sh version`（module.prop）。数据换算集中在 `// ==== pure:begin/end ====` 段供离线测试；界面文字用白话，测试会扫描内部术语。
- `state.txt` 一行一个 `key=value`，WebUI 按行解析。格式变化同步检查写入、校验、解析和 WebUI 四处。
- 配置层：`thermal/`、`thermal-nogpu/`、`thermal-nochg/`、`thermal-nogpu-nochg/` 四套载荷是删去 dynamic_ttj 段后的 mi_thermald 加密配置载荷（nogpu 另删 GPU 专用限频段，保留 BCL 等混合段；nochg 另删 MONITOR-BAT/SIC-BAT 充电段），供守护放到 `/data/vendor/thermal/config` 后由守护持有 dynamic_tj。载荷绑定当前 ROM 的 `/odm/etc` 哈希，运行时不符就跳过；ROM 升级后用 `scripts/dyntj_strip_candidate.py <mi_thermald ELF> <odm/etc 副本> <新目录> [--strip-gpu] [--strip-charge]` 重新生成四个目录再发版。
- 打包：`build_module_zip.py` 的 `FILES`（13 个文件）加默认打入的四套 `thermal*/` 载荷（逐文件核对 manifest.json 的 output_sha256，打包时转成 manifest.txt）。新增运行文件须加进 `FILES`。
- `customize.sh` 只在用户配置不存在时复制 `config.default.conf`；安装保留现场配置，源码默认值与现场配置分开记录。

## 不变量

- 设备节点全部动态发现：cdev 和传感器按 type，充电 votable 用 glob `/dev/*/*/business-votable/curr_max`。编号与混淆目录名每次重启都会变，写死会静默失效（check.sh 第 1 项拦截）。
- 单位：CPU 频率 kHz，GPU 频率 Hz；thermal_zone/temp 为 m°C，电池 temp 与 CP tdie 为 0.1°C。
- 标定表以 `freq_table.conf`、`gpu_freq_table.conf` 为源。共享节点释放后可被其他控制方改写。
- 观察限流须读 force_active/force_val/effective，日志只是旁证。记录采样时间窗，区分请求值、最终策略和实测值。
- `scaling_min/max_freq` 读回的是全部 QoS 客户的聚合值：临时写入的恢复目标在整组写入前捕获；实验中止检查频率不低于采样频率。
- 测试调用 ctl.sh/run.sh 时显式设置 `XTC_DATA`；调用 ctl.sh 还要设置 `XTC_MODDIR` 指向测试副本：手机端 Eta 的 Debian 环境与手机共用 /proc，默认路径下 restart/alive 会找到并结束真实守护（Debian 里看不到模块目录，只杀不起）。
- `.github/workflows/release.yml` 与 `ci/release.yml` 保持逐字节一致（check.sh 第 8 项）。
- 文档、脚本、提交信息用文字表达，项目内不使用 emoji（check.sh 第 6 项）。`docs/` 新文档须登记进 docs/README.md（第 5 项）。

## 两端开发：手机上的 Eta 与本机

本项目同时在两处开发，共用 GitHub origin 的 main：

- **手机端 Eta**（Android 系统级 Agent，github.com/Mangi-11/Eta）：有 Android root shell，另有 proot 里的 Debian 环境，工作目录 `/workspace`，本仓库克隆在 `/workspace/repos/xiaomi17-thermal-research`。用户在 Eta 里配置的共享文件夹出现在 `/workspace/mounts/<名称>`（每个子目录对应一个 Android 目录）；Android 侧不识别 `/workspace`。设备采集、原地部署、`test_module.sh` 与硬件实验都在 Eta 那一端执行。
- **本机（WSL，Claude Code）**：没有共享挂载和 adb，碰不到手机。这里做离线开发、测试、构建候选包和文档；需要上手机的步骤写成仓库脚本或候选 ZIP，并写明命令、副作用和读回项，交给用户或 Eta 执行。
- Eta 直接提交并推送 main，提交身份可能是 `eta <eta@local>`。开工前先 `git fetch` 核对 origin/main；与本地有分歧时先汇报，保留 Eta 一侧的提交。
- Eta 不会自动加载仓库里的说明文件，它使用的项目规则写在 AGENTS.md。改项目规则或不变量时，CLAUDE.md 与 AGENTS.md 同步更新，两份各自完整。
- 文档里的「获准记忆」指 Eta 在手机上的长期记忆（MEMORY.md），本机写不到。需要同步记忆时，在汇报里列出具体条目，由用户在 Eta 里更新。

## 设备事实

- 手机路径：模块 `/data/adb/modules/xiaomi17_charge_thermal`，配置 `/data/adb/xiaomi_charge_thermal/config.conf`，读状态 `sh <模块目录>/ctl.sh status`。
- 当前 KernelSU profile 下 Root 看到的 `/data/data` 不是用户 0 真实应用目录；应用数据从 `/data_mirror/data_ce/null/0/` 只读复制。
- 原始固件副本留设备工作区（如 `/data/local/tmp/eta/`），仓库只存摘要、哈希与复现工具。持续采集先查既有任务与新样本，避免重复启动。

## 执行与发布边界

- 任务开始核对 Git 状态，按 diff 归属保留已有改动；清场须完整汇报后经用户明确确认。
- LMH 研究用只读证据或离线回放；硬件参数写入、施加负载、固件日志与 trace 观测分别说明并取得授权。
- 交付顺序：隔离验证 → 候选 ZIP（文件名带改动哈希）→ 用户刷入，或按用户要求原地部署（`scripts/deploy_inplace.sh`：校验哈希、备份模块目录、逐文件覆盖并 cmp、删除 customize.sh、`ctl.sh restart` 后读回 state 与日志，不重启手机）。
- 用户要求线上构建或原子替换时，执行docs/release-flow.md的对应分支：CI成功及资产校验后部署；原子替换用已验证的整目录RENAME_EXCHANGE，不把逐文件覆盖称为原子操作。
- 真实 WebUI 改动需用户在模块页面验收；页面显示正确不等于保存链路通过。
- 升版本（`module/v2/module.prop`，versionCode 单调递增）、commit/push、打 tag、发 Release 都在用户确认后进行。`scripts/release.sh` 要求 CHANGELOG 有 `## [vX.Y.Z]` 章节、工作区干净、标签尚不存在；`--dry-run` 仍会 fetch 并写本地构建产物。
- 修改当下状态摘要时同步 README、docs/README.md 专题索引和获准记忆（见上文 Eta 一节），避免同一状态多处独立维护。
