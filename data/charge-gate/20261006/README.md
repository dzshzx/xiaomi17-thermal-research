# 2026-10-06 48°C快充门控真机跨越证据

时间使用Asia/Shanghai（UTC+08:00），采集窗口18:50–19:12。阶段结论见[模块运行观察](../../../docs/module-runtime-observation.md)“48°C门控真机跨越与接管可行性”一节。采集期间模块v2.0.8保持ARMED/bypass，未改配置、未写硬件控制节点。

## 文件

| 文件 | 内容 |
|---|---|
| `summary.json` | 1秒采样909行中的12次路径切换（CP/BUCK/OFFLINE）、切换时刻电池温度，全程votable赢家、force_active与模块充电模式取值集合 |
| `crossing-windows.csv` | 每次路径切换前后各8行的1秒采样摘录 |
| `exit-sequence-dmesg.txt` | 首次退出18:52:38–18:52:47的dmesg摘录 |
| `notes.md` | 现场逐段记录：三次退出、同会话再进入、两次重插、CPU钳位小结 |
| `gate-decode.md` | 现场反汇编笔记：can_tbat_do_charge判定流程与接管候选 |
| `step1-readonly-locate.md` | 只读定位记录：模块符号地址、内核内存通道探测、DT温度表读数 |
| `device-artifacts.sha256` | 设备端完整原始文件的SHA-256 |
| `SHA256SUMS.txt` | 本目录文件校验 |

## 快照内已知更正

`notes.md`、`gate-decode.md`、`step1-readonly-locate.md`是现场原始记录，按原字节保留；以下更正以本README和文档正文为准。

- `step1-readonly-locate.md`读取的是候选节点`mca_quick_charge_batt_para_gbl`，其ATL最高快充段为[43,48)。驱动实际probe的节点`mca_strategy_quick_charge`的ATL表最高快充段为[40,48) 18400mA，热端为`48, 65535, 2, 0, 0`；与`data/module-runtime/20261006/quickcharge-temperature-tables.json`一致。两张表的48°C热端相同。
- `gate-decode.md`把“45.9允许/46.0拒绝”只归因于整数截断，不完整。驱动先把0.1°C除10截断，再在热端状态下比较`T < 48 - 2`：459截断为45满足，460截断为46不满足。截断和回差共同决定该边界。
- `gate-decode.md`中“遍历未命中返回-1”对热端不适用：热端[48,65535)本身是命中段，因其max_current为0而走拒绝分支。
- `notes.md`第二周期写作“接入矿阵”，应为“接入矩阵”。

## 保留在设备上的原始数据

- `/data/local/tmp/thermal_work/charge-gate-20261006-1852/`：完整1秒采样、dmesg跟随、quick_charge/CP属性快照及上述记录。
- `/data/local/tmp/thermal_work/cpu-clamp-20261006-1903/`：0.5秒CPU钳位采样。
- `/data/local/tmp/thermal_work/dtbo-probe-20261006/`：dtbo_a、dtbo_b、vendor_boot_a只读备份镜像，大小与SHA-256见下。镜像不入库。
- `/sdcard/Download/thermal-evidence-20261006/`：上述目录及镜像的第二份副本，2026-10-06已按SHA-256核对一致。

| 镜像 | 字节 | SHA-256 |
|---|---|---|
| dtbo_a.img | 33554432 | adebbdff2cb2e4f1abdc22778b7fbff0fda482f90f6da6686b0e2a2c0e305842 |
| dtbo_b.img | 33554432 | 83ee47245398adee79bd9c0a8bc57b821e92aba10f5f9ade8a5d1fae4d8c4302 |
| vendor_boot_a.img | 100663296 | dbce6df7e6e093679b4bb3fd35881d0131738bf9d29a87ee4bed1ee149005829 |

## 采集工具与副作用

`/data/local/tmp/eta/charge_gate_observe.sh`每秒读取电池、USB、CP、votable和模块状态，每10秒保存quick_charge与CP属性快照；`cpu_clamp_observe.sh`每0.5秒读取LMH上报、policy上下限、MSM请求和分簇热点；另用`dmesg -w`过滤跟随。三者只读，19:12已停止。两个脚本写死了本次启动的votable随机路径、`thermal_zone67/75/69/83`和`cooling_device30/31`，重启后会静默读错，因此只作为本次采集记录保留在设备上，不登记为scripts/下的可复用工具；复用前需改为按type和glob动态发现。只读定位时曾临时把`kptr_restrict`设为0读取符号地址，读取后立即恢复为2。dtbo/vendor_boot只用dd读出，没有写任何分区。
