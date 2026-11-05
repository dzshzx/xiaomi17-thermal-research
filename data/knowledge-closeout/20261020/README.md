# 2026-10-20 知识收尾与工作区清场预览

> 本目录只留本页（2026-10-05、2026-10-06 两期另留被 docs/safety-audit.md 引用的 `deployment.json`）；下文提到的其余凭证、清单与一次性脚本已从仓库删除，要看原件用 `git log --diff-filter=D --name-only -- data/knowledge-closeout` 找到删除提交，从它的父提交取回。

日期：2026-10-20，Asia/Shanghai。用户要求“整理项目目录和Git”。范围：本仓库的Git状态、未集成研究、当天现场复核结论与相关文档/规则，以及Eta工作区（`/workspace`，即设备`/data/local/tmp/eta`）顶层残留的只读预览。不改模块执行源码、运行配置或设备状态。

## 当前状态

- 进入时本地main落后origin/main 4个提交（电脑端2026-10-17至10-19的规则瘦身、`module/v2/CLAUDE.md`与归档脚本锁定），无本地提交，与本地未提交改动无文件重叠。已`git merge --ff-only`快进到`d68c0e89956e7ce4573c6366387bff4427a3ac59`，保留对方提交，未改写历史。
- 15:09用户在完整汇报后确认：提交推送；删除工作区一、二、三级，以及模块备份、正式包和候选包。原话与范围映射见`approval.json`。两组提交`fc15d2a`（charge-soc）与`43ba5cc`（其余）已推送；清场在推送之后执行，结果见`cleanup-result.json`和下文“清场结果”。

## 事实面矩阵

| 事实面 | 状态 | 结果与边界 |
|---|---|---|
| 代码 | verified-current | 设备11个运行文件与仓库`module/v2`哈希一致，run.sh `f6562e70…`；本轮未改执行源码 |
| 运行态 | verified-current | v2.0.14/2014，PID5159（10-17开机后），ARMED、active/nogpu-nochg、dynamic_tj与17个降频点105000、trip_bad0；配置SHA 12:56读回为`51151da6…`（10-19修改）；14:14配置又经两次保存重载，现为`d932f66a…`（RUNTIME_CURVE改为440/480/520三档均3628800/4608000，RUNTIME_WITHDRAW=0即不交还原厂；同一版另有TJ_GUARD=110000、FUSE_TEMP=485、CHARGE_HYST=20，2026-10-21从根README运行态移入），本轮未写配置。系统OS4.0.4.0，`/odm/etc`温控文件未变 |
| 文档 | changed-and-verified | README运行态/ROM/待验收、safety-audit速览与第10项、daemon-overhead复核节、module-v2的台账与ROM绑定、NekoBox现状、三处索引与MANIFEST |
| 规则 | changed-and-verified | AGENTS.md与module/v2/CLAUDE.md同步补一句：生成工具固定mi_thermald ELF哈希，OTA后须先重新审查编解码，不能只改固定值；根CLAUDE.md无此行，未改 |
| 记忆 | changed-and-verified | Eta长期记忆更新现役ROM、配置、收尾入口，并更正“debugfs由scene-daemon挂载”为挂载方未确认 |
| 工作区 | changed-and-verified | 按用户确认删除111个目标（1889个文件，约114.5MiB），保留目录的哈希清单复核无意外缺失，见`cleanup-result.json` |

## 本轮修订

1. 新增`data/field-review/20261020/`：当天功耗与模块现场复核的摘要、脚本与脚本输出；个人数据（batterystats、logcat、应用数据库、按应用功耗）只留设备原始目录。
2. `docs/safety-audit.md`新增第10项（充电台账、子进程开销、保险丝轮次阻塞、曲线回差、WTR重复写、生成工具身份），第1项更新自然高温保险丝已有两次记录。
3. `docs/module-v2.md`：votable未就绪时日志的实际行为（“limit failed”每轮记录）与10-20台账缺失现场；ROM绑定改为只比对`/odm/etc`哈希，并说明生成工具的ELF固定值。
4. `docs/nekobox-wakelock.md`与对应data README：10-20复查选项已关闭、锁已消失；10-12结论改为当时语态，“白名单设置”改为“选定设置键”。data README改动后同步了SHA256SUMS。
5. 纳入两个此前未跟踪的研究目录：`data/nekobox-wakelock/20261012/`+`docs/nekobox-wakelock.md`（10-12只读诊断）与`data/charge-soc/20261010/`（高电量收流，25项SHA256全部复核通过，内容未改）。
6. README、docs/README、data/README、MANIFEST指向本凭证与新目录。

## 检查

`bash scripts/check.sh` 9项全部通过，输出见`check.log`。执行源码未改，沿用v2.0.14发布回归凭证，未重跑会接触设备节点的测试。

## 工作区清场预览

`cleanup-preview.json`由`residue_preview.py`（逐文件SHA与仓库HEAD已跟踪文件比对）和`classify_preview.py`（按理由分级，并核对仓库中是否有设备路径引用）生成：

