# WebUI 逻辑重写 + 充电段配置层候选 v2.0.13（2026-10-08）

候选 `xiaomi17_charge_thermal_v2.0.13_cand-chg-ed64066.zip`（SHA256 `810bc02529823e91f0bd3254c1c3cc2c1c90ea09b17b9ca7fa0028c931daf8c0`，436 文件），v2 shell 守护，未部署。变更清单见 CHANGELOG v2.0.13。

| 文件 | 内容 |
|---|---|
| `test_safety-ctl.log` | v2 `ctl.sh` 的 apply/defaults/snapshot 离线用例输出 |
| `test_webui_units.log` | WebUI 单元测试输出 |
| `device-snapshot-v2.0.12-daemon.txt` | 候选 `ctl.sh snapshot` 对当时现役 v2.0.12 守护的只读输出（无 conf_sha 与充电测量键） |
| `device-defaults.txt` | 当时的 27 键默认配置导出 |

同轮在手机 `/system/bin/sh -c` 执行页面拼出的 apply 命令：正常值写入成功，带 `;id` 的值被拒。载荷生成时 nochg 删除的 148 段为 71 个 MONITOR-BAT、71 个 SIC-BAT、6 个 DEMO-BAT。
