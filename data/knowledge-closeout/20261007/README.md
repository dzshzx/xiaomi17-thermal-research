# 2026-10-07知识收尾凭证

> 本目录只留本页（2026-10-05、2026-10-06 两期另留被 docs/safety-audit.md 引用的 `deployment.json`）；下文提到的其余凭证、清单与一次性脚本已从仓库删除，要看原件用 `git log --diff-filter=D --name-only -- data/knowledge-closeout` 找到删除提交，从它的父提交取回。

核对日期：2026-10-07（Asia/Shanghai，UTC+08:00）。本页记录10-07研究归档后的Git、正式包、安装文件、现场状态、文档、规则、记忆及工作区对应关系。模块合同与验收仍分别由[实现说明](../../../docs/module-v2.md)和[验收台账](../../../docs/safety-audit.md)维护。

## 当前对应关系

- 收尾起点远端/本地main为`be6460870c4a0d3760b42276e5f8ee434683d14d`，工作区干净；本次知识同步另行提交，提交身份以Git记录为准。
- 正式分发不变：v2.0.8/2008，tag `v2.0.8`指向`1538b60`，远端无新标签。
- 安装目录11个运行文件与`module/v2/`对应文件逐字节一致；`customize.sh`为安装阶段文件。
- 现场配置为用户2026-10-07 00:37经WebUI保存的版本，SHA-256 `d5254dd44d3905685a9ab5bfbca3c1153436de9400bfa7b2731b96b0f24820a2`；与10-06凭证中的配置哈希不同，属用户操作。
- 守护ARMED；四项连续观察PID 22808、30114、7658、18792存活且有新样本。
- 10-07实验写入均已恢复：dynamic_tj与cpu-hw-trip-0/1为95000，gpuss trip2为95000，policy6 min为883200；本项目kprobe与trace实例已移除，全局tracing为0。`/data/vendor/thermal/config/`为空。
- mi_thermald在02:22按用户同意的测试重启一次，当前PID 30203运行中。

## 凭证文件

| 文件 | 内容与范围 |
|---|---|
| `runtime-final.txt` | 安装文件哈希、现场配置哈希、状态、监控、trace/kprobe、温度阈值、policy上下限与mi_thermald的最终只读快照 |
| `fact-matrix.json` | 六个事实面状态、本次同步的主题、权威来源与pending/out-of-scope |
| `checks.json` | 文档/脚本门禁与离线回归结果 |
| `cleanup-preview.json` | 当时的会话残留只读清单；2026-10-07 20:53用户授权后已执行，结果见`20261007-v2.0.10/cleanup-result.json` |
| `receipt.json` | 最终知识状态与保留现场的凭证 |

设备端快照另存`/data/local/tmp/eta/knowledge-closeout-20261007/`。

## 开放项

- 模块化CPU trip保持（统一105000、退避重写、独立Tj保险）尚无候选，未部署。
- Joyose默认前台场景与MSM 4185600请求的对应尚未同时观察。
- 第三方模块定制温控v6.2各模式的具体改动值未取得（未执行其程序）。
- 游戏/4K/充电场景、长时间运行下的trip覆写行为未测。
- 既有验收开放项（真实保险丝/re-arm、台账运行中失效、强制限流退出、WebUI完整编辑）不变，以验收台账为准。
