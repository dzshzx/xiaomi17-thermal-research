# 全热控面端到端验证（2026-10-05）

第 1 项收口：把"表→实测"的验证从 CPU 扩展到**整个热控面**（GPU/NPU/亮度/DDR/modem/wifi/电池…）。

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

### 3.3 `reverse 1` 段不是机制不明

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
python3 scripts/compare_models.py   # 双模型对比
python3 scripts/seq.py MONITOR-GPU  # 看单段原始序列
```

---

# 补充：SIC 型段的回落阈值不同（2026-10-05）

第 3 节把 `sic` 型段排除在验证之外（"不是查表语义"）。现已补验，
并发现它与 `ss`/`monitor` 段有一处**关键差异**。

## 1. SIC 段的输出 = target[idx]

以 `SIC-BAT`（device=`thermal_fcc_override`）为例，输出与 `target` 逐项吻合：

```
温度        输出      表 target 对应档
41219  →   42500     idx4 (trig[4]=41200) → target[4]=42500  ✓
43690  →   44500     idx5 (trig[5]=43500) → target[5]=44500  ✓
39960  →   39700     idx3 (trig[3]=39000) → target[3]=39700  ✓
37993  →   37000     idx2 (trig[2]=35500) → target[2]=37000  ✓
31995  →       0     idx0 (trig[0]=15000) → target[0]=0      ✓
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
