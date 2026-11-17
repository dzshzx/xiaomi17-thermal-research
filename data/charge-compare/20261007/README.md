# 充电功率对比：原厂兜底与模块接管（2026-10-07）

结论见 [charging-thermal.md](../../../docs/charging-thermal.md) 第 4 节。两轮均为只读记录（`scripts/charge_only_observe.sh`，1 秒采样），不施加负载；功率为电池端 |ibat|×vbat。`summary.json` 由 `scripts/frozen/charge_band_summary.py` 生成，只计 status=Charging 的样本，按电池温度 1°C 档与亮/熄屏分组。

## 两轮条件

| 轮次 | 时间 | 条件 |
|---|---|---|
| `charge-only/` | 16:12–16:31 | 第三方定制温控 v6.2 danger 模式在场，本模块未安装（wired_thermal_remove=0）；电池 43.3°C 起内核 thermal 客户在 curr_max 台账投票 4928mA |
| `charge-tjlayer/` | 17:59–18:12 | 本模块接管（wtr=1，台账强制限流按曲线），dynamic_tj=105000；曲线 `400:18400 430:15000 440:12000 450:10000 460:9000 470:8000`；内核 thermal 投票为 500mA 但不是生效值 |

两轮的温控配置、环境温度与屏幕使用不同，不是严格 A/B；实际 SOC 分别为 48–63% 与 49–69%，电池最高 46.3°C、45.2°C，都没到 48°C 快充门控。

## 文件

各轮目录：`samples.csv`（逐秒样本）、`static.txt`（起始静态信息）、`votables.log`（每 10 秒全部台账生效行与变化）、`dmesg_tail.txt`、`heartbeat.txt`。MCA 环形日志（1.1MB/0.57MB）未入库，设备原始文件 SHA-256 见 `device-artifacts.sha256`。