| 级别 | 项数 | 分配空间 | 内容 |
|---|---:|---:|---|
| 一级（建议删） | 15 | 约35.6MiB | 与仓库已跟踪文件逐字节相同且仓库无设备路径引用的5个脚本；与charge-soc证据相同的2个脚本（该目录入库后成立）；7个可重新导出的手机shell测试导出包（结果.out保留）；`__pycache__` |
| 二级（可删，需逐项同意） | 42 | 约28.2MiB | 10-06至10-08一次性补丁/归档/收尾脚本、仓库scripts的旧草稿、被正式文档取代的Markdown草稿、同日较早一次功耗采集（含Scene数据库副本） |
| 三级（默认保留） | 43 | 约30.0MiB | 10-03早期侦察输出（来源未记录）、刻意留在设备的观察脚本、零字节时间参照文件、旧版ZIP副本 |
| 保留 | 43 | 约428.3MiB | 原始证据目录、模块备份与原子回退相关目录、正式/候选包、被仓库引用的路径 |

`/workspace/mounts`、`/workspace/repos`和本凭证工作目录不在预览内。`/data/local/tmp/thermal_work`、`/sdcard/Download`与固件副本属于原始证据，不在本次清场范围。

## 清场结果

15:16执行（`execute_cleanup.py`，先预检、后删除）。预检逐项核对预览时的文件数与最新修改时间，并确认一级里“与仓库相同”的7个脚本仍与已跟踪文件逐字节一致（两个charge-soc脚本在`fc15d2a`推送后才删）。

| 类别 | 目标 | 文件 | 分配空间 |
|---|---:|---:|---:|
| 一级 | 15 | 16 | 35.6MiB |
| 二级 | 42 | 55 | 28.2MiB |
| 三级 | 43 | 43 | 30.0MiB |
| 模块备份（6个module-backup目录） | 6 | 1763 | 10.5MiB |
| 候选包（`cand/`4个ZIP、daemon-overhead-20261012-1218内的overhead-f6562e70候选ZIP） | 2 | 5 | 6.9MiB |
| 正式包（`release/`、release-v2014-20261012-1350的`online/`、knowledge-closeout-20261006-174034的`release-download/`） | 3 | 7 | 3.4MiB |

- 删除前用`gh release view`核对：v2.0.8、v2.0.11、v2.0.12、v2.0.13、v2.0.14的ZIP与.sha256仍在GitHub Release，大小与本地副本一致。候选ZIP在GitHub上没有副本（Download里另有overhead-f6562e70与v2.0.7 audit-test候选ZIP，不在本次范围，未动）。
- 三个保留的证据目录只移除了其中的包文件，其余证据不动；各自新增`CLEANUP-20261020.txt`说明移除项及其SHA256，所以它们的SHA256SUMS会对这几项报缺失。
- 删后用`verify_kept.py`对全部保留目录的哈希清单复核：新增缺失只有上述包文件，无内容不一致。另有几个目录在清场前就有缺失项（清单写的是Android绝对路径或引用其他目录），与本次无关。
- 已删的三级观察脚本中，`charge_gate_observe.sh`在`data/charge-gate/20261006/`的README和notes里有设备路径引用；该脚本的SHA256记录在`cleanup-result.json`。
- 工作区顶层由146项变为38项（含mounts、repos和本收尾工作目录）。模块运行态复查：v2.0.14、PID5159、run.sh `f6562e70…`、layer active、dyntj 105000、trip_bad 0。

## 补充清场（2026-10-20晚）

用户重发授权原话（“推送，工作区1 2 3级删除 模块备份、正式包、候选包也删除”）并要求优化模块消耗。据此补删上次预览遗漏的两处，删除前记录了哈希：

- `/data/adb/xtc-previous-v2014-20261012-1400`：原子部署回退树，436个文件、2.5MiB。核对时其run.sh与现役同为`f6562e70…`，与现役只差module.prop（标为v2.0.13）。按“模块备份”删除，逐文件SHA256见`xtc-previous-manifest.sha256`。
- 仓库`module/release/`（已忽略的构建输出）中32个旧ZIP与.sha256，约19MiB：v2.0.8–v2.0.13正式包及各轮候选包。正式包v2.0.8–v2.0.14在GitHub Release均有资产；候选包没有远端副本。清单见`release-dir-deleted.sha256`。

第一次清场后的汇报说“本地已没有模块备份或包副本”，当时并不成立（遗漏了以上两处），以本节为准。现在本地回退只能从GitHub Release下载；`module/release/`只剩第二轮开销候选`overhead2-633cb7cf`。

## Pending / Out-of-scope / Warning

- **pending**：safety-audit第10项其余工程项；熄屏挂起对照。
- **out-of-scope**：模块代码修改与候选构建、Termius等应用设置、`thermal_work`与Download的整理（Download里还有v2.0.7–v2.0.14模块ZIP及候选ZIP）、深层LMH/充电研究复审。
- **warning**：debugfs挂载方未确认，只能确认台账在本次开机前50.5小时缺失；fork统计来自单个30秒窗口；电量计分摊与Scene积分口径不同，不能互相直接相减。
