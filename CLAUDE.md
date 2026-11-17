# CLAUDE.md

## 项目与权威入口

当前模块版本看最新的 GitHub Release（最高的 `vX.Y.Z` tag；仓库里 `module/v3/module.prop` 是开发占位值 `v0.0.0-dev`），系统版本与研究入口读 README，按 docs/README.md 定位主题。

- 模块行为与验收：docs/module.md、docs/safety-audit.md（候选验收与开放问题的唯一清单）。
- LMH 研究：docs/lmh-mechanism.md。发布步骤：docs/release-flow.md。
- 正式包与部署身份见 data/releases/<线上版本>/；当前 Git 与工作区状态操作前重新核对。
- 带「当前结论速览」的研究文档先读速览，再按需读证据章节；历史段带日期，不能当作当前行为。
- scripts/README.md 登记每个工具及其副作用（新工具先登记）；data/README.md 登记证据主题。

## 常用命令

门禁：`bash scripts/check.sh`，单项命令见 scripts/README.md。复杂度超线时拆函数，不接受任何豁免，上限见 `scripts/gatelib.sh`。

- 守护的离线用例都在 Go 测试里（`cd module/v3/daemon && go test ./...`，`-run <名称>` 选用例）；研究与 WebUI 工具（xtctool）及原地部署的用例在 `tools/` 的 Go 测试里（`cd tools && go test -count=1 ./...`）；Node 测试脚本没有单用例选择器，整文件运行只需数秒。仓里不再新增 Python，留下的只有 `scripts/python-allowlist.txt` 列出的冻结脚本。
- 构建与打包见 module/v3/CLAUDE.md；候选包的版本是占位的 `v0.0.0-dev`，用 `--suffix` 带改动哈希。
- 只改文档、源码未变时沿用对应发布的回归凭证。

## 模块源码

`module/v3/` 是交付源码（Go 守护 `xtcd`，票 #17，方案与用户决定见 docs/daemon-v3.md）：启动链、Go 包划分、state.txt 字段清单、离线测试入口、构建与打包见 module/v3/CLAUDE.md。

## 不变量

- 设备节点全部动态发现：cdev 和传感器按 type，充电 votable 用 glob `/dev/*/*/business-votable/curr_max`。编号与混淆目录名每次重启都会变，写死会静默失效（guard.sh 第 1 项拦截）。
- 单位：CPU 频率 kHz，GPU 频率 Hz；thermal_zone/temp 为 m°C，电池 temp 与 CP tdie 为 0.1°C。
- 标定表以 `freq_table.conf`、`gpu_freq_table.conf` 为源。共享节点释放后可被其他控制方改写（GPU 冷却设备在模块退出后可能数秒内就被 mi_thermald 改写），测试与验收只断言模块不再写回目标值，不断言释放后的具体值。
- 观察限流须读 force_active/force_val/effective，日志只是旁证。记录采样时间窗，区分请求值、最终策略和实测值。
- `scaling_min/max_freq` 读回的是全部 QoS 客户的聚合值：临时写入的恢复目标在整组写入前捕获；实验中止检查频率不低于采样频率。
- 测试调用 ctl.sh/xtcd 时显式设置 `XTC_DATA`；调用 ctl.sh 还要设置 `XTC_MODDIR` 指向测试副本：手机端 Eta 的 Debian 环境与手机共用 /proc，默认路径下 restart/alive 会找到并结束真实守护（Debian 里看不到模块目录，只杀不起）。
- `docs/` 新文档须登记进 docs/README.md。

## 两端开发：手机上的 Eta 与本机

本项目同时在两处开发，共用 GitHub origin 的 main：

