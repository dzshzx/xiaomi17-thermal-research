# 安装、验证与发布流程

各版的资产身份、部署记录与未验项见`data/releases/<版本>/README.md`。

## 发布门槛

1. 在工作区修复并完成适用的离线检查；修改WebUI后做真实模块页面验收。
2. 构建候选ZIP（见“候选包”），放手机Download，由用户刷入或按用户要求原地部署（见“安装与回退”）；既有配置保留。
3. 完成约定的设备验收，并由用户确认发布。
4. 候选所在的改动合入master后触发发版（见“发版”）；正式包以GitHub Release为分发源。

## 候选包

候选包用`go -C module/v3/daemon run ./cmd/release zip --suffix <改动哈希>`构建。正式版本号只由发版工作流写进包里，显示`v0.0.0-dev`的就是候选或本地构建。交付与回归记录仍写SHA-256，不靠版本字样判断内容。

## 构建与验证

发布检查的清单只在`scripts/check.sh`；构建与打包命令见`module/v3/AGENTS.md`。载荷绑定ROM版本，ROM升级后先重新生成再发版。研究/测试脚本不直接改安装目录；候选或正式包的原地部署按“安装与回退”执行。

## 发版

- 触发（用户确认发布之后，在本机）：`~/workspace/fleet-state/tools/rollout/rollout release xiaomi17-thermal-research [--bump patch|minor|major] [--dry-run] [--gate]`，选项与runner选择见fleet-state的`tools/rollout/README.md`。minor（用户能感知的新能力）与major（含0.x→1.0）须维护者先确认；内部重构、目录搬迁、删兼容层不算破坏性，用patch。
- 预演：加`--dry-run`（行为见`release.yml`头注释）。master以外的分支上rollout做不了，直接派发：`gh workflow run release.yml --ref <分支> -f dry_run=true`。
- Release正文由`release notes`按上一版tag以来改到`module/v3/`的提交标题生成；逐版说明只在Release正文里，仓库不预写也不补写，要让用户看到的改动在提交标题里写清楚。
- 出错：修好后合入master，用同一条触发命令重跑，不手工删tag、删草稿或补发。已发布的tag不移动、不删除、不复用；发错了向前修，发下一个patch。
- 推送`.github/workflows/`改动的token须带`workflow` scope，否则远端拒绝。

同一提交、同一版本在本机（WSL与手机上的Debian）与托管机上打出的ZIP逐字节相同（v3.0.6–v3.0.8核对过）：在tag提交上运行`bash scripts/build_daemon.sh`与`go -C module/v3/daemon run ./cmd/release zip --no-build --version X.Y.Z`可复现正式包。

## 部署正式包前的核对

下载Release ZIP与`.sha256`，核对下载哈希、Release正文的`source_commit`、ZIP文件表，以及与已验收候选的差异：正常只差module.prop（版本号）和xtcd里写进的提交号。正式包有未验收的运行逻辑差异时停止部署。

## 安装与回退

- 安装：KernelSU管理器选择用户确认的ZIP，按管理器提示重启。
- 原地部署（用户要求时由助手执行，不重启手机）：设备端运行`scripts/deploy_inplace.sh <zip> <sha256>`，步骤、备份位置、退出码与部署后核对以脚本头注释为准。经手机Debian以root进Android一侧执行时，脚本用到的busybox在`/data/adb/ksu/bin`，先把它加进PATH。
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
