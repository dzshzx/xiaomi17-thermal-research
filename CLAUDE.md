# CLAUDE.md

## 项目与权威入口

Xiaomi 17（pudding，SM8850/canoe）的温控机制研究与 KernelSU 模块 `xiaomi17_charge_thermal`。系统与部署版本先读 README，再按 docs/README.md 定位主题。

- 模块行为与验收：docs/module-v2.md、docs/safety-audit.md（候选验收与开放问题的唯一清单）。
- LMH 研究：docs/lmh-mechanism.md。发布步骤：docs/release-flow.md。
- 正式包与部署身份见 data/releases/<现役版本>/；Git 与工作区收尾凭证见 data/knowledge-closeout/ 下最新一份，操作前重新核对。
- 带「当前结论速览」的研究文档先读速览，再按需读证据章节；历史段带日期，不能当作当前行为。
- scripts/README.md 登记每个工具及其副作用（新工具先登记）；data/README.md 登记证据主题。

## 常用命令

交付前离线检查（仓库守卫、五项模块测试与六项研究原型回归，均不触碰真实 sysfs）一次跑完：`bash scripts/verify.sh`（`--quiet` 只出结论），清单只在该脚本维护；CI、release.sh 与合入前门禁（`.merge-gate.toml`）都调用它，各项也可单独运行：

```sh
bash scripts/check.sh            # 9 项仓库守卫，--quiet 只出结论
uv run --locked --script scripts/test_safety.py   # 守护状态机：充电/GPU/保险丝/清理分支
uv run --locked --script scripts/test_tj_layer.py # 配置层与芯片降频温度
uv run --locked --script scripts/test_daemon_overhead.py # 常态批量校验与读取兼容性
node scripts/test_webui_units.js # WebUI 语法与 pure 段换算
uv run --locked --script scripts/test_deploy_inplace.py # 隔离部署与回滚
(cd module/v3/daemon && go vet ./... && go test ./...)   # v3 Go 守护单元测试（本机架构）
uv run --locked --script scripts/test_daemon_parity.py  # v2 shell 与 v3 Go 守护逐轮对拍（自动构建本机版 xtcd）
```

研究原型回归六项（充电许可与生命周期模型、集成矩阵、温控策略工程及两项变异）的单独运行命令见 `docs/charge-permission-lease.md`、`docs/charge-shadow-lifetime.md`、`docs/charge-integration-matrix.md`、`docs/strategy-engineering.md`。

- 测试脚本没有单用例选择器，整文件运行只需数秒。`TEST_SHELL=dash`（或 busybox sh）可换执行 shell；`EXPORT_SHELL=<文件> uv run --locked --script scripts/test_safety.py` 导出可在手机上跑的 Android shell 版用例。
- 构建：先 `bash scripts/build_daemon.sh`（断言 Go 工具链等于 `.go-version`，交叉构建 `module/v3/xtcd`，已忽略不入库），再 `uv run --locked --script scripts/build_module_zip.py [--suffix <标记>]`，产物在已忽略的 `module/release/`；候选用 `--suffix` 带改动哈希，与同版本号正式包区分。`--module-dir module/v2` 打包冻结的 shell 回退版。
- 文档收尾先跑链接/规则检查，执行源码未改时可沿用对应发布回归凭证；要重新跑设备相关测试，仍按上述隔离边界处理。
- `scripts/test_module.sh` 是设备实验：会停真机守护并写 sysfs，需另行授权，不属于离线测试。

## 模块源码

`module/v3/` 是交付源码（Go 守护 `xtcd`，票 #17，方案与用户决定见 docs/daemon-v3.md）：启动链、Go 包划分、state.txt 键清单、离线测试入口、构建与打包见 module/v3/CLAUDE.md。`module/v2/` 是冻结的 shell 回退版（一行不改；v2.0.14 仍是手机上的现役部署，直到 v3 真机验收完成），其分段与测试截取锚点见 module/v2/CLAUDE.md；`module/` 顶层是 v1.0 历史。

## 不变量

