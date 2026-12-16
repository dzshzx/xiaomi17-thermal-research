# 安装、验证与发布流程

各版的资产身份、部署记录与未验项见`data/releases/<版本>/README.md`。

## 发布门槛

1. 在工作区修复并完成适用的离线检查；修改WebUI后做真实模块页面验收。
2. 构建候选ZIP（见“候选包”），放手机Download，由用户刷入或按用户要求原地部署（见“安装与回退”）；既有配置保留。
3. 完成约定的设备验收，并由用户确认发布。
4. 候选所在的改动合入master后触发发版（见“发版”）；正式包以GitHub Release为分发源。

## 候选包

仓库里的`module/v3/module.prop`是开发占位值`version=v0.0.0-dev`、`versionCode=0`，本地构建都带这个版本：候选包文件名是`xiaomi17_charge_thermal_v0.0.0-dev_<标记>.zip`，装上后`ctl.sh version`与页面显示`v0.0.0-dev`。标记用`--suffix`带改动哈希：`go -C module/v3/daemon run ./cmd/release zip --suffix <标记>`。正式版本号只由发版工作流写进包里，显示`v0.0.0-dev`的就是候选或本地构建。交付与回归记录仍写SHA-256，不靠版本字样判断内容。

## 构建与验证

发布检查的清单只在`scripts/check.sh`；构建与打包命令见`module/v3/AGENTS.md`。仓内不新增 Python，仅保留`scripts/python-allowlist.txt`中的冻结脚本；单项检查与工具入口见 [scripts/README.md](../scripts/README.md)。载荷绑定ROM版本，ROM升级后先重新生成再发版。研究/测试脚本不直接改安装目录；候选或正式包的原地部署按“安装与回退”执行。

## 发版

- 触发（用户确认发布之后，在本机仓内）：`gh workflow run release.yml --ref master -f bump=patch`。它在master头提交上派发`release.yml`，运行结果在GitHub Actions的Release运行里看。构建与发布都在GitHub托管机（`ubuntu-latest`）上运行。默认不跑检查，要跑加`-f gate=true`。`bump`默认`patch`，可取`patch`、`minor`、`major`：minor（用户能感知的新能力）与major（含0.x→1.0）须维护者先确认；内部重构、目录搬迁、删兼容层不算破坏性，用patch。
- 预演：加`-f dry_run=true`，任意分支可跑（`--ref <分支>`）。它构建并核对版本（带`-f gate=true`时先跑完整检查），在运行摘要里打印将要发布的版本、源提交和两个发布文件的sha256，不打tag、不发布。
- 版本号：所有纯`vX.Y.Z` tag（三段数字，无前后缀）中最高的那个，按`bump`升一档。versionCode = major×1000 + minor×100 + patch，历次发布都合这个公式（v2.0.14为2014，v3.0.8为3008）；minor不超过9、patch不超过99，超出时工作流拒绝发版，须先改公式（`module/v3/daemon/cmd/release/version.go`）并保证新值仍大于已发的值。版本号与versionCode只写进包里的module.prop，不提交回仓库。
- 工作流（`.github/workflows/release.yml`）分两段。build在托管机（`ubuntu-latest`）上依次：正式发版只在master；算版本并查是否已发过版；检查（只在`gate=true`时）；构建xtcd并核对它出自本提交；带新版本打包（`release zip --version`写好包后重新读取包里module.prop的version与versionCode核对）；生成发布说明、`changelog.md` 与 `update.json`（供 KernelSU / Magisk 管理器检查更新）。dry_run到此结束。publish总在托管机上，只用build传来的包：复核`.sha256`后删掉同名的旧草稿、建含ZIP、`.sha256`、`update.json` 与 `changelog.md` 的草稿、经API在该提交打附注tag（tag已指向本提交就跳过，指向别的提交就失败）、把草稿转正并设为最新。跑检查时检查全过才打tag，所以检查结果不同只会让这次运行失败，不会废掉版本号。
- 已发过版：master头提交带着纯vX.Y.Z tag，且同名Release已发布（不是草稿），正式发版在算版本那一步就失败。头提交只有tag、没有已发布的Release时，是上次发版打了tag但没发完：沿用这个版本续跑（不按bump升档），跳过打tag，继续发布。
- 检查：发版默认不跑检查，合入前检查由`wt land`在本机跑过。要跑就加`-f gate=true`，build在构建前跑`scripts/check.sh`全部检查，失败就停、不打tag；运行摘要写明检查跑了还是按默认没跑。
- Release正文由`go -C module/v3/daemon run ./cmd/release notes --since <上一版tag> <tag>`生成：`source_commit`、上一版tag以来改到`module/v3/`的提交标题、安装包名与versionCode。逐版说明只在Release正文里，仓库不预写也不补写；要让用户看到的改动在提交标题里写清楚。CHANGELOG.md只留v3.0.8及更早的记录。
- 出错：任何一步失败的恢复办法都只有一条：修好后合入master，用同一条触发命令重跑，不用手工删tag、删草稿或补发。打tag之前失败不留tag；打tag之后失败，重跑时按上一条续跑。已发布的tag不移动、不删除、不复用；发错了向前修，发下一个patch。
- 推送`.github/workflows/`改动的token须带`workflow` scope，否则远端拒绝。

