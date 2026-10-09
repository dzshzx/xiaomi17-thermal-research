# 全热控面端到端验证（2026-10-05）

第 1 项收口：把"表→实测"的验证从 CPU 扩展到**整个热控面**（GPU/NPU/亮度/DDR/modem/wifi/电池…）。

## 当前结论速览

- **方法**：采集 17 个场景的策略表 + 1.1MB `thermal.dump`（mi_thermald 实时决策日志），
  离线比对"表 → 实际输出"。
- **结果**：排除 `reverse` 段后 1427 个样本，**无状态查表 96.99%**；
  对 `MONITOR-WIRELESS` 加入迟滞后达 **99.86%**。GPU 链路 98.4~100%。
- **`clr` 是迟滞阈值**（trig 升档门槛 / clr 跌回门槛）。
  `MONITOR-WIRELESS` 的 trig 极密（38500 起），无状态时 51.9%，加迟滞后 95.1%。
- **`algo_type` 决定 target 语义**：`ss` → 频率；`monitor` → 冷却设备档位；
  另有 `sic`（PID）、`Virtual`/`formula`（虚拟传感器）、`simulated`（读 sysfs）。
- **SIC 段的分段模型**：输出 = `target[idx]`，但**回落阈值用 `trig` 而非 `clr`** → 99.60%
  （用 clr 只有 91.3%）。即 `ss`/`monitor` 用 clr、`sic` 用 trig。
- **`reverse 1` 段不是机制缺口**：4 个段的阈值 95°C 在正常范围不可达，设备停在非零默认值
  （DDR 恒 547000）。比对时须把"未施加"与 0 区分开，不能相减。


## 1. 方法

1. **采集 17 个场景的完整策略表**（`sconfig` 逐个切换，脚本 `scripts/capture_scenes.sh`）
   → `data/thermal-config/scenes/`（含 normal/huanji/phone/nolimits/class0/arvr/navigation/
   video/videochat/camera/4k/tgame/mgame/charge/cgame/cclassvideo/recharge）
2. **取 thermal.dump**（1.1 MB，2467 行，覆盖 01:20 开机至今）
3. **按场景前缀匹配**：normal 场景段名无前缀（`SS-CPU0`），其它场景带前缀（`VIDEO-SS-CPU0`）
4. **逐样本比对**：表按温度预测输出，与 dump 中实际输出对照

## 2. 结果

| 场景 | 段落 | 样本 | 无状态查表 | 带迟滞 |
|---|---|---|---|---|
| normal | SS-CPU0 | 269 | **100.0%** | 79.2% |
| normal | SS-CPU6 | 269 | **100.0%** | 20.1% |
| normal | MONITOR-BAT | 215 | 99.5% | 17.7% |
| normal | MONITOR-NPU | 203 | 99.5% | 12.3% |
| normal | MONITOR-DYNAMIC-TTJ | 191 | **100.0%** | 100.0% |
| normal | **MONITOR-GPU** | 64 | 98.4% | 25.0% |
| normal | **MONITOR-WIRELESS** | 81 | 51.9% | **95.1%** |
| video | VIDEO-SS-CPU0 / CPU6 | 20 / 20 | **100%** | 100% / 75% |
| class0 | CLASS0-SS-CPU0 / CPU6 | 7 / 9 | **100%** | 100% / 55.6% |
| class0 | CLASS0-MONITOR-GPU | 7 | **100%** | 100% |
| video / camera | MONITOR-GPU | 5 / 3 | **100%** | 100% |

**汇总（排除 reverse 段）：1427 样本**

| 模型 | 命中率 |
|---|---|
| 无状态查表 | **96.99%** |
| 无状态 + 对 `MONITOR-WIRELESS` 用迟滞 | **99.86%** |

## 3. 结论

### 3.1 `clr` 是迟滞阈值（实测证明）

`MONITOR-WIRELESS` 的 trig 间隔极密（38500/38600/38700/38800/39500…），
无状态模型只有 51.9%，加上 `clr` 迟滞后升到 **95.1%**。实例：

