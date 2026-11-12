# 日常降频侦察：场景机制、sconfig 与全场景遍历（2026-10-05）

> 本页是[日常 CPU/GPU 降频侦察](daily-thermal.md)的后三段研究记录，从原文同名各段原样移出；当前结论速览与前三段（机制、启动采集、策略表明文）见原文。

# 场景（Scene）机制：已查清（2026-10-05 02:00）

回答"场景怎么切换"。

## 1. 场景由索引编号，映射表是明文可解的

存在两级映射，均为**加密文件 + 运行时解密**，但 MT 的转换工作区已把三张表解开（见 `data/thermal-config/`）：

| 表 | 位置 | 作用 | 解出后 |
|---|---|---|---|
| 区域表 | `/odm/etc/thermal-region-map.conf` (224B) | 地区码 → 用哪张场景表 | 8 行（见下） |
| 基础表 | `/vendor/etc/thermal-map.conf` (4032B) | 场景索引 → 文件名 | 126 条 |
| gl 表 | `/odm/etc/thermal-map-gl.conf` | 同上（海外） | 243 条 |
| ind 表 | `/odm/etc/thermal-map-ind.conf` | 同上（印度） | — |

区域表内容（解出）：

```
2.11.0:thermal-map-gl.conf    2.19.0:thermal-map-gl.conf    2.12.0:thermal-map-gl.conf
2.11.1:thermal-map-gl.conf    2.29.0:thermal-map-ind.conf   2.22.0:thermal-map-ind.conf
2.11.2:thermal-map-gl.conf    2.21.1:thermal-map-ind.conf
```

**本机地区 = CN，不在此表中 → 回落到基础表 `/vendor/etc/thermal-map.conf`。**

## 2. 索引编号体系（从 gl 表归纳，243 条）

索引不是随便排的，而是编码了三层维度：

| 索引区间 | 含义 |
|---|---|
| 0–28 | 基础场景（0=normal、1=huanji、7=class0、11=video、15=camera、18=tgame、19=mgame、20=yuanshen/sphone） |
| 50–61 | `per-`（性能模式）变体 |
| 100–120 | `unfold`（折叠屏展开）变体 |
| 150–161 | `per-` + `unfold` |
| 200–220 | **`iec`** 变体（见 §4） |
| 250–261 / 300–320 / 350–361 | `iec`+`per-` / `iec`+`unfold` / `iec`+`per-`+`unfold` |
| 500–501 / 600–601 | `hp-`（高性能）/ `hp-`+unfold |
| 700–705 | cgame / cclassvideo / comp / recharge / winplay / speedometer |
| 800–801 | 上者 + unfold |
| 900+ | `demo-` 演示模式 |

## 3. 加密格式已确认（可用于校验身份）

密文长度 = **明文向上取整到 16 的倍数**（AES 分组填充）。两对已知样本验证通过：

| 明文 | 取整16 | 实际密文 |
|---|---|---|
| 4029 (thermal-map.conf) | 4032 | 4032 |
| 218 (thermal-region-map.conf) | 224 | 224 |

## 4. 当前激活场景 = `thermal-normal.conf`（索引 0）

推导链：

1. 地区 CN → 用基础表；
2. 基础表索引 0 = `thermal-normal.conf`；
3. `/data/vendor/thermal/decrypt.txt`（当前激活场景的明文）为 **6762 字节**，按填充规律其密文应为 `round_up(6762,16) = 6768`；
4. **全设备 `/odm/etc/` 中唯一的 6768 字节场景文件就是 `thermal-normal.conf`** —— 逐一核对过尺寸分布。

即：**当前跑的是"normal"基础场景**。且 `decrypt.txt` 的 mtime 为 01:21（本次开机时刻），此后未变。

关于 `ro.thermal.iec.enable=true`：基础表确有 `[200:thermal-iec-normal.conf]` 等条目，但 **`/odm/etc/` 下不存在任何 `thermal-iec-*.conf` 文件**，故 IEC 变体实际不可用；尺寸证据同样指向 normal。

## 5. 切换由前台应用驱动 —— 但本机缺少对应内核节点

mi_thermald 二进制中的相关字符串：

