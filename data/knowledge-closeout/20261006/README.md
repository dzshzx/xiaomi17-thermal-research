# 2026-10-06知识收尾凭证

> 本目录只留本页（2026-10-05、2026-10-06 两期另留被 docs/safety-audit.md 引用的 `deployment.json`）；下文提到的其余凭证、清单与一次性脚本已从仓库删除，要看原件用 `git log --diff-filter=D --name-only -- data/knowledge-closeout` 找到删除提交，从它的父提交取回。

核对日期：2026-10-06（Asia/Shanghai，UTC+08:00）。本页记录Git、正式包、安装文件、文档、规则、记忆及工作区的当前对应关系。模块合同与验收仍分别由[实现说明](../../../docs/module-v2.md)和[验收台账](../../../docs/safety-audit.md)维护。

## 当前对应关系

- 收尾起点远端/本地main为`5f8efd7b0cdfee4c49a7fdeb2a786671a1fa614a`；生命周期工程、表述审查与知识同步由本次授权归档提交收录，最终提交身份以Git记录为准。
- 正式分发：v2.0.8/2008，latest非draft/prerelease；tag提交1538b60，已发布CI 37341376324成功。
- 重新下载ZIP与本地32199字节/12文件正式包一致，12源码及11安装运行文件逐字节一致；customize.sh按安装阶段单列。
- 守护ARMED；四项持续监控存活并有新样本。旧一小时采集已结束；全局trace保持0。
- 充电新许可及影子表生命周期均处于隔离模型/指令回放阶段，实际内核适配和真实CP读回保持pending。

## 凭证文件

| 文件 | 内容与范围 |
|---|---|
| deployment.json | 重新下载资产/本地ZIP/源码/安装文件身份、现场配置与状态快照；此次未重放真实WebUI |
| git-release.json | 当前远端main/tag、latest元数据、已发布CI及开放PR只读核对 |
| fact-matrix.json | 六个事实面及各主题权威来源、修订与pending/out-of-scope |
| governance.json、inventory.txt | 规则链、目标路径、CI同源、ignore、记忆控制面及机械盘点 |
| prose-review.json | 前一轮全仓表述审查的范围、保全与验证结果 |
| document-sync.json、scope-diff.json | 本次文档同步、既有未提交产物保全及源码/原始证据哈希核对 |
| regression.txt、checks.json | 文档/脚本门禁、离线模型与固定指令回放结果；不构成硬件验收 |
| runtime-final.txt | 手机守护、四项监控PID/新样本与trace的最终只读快照 |
| cleanup-preview.json | 授权前8个辅助脚本104669字节的只读预览，作为阶段记录保留 |
| post-cleanup-regression.txt、post-cleanup-runtime.txt | 授权清理后回归与运行态复核，现役文件及四项监控保持 |
| cleanup-authorization.json、cleanup-result.json、cleanup-execution.txt | 完整汇报后用户确认、8文件哈希前检/删除/不存在核验，固定研究输入100个哈希保持 |
| receipt.json | 最终知识状态与保留现场的凭证，记录已验证和仍开放的范围 |

完整本轮盘点、重新下载的资产和回归中间输出保留设备`/data/local/tmp/eta/knowledge-closeout-20261006-174034/`。表述审查轨迹保留`/data/local/tmp/eta/repository-surface-audit/`；固定固件、KO、DTB与许可/生命周期原始输出继续用于复现。

## 开放项与清理边界

正式/现场配置的CPU单位与保险丝注释仍有漂移：实际CPU值按kHz、CP die分支仅撤充电。正确语义已进入验收台账，注释修订留待下一候选；现场文件维持原字节。

真实保险丝/re-arm、运行中台账失效、强制限流中退出、WebUI完整编辑及新内核接入仍按验收台账推进。本次知识收尾不启动新的部署、发布或硬件实验。

用户在完整汇报后授权清场及提交推送。仅删除已列清单的8个辅助脚本104669字节，执行前逐文件核对哈希，执行后核对不存在；100个固定研究输入哈希保持。原始输入、持续采集、生命周期工程、表述审查轨迹及本收尾凭证继续保留，监控任务保持运行。