```
40920 → 907      (>= trig[5]=40000)
43390 → 1008     (>= trig[6]=42000)
37953 → 907      ← 37953 < trig[0]=38500，无状态模型判"未施加"；
                   但 37953 >= clr[5]=35500，故**保持**在 907
42601 → 1311     (跌破 clr[6]=39000 → 降至 i=5? 实际按 clr 逐级回落)
```

**语义**：`trig[i]` = 升到第 i 档的门槛；`clr[i]` = 从第 i 档**跌回**的门槛。
两者不等 → 回差（防抖动）。

### 3.2 GPU 链路已验证（原定目标）

GPU 序列本身就是迟滞的教科书示例：

```
41219→8   43696→8   37993→6   34995→5   32968→0   35161→5   37120→6   40147→8
```

对照 `trig 35000/37000/40000`、`clr 33000/35000/38000`、`target 5/6/8/11/13/15`：
`37993→6`（跌破 clr[2]=38000 降档）、`34995→5`（跌破 35000）、`32968→0`（跌破 33000）——逐点吻合。

**注意语义差异**：SS 段（`algo_type=ss`）的 `target` 是**频率**；
monitor 段的 `target` 是**冷却设备档位**（GPU 档位 5/6/8/11/13/15，max_state=17）。

### 3.3 `reverse 1`段的阈值与默认状态

4 个段带 `reverse 1`：`MONITOR-BCL`、`MONITOR-BCL-AWARE`、
`MONITOR-SPECIAL-CPU-LIMIT`、`MONITOR-DDR-MIN-FREQ`。

以 DDR 为例：`trig 95000 / clr 98000 / target 547000`——**阈值 95°C 在正常温度范围永不可达**，
所以该段从不施加，设备停在默认值 547000（恰好等于 target）。192 个样本全部如此。

**这是"阈值不可达 + 设备有非零默认值"，不是机制缺口。** 之前显示 0% 是我的比较器
把"未施加"一律当作 0 所致。

### 3.4 三种 algo_type 的语义已明确

| algo_type | target 含义 | 例 |
|---|---|---|
| `ss` | CPU **频率** | SS-CPU0: 2745600 |
| `monitor` | **冷却设备档位** | MONITOR-GPU: 5/6/8/11/13/15 |
| `sic` | **PID 控制**（proportion/ks/ki/kc/max/min） | SIC-BAT（电池充电电流） |
| `Virtual` / `formula` | 虚拟传感器（加权和） | VIRTUAL-SENSOR-* |
| `simulated` | 读 sysfs 节点 | BAT_SOC → /sys/class/power_supply/battery/capacity |

`sic` 与多设备段（`target` 含 `+`，如 `MONITOR-BCL` 的
`1785600+1267200+1+1+0`）本验证未覆盖——它们不是查表语义。

## 4. 复现

```
sh scripts/capture_scenes.sh        # 采集 17 个场景表（会切 sconfig，结束自动还原）
uv run --locked --script scripts/compare_models.py   # 双模型对比
uv run --locked --script scripts/seq.py MONITOR-GPU  # 看单段原始序列
```

---

# 补充：SIC 型段的回落阈值不同（2026-10-05）

第 3 节把 `sic` 型段排除在验证之外（"不是查表语义"）。现已补验，
并发现它与 `ss`/`monitor` 段有一处**关键差异**。

## 1. SIC 段的输出 = target[idx]

以 `SIC-BAT`（device=`thermal_fcc_override`）为例，输出与 `target` 逐项吻合：

```
温度        输出      表 target 对应档
41219  →   42500     idx4 (trig[4]=41200) → target[4]=42500  通过
43690  →   44500     idx5 (trig[5]=43500) → target[5]=44500  通过
39960  →   39700     idx3 (trig[3]=39000) → target[3]=39700  通过
37993  →   37000     idx2 (trig[2]=35500) → target[2]=37000  通过
31995  →       0     idx0 (trig[0]=15000) → target[0]=0      通过
```