- **手机端 Eta**（Android 系统级 Agent，github.com/Mangi-11/Eta）：有 Android root shell，另有 proot 里的 Debian 环境，工作目录 `/workspace`（与 Android 侧的 `/data/local/tmp/eta` 是同一目录的两个入口，清场时只算一次），本仓库克隆在 `/workspace/repos/xiaomi17-thermal-research`。用户在 Eta 里配置的共享文件夹出现在 `/workspace/mounts/<名称>`（每个子目录对应一个 Android 目录）；Android 侧不识别 `/workspace`。设备采集、原地部署与硬件实验都在 Eta 那一端执行。
- **本机（WSL，Claude Code）**：没有共享挂载。这里做离线开发、测试、构建候选包和文档；需要上手机的步骤默认写成仓库脚本或候选 ZIP，并写明命令、副作用和读回项，交给用户或 Eta 执行。用户要求本机直接操作时，经 tailnet 用 SSH 登录手机上的 Debian：`ssh xiaomi-17-debian`（不需要 Eta 配合，也不开 adb 的 TCP 端口）。模块目录、`ctl.sh`、`deploy_inplace.sh` 都在 Android 一侧，Debian 里看不到 `/data/adb`；登录后以 root 进 Android 一侧：`sudo nsenter -t 1 -m -r -w -- /system/bin/sh -c '<命令>'`；传文件、端口与开机脚本见 fleet-state `docs/runbooks/network/headscale-tailnet.md`「Tailnet Nodes (roster)」一节里 xiaomi-17-debian 的引用块，别名与授权的密钥见 `docs/runbooks/identity-and-access/ssh.md`。
- Eta 直接提交并推送 main，提交身份可能是 `eta <eta@local>`。开工前先 `git fetch` 核对 origin/main；与本地有分歧时先汇报，保留 Eta 一侧的提交。
- Eta 不会自动加载仓库里的说明文件；项目规则只写在本文件与 `module/v3/CLAUDE.md`。
- 文档里的「获准记忆」指 Eta 在手机上的长期记忆（MEMORY.md），本机写不到。需要同步记忆时，在汇报里列出具体条目，由用户在 Eta 里更新。

## 设备事实

- 手机路径：模块 `/data/adb/modules/xiaomi17_charge_thermal`，配置 `/data/adb/xiaomi_charge_thermal/config.conf`，读状态 `sh <模块目录>/ctl.sh status`。
- 当前 KernelSU profile 下 Root 看到的 `/data/data` 不是用户 0 真实应用目录；应用数据从 `/data_mirror/data_ce/null/0/` 只读复制。
- 原始固件副本留设备工作区（如 `/data/local/tmp/eta/`；LMH 回放用的在 `/data/local/tmp/thermal_work/lmh-mechanism/firmware/`），仓库只存摘要、哈希与复现工具；这些副本是离线回放的输入，不当作重复构建垃圾删除。持续采集先查既有任务与新样本，避免重复启动。

## 执行与发布边界

- 清场须完整汇报后经用户明确确认。
- LMH 研究用只读证据或离线回放；硬件参数写入、施加负载、固件日志与 trace 观测分别说明并取得授权。
- 交付顺序：隔离验证 → 候选 ZIP（文件名带改动哈希）→ 用户刷入，或按用户要求原地部署（`scripts/deploy_inplace.sh`，不重启手机；步骤与失败回滚见 docs/release-flow.md「安装与回退」）。
- 用户要求整目录原子替换时，按 docs/release-flow.md 的对应一节执行。
- 真实 WebUI 改动需用户在模块页面验收；页面显示正确不等于保存链路通过。
- 发版在用户确认后进行，唯一入口：`gh workflow run release.yml --ref main -f bump=patch`（`-f dry_run=true` 只试跑，不打 tag、不发布；门禁默认跑本机 runner，先用 `gh api repos/dzshzx/xiaomi17-thermal-research/actions/runners` 看它是否 online，不在线才加 `-f hosted_gate=true`）。版本号与 versionCode 由工作流按 tag 算出、只写进包里，不手改；minor、major 须维护者先确认。门禁、版本公式与出错后怎么办见 docs/release-flow.md「发版」。
- 修改当下状态摘要时同步 README、docs/README.md 专题索引和获准记忆（见上文 Eta 一节）。
