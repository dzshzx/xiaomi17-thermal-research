# WebUI 逻辑重写 + 充电段配置层候选 v2.0.13（2026-10-08）

候选 `xiaomi17_charge_thermal_v2.0.13_cand-chg-ed64066.zip`，基于 ed64066 工作区，SHA256 `810bc02529823e91f0bd3254c1c3cc2c1c90ea09b17b9ca7fa0028c931daf8c0`，436 文件（四套载荷各 105+manifest）。未部署、未提交。设计与合同见 docs/module-v2.md 第 3b 节与 docs/module-v2-webui.md，变更清单见 CHANGELOG v2.0.13。

同日较早的纯 WebUI 候选 `cand-webui-ed64066`（c1347209…）已被本候选取代并删除。

## 内容

1. WebUI：snapshot/apply/defaults 合同；充电卡片三行；五个动作词；保存文案三种。
2. `CHG_STOCK_OFF`（默认 1）：配置层去掉 mi_thermald 按机身温度压充电的 MONITOR-BAT 与 SIC-BAT 段。
3. `FUSE_CPU_KEEP`（默认 1）：电池保险丝只交还充电。

## 离线验证

| 项 | 结果 |
|---|---|
| scripts/check.sh | 通过，0 警告 |
| scripts/test_safety.py | 106 PASS（apply/defaults/snapshot 7 项，FUSE_CPU_KEEP 与载荷集选择 4 项） |
| 导出脚本在手机 /system/bin/sh（mksh）与 busybox ash | failures=0 / failures=0 |
| scripts/test_tj_layer.py | 94 PASS（四套载荷切换、撤下、模块消失后撤下、清单缺失跳过） |
| scripts/test_deploy_inplace.py | 11 PASS（stale 清理扩到四个载荷目录） |
| scripts/test_webui_units.js | ALL PASS（含充电段状态、FUSE_CPU_KEEP 两种文案） |
| 载荷生成 | dyntj_strip_candidate.py 四种组合：base/nogpu 与 v2.0.12 载荷逐字节一致；nochg/nogpu-nochg 删 148 段（71 MONITOR-BAT、71 SIC-BAT、6 DEMO-BAT），102 无线段保留，105 文件编解码回环通过 |
| 手机 /system/bin/sh -c 执行页面拼出的 apply 命令 | 写入成功；带 `;id` 的值被拒 |
| 离屏浏览器 + webui_mock_test.py | charge/bypass/live/stale/trip/dead 场景；保存发出 `apply 'CHARGE_CURVE=…' 'CHARGE_HYST=15'`；applyfail 原样显示拒绝原因；lag 显示「已保存，等待守护读取」；CHG_STOCK_OFF 开关往返发出 `apply 'CHG_STOCK_OFF=0'`/`=1`；trip 场景按 FUSE_CPU_KEEP=1 显示「CPU/GPU 上限保留」 |

## 设备采集

`device-snapshot-v2.0.12-daemon.txt`：候选 `ctl.sh snapshot` 对现役 v2.0.12 守护的只读输出（无 conf_sha 与充电测量键，页面按旧守护处理）。`device-defaults.txt`：旧 27 键版本；现为 29 键。

## 机制证据（同日）

`data/cap-observe` 待入库：/data/local/tmp/thermal_work/cap-observe-20261008-1430（每秒采样 40 分钟 + ftrace + freq_qos kprobe），SHA 见同目录 .sha256。SIC-BAT 表与决策日志摘录见 docs/module-v2.md 3b 节。

## 未验证（真机）

- KernelSU 桥接下 apply 单引号参数、conf_sha 时序、充电三行读数。
- nogpu-nochg 载荷接管后：mi_thermald 不再写 wired_ctrl_limit / wired_chg_curr，机身 46°C 以上快充是否维持；保险丝触发时载荷换回与 10 秒重载。
- FUSE_CPU_KEEP=1 真机跳闸路径。