- 设备节点全部动态发现：cdev 和传感器按 type，充电 votable 用 glob `/dev/*/*/business-votable/curr_max`。编号与混淆目录名每次重启都会变，写死会静默失效（check.sh 第 1 项拦截）。
- 单位：CPU 频率 kHz，GPU 频率 Hz；thermal_zone/temp 为 m°C，电池 temp 与 CP tdie 为 0.1°C。
- 标定表以 `freq_table.conf`、`gpu_freq_table.conf` 为源。共享节点释放后可被其他控制方改写。
- 观察限流须读 force_active/force_val/effective，日志只是旁证。记录采样时间窗，区分请求值、最终策略和实测值。
- `scaling_min/max_freq` 读回的是全部 QoS 客户的聚合值：临时写入的恢复目标在整组写入前捕获；实验中止检查频率不低于采样频率。
- 测试调用 ctl.sh/xtcd（v2 为 run.sh）时显式设置 `XTC_DATA`；调用 ctl.sh 还要设置 `XTC_MODDIR` 指向测试副本：手机端 Eta 的 Debian 环境与手机共用 /proc，默认路径下 restart/alive 会找到并结束真实守护（Debian 里看不到模块目录，只杀不起）。
- 文档、脚本、提交信息用文字表达，项目内不使用 emoji（check.sh 第 6 项）。`docs/` 新文档须登记进 docs/README.md（第 5 项）。

## 两端开发：手机上的 Eta 与本机

本项目同时在两处开发，共用 GitHub origin 的 main：

- **手机端 Eta**（Android 系统级 Agent，github.com/Mangi-11/Eta）：有 Android root shell，另有 proot 里的 Debian 环境，工作目录 `/workspace`，本仓库克隆在 `/workspace/repos/xiaomi17-thermal-research`。用户在 Eta 里配置的共享文件夹出现在 `/workspace/mounts/<名称>`（每个子目录对应一个 Android 目录）；Android 侧不识别 `/workspace`。设备采集、原地部署、`test_module.sh` 与硬件实验都在 Eta 那一端执行。
- **本机（WSL，Claude Code）**：没有共享挂载和 adb，碰不到手机。这里做离线开发、测试、构建候选包和文档；需要上手机的步骤写成仓库脚本或候选 ZIP，并写明命令、副作用和读回项，交给用户或 Eta 执行。
- Eta 直接提交并推送 main，提交身份可能是 `eta <eta@local>`。开工前先 `git fetch` 核对 origin/main；与本地有分歧时先汇报，保留 Eta 一侧的提交。
- Eta 不会自动加载仓库里的说明文件，它使用的项目规则写在 AGENTS.md。改项目规则或不变量时，AGENTS.md 与本机入口（本文件及 `module/v3/CLAUDE.md`）同步更新；AGENTS.md 另带替代用户级规则与授权的条目（Eta 读不到用户级配置；如 commit/push 先经用户确认、开工核对 Git 状态），这类条目不在同步之列。
- 文档里的「获准记忆」指 Eta 在手机上的长期记忆（MEMORY.md），本机写不到。需要同步记忆时，在汇报里列出具体条目，由用户在 Eta 里更新。

## 设备事实

- 手机路径：模块 `/data/adb/modules/xiaomi17_charge_thermal`，配置 `/data/adb/xiaomi_charge_thermal/config.conf`，读状态 `sh <模块目录>/ctl.sh status`。
- 当前 KernelSU profile 下 Root 看到的 `/data/data` 不是用户 0 真实应用目录；应用数据从 `/data_mirror/data_ce/null/0/` 只读复制。
- 原始固件副本留设备工作区（如 `/data/local/tmp/eta/`），仓库只存摘要、哈希与复现工具。持续采集先查既有任务与新样本，避免重复启动。

## 执行与发布边界

- 清场须完整汇报后经用户明确确认。
- LMH 研究用只读证据或离线回放；硬件参数写入、施加负载、固件日志与 trace 观测分别说明并取得授权。
- 交付顺序：隔离验证 → 候选 ZIP（文件名带改动哈希）→ 用户刷入，或按用户要求原地部署（`scripts/deploy_inplace.sh`，不重启手机；步骤与失败回滚见 docs/release-flow.md「安装与回退」）。
- 用户要求线上构建或原子替换时，执行docs/release-flow.md的对应分支：CI成功及资产校验后部署；原子替换用已验证的整目录RENAME_EXCHANGE，不把逐文件覆盖称为原子操作。
- 真实 WebUI 改动需用户在模块页面验收；页面显示正确不等于保存链路通过。
- 升版本（`module/v3/module.prop`，versionCode 单调递增）、打 tag、发 Release 都在用户确认后进行。`scripts/release.sh` 的前置条件见 docs/release-flow.md「本地发布脚本的实际合同」；`--dry-run` 仍会 fetch 并写本地构建产物。
- 修改当下状态摘要时同步 README、docs/README.md 专题索引和获准记忆（见上文 Eta 一节），避免同一状态多处独立维护。