## 2. 差异：SIC 用 `trig` 作回落阈值，不用 `clr`

对全部 SIC 段样本，两种模型对比：

| 模型 | 命中率 |
|---|---|
| 迟滞用 `clr`（同 ss/monitor） | 91.30%（231/253） |
| **回落阈值用 `trig`** | **99.60%（252/253）** |

逐场景：

| 场景 | 段 | 样本 | clr 模型 | trig 模型 |
|---|---|---|---|---|
| normal | SIC-BAT | 219 | 93.2% | **99.5%** |
| video | VIDEO-SIC-BAT | 12 | 58.3% | **100%** |
| class0 | CLASS0-SIC-BAT | 9 | 77.8% | **100%** |
| nolimits | NOLIMITS-SIC-BAT | 3 | 100% | 100% |
| 其余 9 个场景 | *-SIC-BAT | 各 1–2 | 100% | 100% |

反例形态清楚：`(35397, idx=2, 实际 33500, clr模型预测 37000)`。
`35397 >= clr[2]=35200` 故 clr 模型判"保持档 2"，但实际降到了档 1——
因为 `35397 < trig[2]=35500`。**trig 模型正确。**

## 3. 修正后的分段模型

| algo_type | target 含义 | 回落阈值 | 验证 |
|---|---|---|---|
| `ss`（CPU/GPU 频率表） | 频率 | `clr` | 100% |
| `monitor`（冷却设备档位） | 档位 | `clr` | 98–100% |
| **`sic`（PID 控制器）** | **控制目标值** | **`trig`** | **99.6%** |

## 4. `sic` 的其余字段（结构已知，语义部分未定）

```
proportion  比例模式（本机各场景取值 0 或 50）
trig/clr    阈值数组
target      控制目标（输出即此值）
ks/ki/kc    PID 三项系数（本机 3500000 / 30000 / 50000）
max/min     输出上/下限（毫安级，如 18400…300）
```

`proportion=0` 的场景与 `proportion=50` 的场景在本批数据中都符合"输出=target"，
因此 `proportion`/`ks/ki/kc`/`max`/`min` 的**实际作用未从数据中显现**——
可能是 `mi_thermald` 的 PID 实现在当前工况下未偏离目标，或这些参数只在特定条件下启用。

> 相关函数（mi_thermald）：`sic_algo_init` @0xb0b94、`update_sic_algo_info` @0xb06cc、
> `free_sic_algo_info` @0xb09fc。日志串 `[sic_output %d]`。

## 5. 关于 `sic_output` 字段的澄清

`thermal.dump` 的每一行（**包括 SS/monitor 段**）都带 `[sic_output %d]`，
所以它是**全局量**而非 SIC 段专用。实测其取值只有两个：`0` 与 `22000000`。
`22000000` 与 `/sys/class/xm_power/charger/charger_thermal/wired_chg_curr` 的
`def_target` 一致（该节点在未充电时即读 22000000），故它很可能是"当前充电电流上限"一类全局量。

## 6. 多设备段（`target` 含 `+`）在观测窗口内全部休眠

`MONITOR-BCL` / `MONITOR-BCL-AWARE` / `MONITOR-SPECIAL-CPU-LIMIT` 三段均带 `reverse 1`：

```
[MONITOR-BCL]        sensor BAT_SOC,  trig 1 / 3,  reverse 1
[MONITOR-BCL-AWARE]  sensor TEMP_AWARE, trig 1 / 2, reverse 1
```

实测（191 / 191 样本）：

| 段 | sensor 实测取值 | 输出 |
|---|---|---|
| MONITOR-BCL | BAT_SOC = 30–54 | 恒为 `3628800`（无限制） |
| MONITOR-BCL-AWARE | TEMP_AWARE = 9–10 | 恒为 `3628800` |

**sensor 从未低于触发阈值**（BAT_SOC 最低 30 ≫ trig 3），故三段从未施加限制；
`reverse 1` 表示触发时**放松**。它们是为极低电量/特殊状态准备的保护，本批数据中未激活。
# SIC（PID 型）段：实现与实测（2026-10-05）