同一提交、同一版本在本机（WSL与手机上的Debian）与托管机上打出的ZIP逐字节相同（v3.0.6–v3.0.8核对过）：在tag提交上运行`bash scripts/build_daemon.sh`与`go -C module/v3/daemon run ./cmd/release zip --no-build --version X.Y.Z`可复现正式包。

## 部署正式包前的核对

下载Release ZIP与`.sha256`，核对下载哈希、Release正文的`source_commit`、ZIP文件表，以及与已验收候选的差异：正常只差module.prop（版本号）和xtcd里写进的提交号。正式包有未验收的运行逻辑差异时停止部署。

## 安装与回退

- 安装：KernelSU管理器选择用户确认的ZIP，按管理器提示重启。
- 原地部署（用户要求时由助手执行，不重启手机）：设备端运行`scripts/deploy_inplace.sh <zip> <sha256>`，步骤、备份位置与退出码以脚本头注释为准；退出码2时不要重启守护或手机，按输出的备份目录手动恢复。经手机Debian以root进Android一侧执行时，脚本用到的busybox在`/data/adb/ksu/bin`，先把它加进PATH。部署后读取核对state.txt与engine.log。改动脚本后跑`go -C tools test -count=1 ./internal/deploytest`。
- 候选的临时停用：`sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh enable 0`，之后读取状态及WTR/force/nolimit验证。
- 回滚：管理器刷入事先验证的包并重启；恢复前核对配置格式兼容性。
- 禁用模块或卸载后重启，撤销守护持有并回到内核默认；启用状态下重启会再次应用保留配置。
- uninstall.sh与TERM cleanup不同。退出路径的现有实测范围以验收台账为准，异常/强制终止不得当作已证明恢复。

## 整目录原子替换（用户明确要求时）

1. 确认模块目录不是挂载点/符号链接；新目录与旧目录位于同一文件系统，普通实验目录中已验证`renameat2(RENAME_EXCHANGE)`的非空目录交换与交换回退。在真实模块目录上执行过一次（v2.0.14），过程脚本与结果在 Git 历史 a5d880b:data/releases/v2.0.14/。
2. 在模块发现目录之外准备暂存目录，保留原权限、所有者和SELinux标签；完整解包已校验的线上ZIP，运行目录不保留customize.sh。逐文件核对内容、文件集合和元数据，配置保留在独立数据目录。
3. 记录并核对旧/新目录inode、完整哈希、配置哈希和boot_id。用一次RENAME_EXCHANGE交换模块与暂存目录；交换后旧目录保留为回退副本，模块路径不会经历逐文件混合或缺失窗口。
4. 核对两个目录的inode和文件树后，仅重启模块守护，验证正式版本、配置字节、进程、状态、载荷与降频点。无需重启手机。
5. 原子性只指目录命名切换，不涵盖后续进程重启或所有已经打开的文件句柄。调用结果不明时先按inode/哈希确定是否已经交换，禁止盲目重试。重启或运行验收失败时，按记录定位两个目录，再交换回旧版本并重启、核验。保留备份和失败证据。

普通`deploy_inplace.sh`是逐文件复制加回滚，不提供整目录原子替换；以上分支须按本机已验证环境单独执行并保存过程脚本与结果。

## 设备环境与常用路径

- **两端分工**：开发机（WSL）负责离线开发、测试与构建候选包；手机 Debian 负责采集、原地部署与硬件实验。
- **手机 Debian 与 Android 隔离**：Debian rootfs 位于 `/data/local/zeta/debian/rootfs`；Debian `/workspace` 与 Android `/data/local/tmp/eta` 为同一目录（Android 侧不识别 `/workspace`）。进 Android root 执行：`sudo nsenter -t 1 -m -r -w -- /system/bin/sh -c '<命令>'`。
- **测试防误杀**：手机 Debian 与 Android 共用 `/proc`，测试调用 `ctl.sh`/`xtcd` 必须显式设置 `XTC_DATA`，调用 `ctl.sh` 还须设置 `XTC_MODDIR` 指向测试副本（Debian 里看不到模块目录，默认路径会杀掉手机上运行的真实守护且无法拉起）。
- **常用设备路径**：
  - 模块目录：`/data/adb/modules/xiaomi17_charge_thermal`（查状态 `sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh status`）
  - 用户配置：`/data/adb/xiaomi_charge_thermal/config.conf`
  - 应用数据只读读取：Root 下 `/data/data` 非用户 0 真实目录，须从 `/data_mirror/data_ce/null/0/` 只读复制
  - 离线回放输入（勿删）：设备上的原始固件与样本副本在 `/data/local/tmp/eta/`、`/data/local/tmp/thermal_work/lmh-mechanism/firmware/`
- **交付与授权边界**：清场、写入硬件参数、施加负载、开启固件日志与 trace 观测须分别说明并获维护者授权；交付按「隔离验证 → 候选 ZIP（`--suffix` 带改动哈希）→ 维护者刷入或按要求原地部署（`scripts/deploy_inplace.sh`）」执行，WebUI 改动须在真机验收保存链路；更新当下状态摘要时同步更新 `README.md` 与 `docs/README.md`。