```
/sys/class/thermal/thermal_message/foreground_app_name     ← 读前台包名
/sys/class/thermal/thermal_message/boost_perapp_track
/sys/class/thermal/thermal_message/therm_log_enable
[thermal_log] foreground package read failed               ← 读取失败的日志
[thermal_log] package info:%s
thermal_log_app_switch / thermal_log_switch_mode / thermal_log_config_switch
scene_app / scene_info                                     ← 配置项
[thermal_log][config_track] set %s = (%ds + %ds), switch_count = %d
```

要点：

- **`foreground_app_name` 节点在本机不存在**（实际 40 个 `thermal_message` 节点中无此项），且内核模块
  `mi_thermal_interface.ko` 的字符串里**完全没有** foreground/perapp/therm_log —— 节点表由设备树生成
  （`of_parse_thermal_message`），本机 DT 未配置该特性。
- 因此 mi_thermald 走的是 "foreground package read failed" 分支。
  > **更正（2026-10-05）**：这不代表"切场景机制不生效"。场景实际由 **`sconfig`** 驱动，该节点存在且 PowerKeeper 正在写入（实测 sconfig 随前台应用变化）。`foreground_app_name` 仅用于**写日志**。详见 `scenario-switching.md`。
  `scene_app` / `scene_info` 也不在已解出的三张表中，应属未启用的配置项。
- 场景切换本身带**停留时长与切换计数**（`config_track` 的 `(%ds + %ds)` 与 `switch_count`），
  说明设计上是有滞回、防抖动的。
- `sconfig` 节点存在但值为 `-1`（未设置）；它是 mi_thermald 读取的场景相关节点之一。

**结论（后被修正）：自动切换在本机不可用，未观测到切换。**
> 更正：本节只说明「自动按应用切换」不可用；**手动强制场景的开关是存在的**（`sconfig`），见后文《场景切换开关找到了：`sconfig`》。

## 6. 这对"日常性能"意味着什么（重要）

不同场景的 SS 表差异**极大**，同一个 CPU 在不同场景下的天花板完全不同：

| 场景 | SS-CPU0 最凉档（p0 上限） | SS-CPU6 最凉档 |
|---|---|---|
| normal（当前） | 2745600 | 2668800 |
| NAVIGATION | **1900800** | 1747200 |
| CLASS0 | **1670400** | 2112000 |

（样例见 `data/thermal-config/scene-sample-NAVIGATION.conf`、`scene-sample-CLASS0.conf`）

也就是说：这套系统的设计意图是**按使用场景给性能设天花板**，而且某些场景的天花板低得惊人
（导航 1.9GHz、class0 1.67GHz）。本机因为场景切换未启用，一直吃的是 normal 那一档
（已低于硬件上限 3628800 / 4396800），而不是更低的导航/class0 档。

这也修正了对"降频"的直觉：日常性能的台阶**不是**来自温度触发，而是来自
"设备当前认为你在干什么"；温度只是在选定场景的表内做微调。

---

# 场景切换开关找到了：`sconfig`（2026-10-05 02:05）

上一节结论"本机场景固定为 normal、切换未启用"需要**重要修正**：自动切换确实不可用，但**存在一个手动强制场景的官方运行时开关**。

## 1. `sconfig` 就是场景索引

`/sys/class/thermal/thermal_message/sconfig`（`rw`，由 `mi_thermal_interface` 提供）直接对应
`thermal-map.conf` 的索引。写入后 **1 秒内生效**：mi_thermald 解密对应场景文件并覆盖 `decrypt.txt`。

实测（每次写入后立即读 `decrypt.txt`）：

| sconfig | 结果文件 | md5 | 大小 | 段数 | 实测 p0 上限 |
|---|---|---|---|---|---|
| **0**（normal） | `thermal-normal.conf` | `1a43c120…` | 6762 | 33 | **2745600** |
| **6**（nolimits） | `thermal-nolimits.conf` | `6424f6eb…` | 2324 | 12 | **3628800**（硬件满频） |
| **7**（class0） | `thermal-class0.conf` | `40416d36…` | 4432 | — | 1670400 |
| **10**（navigation） | `thermal-navigation.conf` | `86699ef0…` | 3569 | — | 1324800 |

