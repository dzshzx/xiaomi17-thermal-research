# 2026-10-07 v2.0.10发布后知识收尾凭证

> 本目录只留本页（2026-10-05、2026-10-06 两期另留被 docs/safety-audit.md 引用的 `deployment.json`）；下文提到的其余凭证、清单与一次性脚本已从仓库删除，要看原件用 `git log --diff-filter=D --name-only -- data/knowledge-closeout` 找到删除提交，从它的父提交取回。

核对时间：2026-10-07 20:40–20:50（Asia/Shanghai，UTC+08:00）。本页记录v2.0.10发布部署后的Git、正式包、手机安装文件、现场状态、文档、规则、记忆与工作区对应关系。模块合同与验收分别由[实现说明](../../../docs/module-v2.md)和[验收台账](../../../docs/safety-audit.md)维护。

## 当前对应关系

- 本地main、远端main与tag `v2.0.10`均指向`b2133fb816060c4dc22d295e31b4f1965c320df8`；v2.0.9→`846e63d`，v2.0.8→`1538b60`。
- GitHub latest为v2.0.10（非draft），CI 37621249828成功；资产`xiaomi17_charge_thermal_v2.0.10.zip` 950285字节、224文件，SHA-256 `1323b95a9a65e6d693c2ef465a4ac9032c469f51d93272d3d889a4c5c84b2c87`，重新下载与本地构建一致。
- 手机模块目录v2.0.10/2010，223个文件与下载资产逐字节一致（customize.sh按设计不存在）；仓库`module/v2/`除两个manifest.json（打包时转为manifest.txt）外221个文件逐字节一致。
- 守护ARMED；配置层active/nogpu，`/data/vendor/thermal/config`105个文件，mi_thermald解密配置无MONITOR-GPU与dynamic_ttj；dynamic_tj与17个降频点均为105000，trip_bad=0。
- 现场配置为用户20:08经WebUI保存的版本，SHA-256 `4990bb4353880f6c44ad55de5b22eb41b65c73b044d79ac3c9145d4a139b1cae`；20:24的保险丝测试临时改值后已逐字节恢复。
- 上午收尾时的四项连续监控已随16:35手机重启结束，当前没有长期采集任务；`kprobe_events`中只有MIUI自带的miuibpf探针，本项目探针为0，tracing_on=0。

## 本次同步

| 面 | 状态 | 内容 |
|---|---|---|
| 代码 | verified-current | main=tag=b2133fb；门禁见`checks.json` |
| 正式包 | verified-current | Release资产与本地构建、手机安装一致 |
| 运行态 | verified-current | `runtime-final.txt` |
| 文档 | changed-and-verified | README、MANIFEST、docs/README、release-flow、safety-audit、module-v2、module-runtime-observation、scripts/README、data/README中把v2.0.8当现役、指向旧凭证、“不应直接覆盖安装目录”、CI测试清单、曲线迟滞、监控仍在运行等过期说法改为现状 |
| 规则 | changed-and-verified | AGENTS.md：凭证指针、原地部署步骤、载荷与ROM绑定、WebUI唯一源与白话测试、交付检查加test_tj_layer.py |
| 记忆 | changed-and-verified | 执行纪律（原地部署偏好、讲人话）、v2.0.8基线降为历史、现役v2.0.10节、测试计数、收尾指针、Eclipse/Scene已入库、CPU 105°C已实现 |
| 工作区 | changed-and-verified | 用户授权后按`cleanup-preview.json`与上午预览清场，结果见`cleanup-result.json` |

## 凭证文件

| 文件 | 内容 |
|---|---|
| `runtime-final.txt` | 手机端最终只读快照：版本、安装文件数与树哈希、配置哈希、state.txt、降频点、mi_thermald与配置层、trace状态、守护日志尾部 |
| `fact-matrix.json` | 各事实面状态、同步主题与权威来源、pending与out-of-scope |
| `checks.json` | check.sh、test_safety、test_tj_layer、test_webui_units结果与Git读回 |
| `cleanup-preview.json` | 清场前的会话残留清单（含路径、大小、SHA-256、理由）与保留项 |
| `cleanup-result.json` | 授权后的实际删除、跳过与清场后复核 |
| `receipt.json` | 最终知识状态凭证 |

设备端快照另存`/data/local/tmp/eta/knowledge-closeout-20261007-v2.0.10/`。

## 待决与开放项

- 用户于20:53授权：提交本次同步、把`deploy_inplace.sh`收入`scripts/`、用可交互模拟页生成器替换`webui_mock_test.py`、执行本页与上午凭证的清场。清场结果见`cleanup-result.json`。
- 模块开放项以验收台账为准：直写失败退避真机、自然高温保险丝、-13在固件内的拒绝条件、内核thermal投票500mA、Scene写1095095的位置、CPU/GPU曲线迟滞、拔线后state中ch_mode仍为limit。