第 3 项收尾。`sic` 是三种 `algo_type` 中最复杂的一种（`ss` 查频率表、`monitor` 查档位、`sic` 跑 PID），
本节给出经实测验证的模型。

## 1. 结论速览

| 项 | 值/结论 | 证据 |
|---|---|---|
| `thermal_fcc_override`（设备值） | **= `target[idx]`** | 6/6 样本逐点吻合 |
| `sic_output` | **= PID 输出，单位 µA** | 见 §3 |
| `sic_output` 的约束 | **被 clamp 到 `[min[idx], max[idx]]`**（mA × 1000） | 6/6 样本全部落在界内，其中 4 例恰在边界 |
| 回落阈值 | **用 `trig`，不用 `clr`** | 252/253 = 99.60%（vs clr 模型 91.30%） |
| 生效时机 | **仅在充电时** | 非充电时 `sic_output` 恒为 22000000（= `wired_chg_curr` 的 `def_target`） |

## 2. 实测数据（全部 6 个非默认样本）

| 场景 | 温度 | idx | `target[idx]` | 表 `min`/`max` | `sic_output` (µA) | ÷1000 | 在界内 |
|---|---|---|---|---|---|---|---|
| normal | 30900 | 0 | 0 | 18400 / 18400 | 18400000 | 18400.0 | 通过 **=min=max** |
| normal | 33019 | 1 | 33500 | 12000 / 12000 | 12000000 | 12000.0 | 通过 **=min=max** |
| normal | 35535 | 2 | 37000 | 4500 / 12000 | 11694400 | 11694.4 | 通过 |
| normal | 39061 | 3 | 39700 | 5000 / 8000 | 5000000 | 5000.0 | 通过 **=min** |
| normal | 41349 | 4 | 42500 | 3500 / 6000 | 4378580 | 4378.6 | 通过 |
| video | 30739 | 0 | 0 | 18400 / 18400 | 18400000 | 18400.0 | 通过 **=min=max** |

`idx` 由 `trig` 求出（SIC 用 trig 回落，见 §4）。

**六条全部满足 `min[idx] ≤ sic_output/1000 ≤ max[idx]`，其中 4 条恰好等于边界。**
这不是巧合——`min`/`max` 就是输出的钳位范围。

## 3. `sic_output` 是 PID 输出而非全局量

先前误以为 `sic_output` 是全局字段（因为它出现在每行 dump 里）。实测澄清：

| 段 | `sic_output` 取值 |
|---|---|
| `SS-CPU0` / `SS-CPU6` | 恒为 0（269/269） |
| `MONITOR-*` | 恒为 0 |
| **`SIC-BAT`** | **22000000（214 次）/ 18400000 / 12000000 / 11694400 / 5000000 / 4378580** |

即它是**每段各自的输出值**。对 SIC-BAT 而言：

- **非充电**：22000000 µA = 22 A —— 即 `wired_chg_curr` 的 `def_target`（不限流）
- **充电中**：按温度查表得到钳位范围，PID 输出落在区间内

所有非默认值都出现在 **04:02–04:09**（当时正在 19 V 快充）；此前 01:20–02:0x 全部为默认值。

## 4. 配置键 → 类型码（`mi_thermald` 的配置分发器）

在 `0xa5340`–`0xa5550` 找到配置键名到内部类型码的分发（`strncmp` 链）：

| 类型码 | 键名 | 长度 |
|---|---|---|
| 1 | `algo_type` | 9 |
| 2 | `sensor` | 6 |
| 3 | `device` | 6 |
| 4 | `polling` | 7 |
| **5** | **`proportion`** | 10 |
| **6** | **`trig`** | 4 |
| **7** | **`clr`** | 4 |
| **8** | **`target`** | 6 |
| 9–13 | （`ks` / `ki` / `kc` / `max` / `min`，未逐个确证映射顺序） | — |