两处交叉验证成立：
- 各 md5 与归档样例文件名中的哈希**逐位一致**（`NAVIGATION_86699ef0…`、`CLASS0_40416d36…`）；
- 生效的 p0 上限与该场景 SS 表首档吻合（navigation 表首档 1900800，实测被压到 1324800 属温度再降档）。

## 2. `-1` 的语义（易踩坑）

原始值 `-1` 表示"**未设置**"，而不是"恢复默认"。实测：在 nolimits 状态下写 `-1`，配置**保持不变**（仍是 nolimits）。
要回到默认必须**显式写 0**。本次实验按 `0 → -1` 两步还原，已逐项核对回开机基线
（`decrypt.txt` md5 `1a43c120…` / 6762 字节 / 33 段 / p0 2745600）。

## 3. nolimits 场景长什么样（厂商的"无限制"模式）

全文已归档：`data/thermal-config/scene-sample-NOLIMITS.conf`（2324 字节，仅 12 段）。关键差异：

```
[NOLIMITS-SS-CPU0]   trig 51000 / clr 49000 / target 537600      ← 只有一条！
[NOLIMITS-SS-CPU6]   trig 51000 / clr 49000 / target 883200
```

对照 normal 场景的 15 档表，nolimits **只剩单条规则**：51°C 以下完全不限频，51°C 才压到 537600。
即该场景通过"删掉绝大部分阶梯"来实现放开，而不是把阈值调高。

其余仍保留：`MONITOR-GPU`/`BACKLIGHT`/`TORCH`/`TEMPERATURE_STATE`/`SIC-BAT` 等监视器照旧，
`DYNAMIC-TTJ` 目标仍为 95000（带 `reverse 1`，trig 95000 / clr 98000）。**即 nolimits 只放开 CPU 频率这一项。**

## 4. 场景通知链（内核侧）

```
mi_thermal_interface（持有 sconfig 等 40 个节点）
        │  mca_smartchg_set_scene()          ← 依赖关系已由 /proc/modules 证实
        ▼
mca_smart_charge（/dev/smart_charge_cdev，ioctl 通信）
   场景判定依赖：active_stat / online / screen_state / posture / smart_sic_mode
   日志：[mca_smart_charge] set scene: %d:%d => %d
        / report scene: %d => %d
        / unsupport scene: %d        MCA_SMARTCHG_SCENE=%d（上报）
```

`/proc/modules` 依赖行：`mca_smart_charge … depends=…,mi_thermal_interface,…`；
`mi_thermal_interface` 字符串表中含 `mca_smartchg_set_scene`（导入符号）。

## 5. 对"干预空间"的意义 —— 这就是那个"温和开关"

与充电侧的 `wired_thermal_remove` 同类：**厂商自带的运行时开关、可回滚、重启归零**。
日常 CPU 限频因而有一条不用改文件、不用碰内核的入口：

```
echo 0  > /sys/class/thermal/thermal_message/sconfig   # normal（默认）
echo 6  > /sys/class/thermal/thermal_message/sconfig   # nolimits（放开 CPU 限频）
# 还原：echo 0 再 echo -1（写 -1 本身是 no-op，用来恢复节点读数）
```

但性质比充电侧**更粗**：它不是改一个限流通道，而是**整份替换温控策略**，会连带改变
GPU/modem/充电/亮度 等各项限制，不只是 CPU。且 nolimits 之上仍有两层保护：
51°C 的 CPU 兜底、以及 LMH 硬件压力路径（`[SS-LMH_CPU6]`）。

## 6. 本次实验的写入与还原（留档）

- 写入序列：`sconfig = 10 → 7 → 6 → -1 → 0 → -1`；每次写入后 `decrypt.txt` 均随之改变。
- 最终状态与开机基线**完全一致**：`sconfig=-1`、`decrypt.txt` md5 `1a43c120…`、6762 字节、33 段、p0=2745600。
- 全为运行时开关，未修改任何文件；重启亦会恢复默认。

---

# 全场景遍历：126 个索引的实测天花板（2026-10-05 02:10）

用 `sconfig` 逐个写入并读取解密结果，遍历了基础表全部 126 个索引，得到**本机实际可用的场景全表**。
原始数据：`data/thermal-config/scene-index-map.txt`；脚本：`scripts/scan_scenes2.sh`。

