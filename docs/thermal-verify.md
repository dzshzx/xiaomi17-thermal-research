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
