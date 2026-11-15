# 2026-10-07 定制温控v6.2安装后实测：danger模式、Scene共存与真实负载

时间为Asia/Shanghai（UTC+08:00），采集于11:53–15:48。结论见[社区研究对照](../../../docs/community-research.md)“S11：定制温控v6.2”与[scene-coexistence.md](../../../docs/scene-coexistence.md)“定制温控danger与Scene HP/EP共存”。

## 条件

- 用户已安装定制温控v6.2（与[静态分析](../../community-research/20261007-peer-module/README.md)同一ZIP，SHA-256 `c50bc533…6747`），模式danger，`thermal_lock=1`；`/data/vendor/thermal/config`的98个文件与模块`pudding/danger`逐字节一致并全部`chattr +i`。本项目模块当时不在`/data/adb/modules`，只留配置目录。
- 全程未接USB。全部采集只读：负载步不使用FIXF/DYNTJ/HWTRIP，未写任何sysfs或配置。“卓越性能”、Scene模板切换均由用户在Scene内操作（15:09开启、15:11关闭，之后状态未恢复）。
- mi_thermald在11:31启动后PID一直为3981，未重启。
- 读法：danger下cpu-hw-trip-0/1温度回读105000，而`trip_point_0_temp`缓存仍为95000；nsphmx-1..3的trip值来自会话内只读输出转录，未单独存档。
- 各轮电池温度不同（e轮31–33°C，f轮35.5–38.5°C，g轮38.4–40.6°C，真实负载37.2→52.7°C），频率不可跨轮直接比较。

## 文件

| 文件 | 内容 |
|---|---|
| `steps.csv` | e（danger，12:00–12:04）、f（Scene HP，15:11–15:15）、g（Scene EP，15:18–15:22）三轮共12步的一行摘要 |
| `summary-e-danger.json`、`summary-f-scene-hp.json`、`summary-g-scene-ep.json` | `load_thermal_analyze.py`对各轮的完整输出 |
| `matrix-*.log`、`trip-snapshot-*.txt` | 步序、降温等待，及每轮前后的dynTj/trip/上限/进程快照 |
| `steps/*/meta.txt` | 每步条件与中止记录（已去除模块state.txt的嵌入行） |
| `real-load/` | 真实负载APP（`com.ioncannon.cpuburn.gpugflops`，15:36:15–15:44:41，`scripts/real_load_observe.sh`以2Hz只读记录953行）的快照、事件、元数据、dmesg尾部、`summary.json`与`bins-10s.csv` |
| `thermal-zones-1509.txt` | “卓越性能”开启时gpuss/nsphmx/cpu-hw-trip的trip与cdev绑定 |
| `dmesg-dyntj-transcribed.txt` | 两次dyntj下发失败的内核行（环形缓冲已轮转，为会话内转录） |
| `state-capture-1548.txt` | 模块与Scene文件哈希、配置一致性、各模式段名、当前dynTj/trip/bind挂载 |
| `device-artifacts-*.sha256` | 设备端完整原始数据的SHA-256 |
| `SHA256SUMS.txt` | 本目录文件校验 |

## 保留在设备上的原始数据

- `/data/local/tmp/thermal_work/load-thermal-20261007e|f|g/`：完整`fast.csv`、`trace.txt`、`cycles.txt`。
- `/data/local/tmp/thermal_work/real-load-20261007/`：完整`fast.csv`、`cycles.txt`。
- `/data/local/tmp/eta/eclipse-check-20261007/`：danger、各模式与odm thermal-normal的解密副本（第三方配置派生内容，不入库）。