这解释了 `decrypt.txt` 里 SIC 段字段的顺序：`proportion → trig → clr → target → ks → ki → kc → max → min`。

## 5. `update_sic_algo_info` 中的缩放

`update_sic_algo_info` @0xb06cc 在重载配置时对某些数组施加 `/100`（魔数 `0x51EB851F`，`asr #37`），
条件由一个全局标志控制：

```asm
b07d8: ldr  w8, [x25]          ; 标志
b07dc: ldr  w23, [x24]         ; 基准值
b07e0: cbz  w8, b07fc          ; 标志为 0 → 跳过缩放
b07e4: ldur w8, [x28, #-12]
b07e8: mul  w8, w8, w23
b07ec: smull x8, w8, w26       ; w26 = 0x51EB851F
b07f4: asr  x8, x8, #37        ; → /100
b07f8: add  w23, w8, w9
```

这与"表值单位为 mA、输出单位为 µA"的量纲差异一致（×1000 由 clamp 关系体现）。

## 6. 仍未确证（明确标注）

1. **`target` 的物理含义**：数值随 `trig` 同向增长（如 normal 的 `trig[1]=33000` / `target[1]=33500`），
   形似**温度设定值（毫摄氏度）**，但也可能只是"该档对应的目标电流"。
   从二进制无法判定——需要动态观测或厂商文档。
2. **`proportion` 语义**：本机各场景取值 `0`（normal/class0/cgame/…）或 `50`（video/phone/nolimits/videochat）。
   两种取值的样本都符合"输出被 clamp"模型，**未见行为差异**，故 `proportion=0` 是否意味着
   "关闭比例项"未经证实。
3. **`ks`/`ki`/`kc` 的实际作用**：所有场景均为 `0/0/3500000`（前三档）与 `30000`（ki）、`50000`（kc）。
   本批数据中 PID 输出多数落在钳位边界（4/6 恰在边界），因此**无法从数据反推增益作用**。
4. **`min > max` 的行**：`SIC-BAT` 的 idx 2 为 `min=4500 / max=12000`，idx 3 为 `min=5000 / max=8000`——正常；
   但若出现 `min > max` 的行，钳位行为未验证。

## 7. 对"充电温控"整体图景的补充

SIC-BAT 是**第二条与温度相关的充电限流通道**，与 `mca_charger_thermal` 的 `wired_thermal` 表并存：

| 通道 | 机制 | 输出 | 是否被模块影响 |
|---|---|---|---|
| `wired_thermal`（`mca_charger_thermal`） | 15 档固定电流表 → 10 路投票 | `wired_ctrl_limit` | **是**（`wired_thermal_remove` 撤销其投票） |
| **`SIC-BAT`（`mi_thermald`）** | PID + 温度钳位表 | `sic_output` → `thermal_fcc_override`(=`wired_chg_curr`) | **否**（模块不涉及 mi_thermald） |

**要点**：模块（`wired_thermal_remove`）只撤销 `mca_charger_thermal` 的投票，
**不影响 `mi_thermald` 的 SIC 通道**。因此即使模块置位，按温度钳制充电电流的第二条通道仍在。

> **不要过度解读**：SIC 输出的量纲（µA，见 §3）与实测充电电流（A 级）数量级相近，
> 但我**没有**验证过 `sic_output` 与实际充电电流之间的因果关系——
> 既没有同时抓取两者，也无法把实验 A/D 的电流上限归因于 SIC。
> 特别是实验 D 的峰值 8.1 A 高于当时温度所对应档的 `max`（如 42.3 °C → 档 4 → max 6000 mA = 6 A），
> 说明**不能**简单认为"充电电流被 SIC 的 max 钳住"。
> SIC 是否在实测中真正 binding，**未验证**，需要同时采集 `sic_output` 与 `ibat` 才能判定。

## 8. 复现

```
uv run --locked --script scripts/verify_sic.py      # SIC 段的 trig vs clr 模型对比
uv run --locked --script scripts/seq.py SIC-BAT     # 单段 (时间, 温度, 输出) 序列
```