## 1. 只有 22 个索引有效，其余 104 个回落 normal

**104 个索引回落到 `thermal-normal.conf`**（判据：解密结果 md5 = `1a43c120…`、6762 字节、33 段）。
原因：基础表列出了 `unfold`（折叠屏）、`iec`、`demo` 等变体，但**本机 `/odm/etc/` 下并无对应文件**
（pudding 是直板机；`iec` 变体文件此前也确认不存在）。回落是静默的——写进去不报错，只是拿到 normal。

## 2. 有效的 22 个场景及其 CPU 天花板

`cap` = 该场景 SS 段 target 的最大值，即**设备最凉时该场景允许的最高频率**：

| idx | 场景 | 段数 | cap p0 | cap p6 |
|---|---|---|---|---|
| **0** | **normal（默认）** | 33 | **2745600** | **2668800** |
| 1 | huanji | — | 2112000 | 1977600 |
| 5 | phone | — | 1113600 | 1017600 |
| **6** | **nolimits** | 12 | *见 §3* | *见 §3* |
| 7 | class0 | — | 1670400 | 2112000 |
| 9 | arvr | — | 1324800 | 1497600 |
| 10 | navigation | — | 1900800 | 1747200 |
| 11 | video | 21 | 1900800 | 2112000 |
| 14 | videochat | 22 | 2112000 | 2112000 |
| 15 | camera | 20 | 2112000 | 2880000 |
| 16/17 | 4k | 20 | 2112000 | 2880000 |
| 18 | tgame | 17 | 998400 | 1017600 |
| 19 | mgame | 17 | 998400 | 1017600 |
| 27 | charge | 22 | 2496000 | 3648000 |
| 57 | per-class0 | 21 | 1670400 | 2112000 |
| 61 | per-video | 21 | 1900800 | 2112000 |
| 500 | hp-normal | 23 | 2112000 | 2438400 |
| 501 | hp-mgame | 20 | 1670400 | 1267200 |
| 700 | cgame | 18 | 1440000 | 1862400 |
| 701 | cclassvideo | 22 | 2361600 | 2438400 |
| 703 | recharge | 24 | 2745600 | **2880000** |
| 705 | speedometer | 21 | 1785600 | 1977600 |

## 3. 最重要的结论：没有"更高性能"的场景可选

**normal 的 2745600 / 2668800 已经是全部常规场景里最高的。**

更反直觉的是，那些听起来该更快的场景，天花板**反而更低**：

- `hp-normal`（高性能）2112000 < normal 2745600
- `hp-mgame` 1670400
- `cgame` 1440000、`tgame` / `mgame` 只有 **998400**
- `arvr` 1324800、`phone` 1113600

这说明厂商的场景设计意图**不是"给不同场景分配不同性能等级"，而是"针对特定使用场景限制发热"**
（游戏要长时间玩、导航要长时间亮屏，所以天花板压得更低）。

唯一例外是 `703 recharge`（充电态），p6 天花板 2880000 略高于 normal 的 2668800。

## 4. 关于 nolimits（idx 6）的读数说明

上表对 nolimits 标"见 §3"是**故意**的：本表的 `cap` 取"SS 段 target 最大值"，而 nolimits 的 SS 段**只有一条规则**：

```
[NOLIMITS-SS-CPU0]  trig 51000 / clr 49000 / target 537600
```

其语义是"**51°C 以下完全不限频**，51°C 才压到 537600"，而不是"天花板 537600"。
用本表口径读它会产生**相反的理解**——所以单列说明。nolimits 是唯一突破 normal 天花板的场景，
因为它的实现方式是**删除整张阶梯表**，而不是把档位调高。

## 5. 本次遍历的写入与还原

- 写入：对 126 个索引依次 `echo <idx> > sconfig`，每次等待 1.2 秒后读取解密结果。
- 结尾自动执行 `echo 0` 然后 `echo -1`。
- 最终核对：`sconfig=-1`、`decrypt.txt` md5 `1a43c1202dab6045e4ee37e14263e823`、6762 字节、33 段、
  p0=2745600 —— **与开机基线完全一致**。
- 全程仅写 `sconfig` 这一个运行时节点，未修改任何文件。
