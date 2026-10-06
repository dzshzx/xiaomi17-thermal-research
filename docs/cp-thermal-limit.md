# 充电泵（CP）的温度上限

## 当前结论速览

2026-10-05：设备树和已分析驱动中的`die_temp_max=125`是充电策略参数；达到它的分支进行限流。这个参数不能单独证明有线CP的物理耐受极限或硬件OTP阈值。

当前候选WebUI允许CP die输入到125°C；守护对正整数没有同等上限/关系校验，这是一项待完善的参数合同。默认85°C和用户配置属于不同层次，详见[module-v2.md](module-v2.md)与[safety-audit.md](safety-audit.md)。

有线SC8585与无线SC96281证据分别保留；无线驱动的OTP字符串不能代替有线器件证明。后续结论以器件一手资料或独立控制路径证据为准。

## 研究过程与历史证据

> 问题：模块的 `TDIE_FUSE` 可以设到多少？充电泵本身的上限是多少？
> 方法：设备树 + 专有驱动反汇编（`sc8581.ko`、`mca_strategy_quickchg.ko`、`mca_quick_wireless.ko`）。


### 初始策略推断（历史记录）


| 项 | 值 | 来源 |
|---|---|---|
| **CP die 温度上限** | **125°C** | DT `mca_strategy_quick_charge/die_temp_max`，驱动代码默认值也是 **125** |
| 适配器温度上限 | 125°C | DT `adp_temp_max`（代码默认同为 125） |
| 达到上限时的动作 | **限流**（不是停充） | 反汇编：`cmp temp, die_temp_max` → `b.lt skip` → 否则 log `die temp too high(%d >= %d), limit to %dmA` |
| 有线 CP 芯片 | **SC8585**（`sc8585_master@6e`，驱动 `sc8581.ko`） | DT + 驱动字符串 |
| 有线 CP 自身的 OTP | **没有可配阈值**，驱动只读 ADC 上报 tdie | `sc8581.ko` 只有 `sc8581_get_tdie` / `ops_cp_get_tdie`，无 set_otp |
| 无线 CP 芯片 | SC96281（`sc96281@33`），**有** `set otp`，日志含 `OTP 125` | `sc96281_charger.ko` |

**因此模块的 `TDIE_FUSE` 有意义的上限是 1250（125.0°C）** —— 再往上没有意义，
因为策略层在 125°C 就已开始限流、芯片自身 OTP 也在 125°C 级别。


## 模块侧校验规则（无上限）

```sh
for x in ... TDIE_FUSE ...; do
  case "$n" in ''|*[!0-9]*) eval "$x=0";; esac    # 空/非数字 -> 0
done
[ "$TDIE_FUSE" = 0 ] && TDIE_FUSE=850              # 0 -> 默认 850
```

| 写入 | 结果 |
|---|---|
| 空 / 非数字 | → 0 → **850** |
| `0` | → **850** |
| 任意正整数 | **原样接受，无上限** |

注意：模块**不检查** `TDIE_FUSE` 与 `TDIE_REARM` 的大小关系。若 `TDIE_FUSE` ≤ `TDIE_REARM`，
会形成"跳闸 → 条件立刻满足 → re-arm → 再跳闸"的循环。

## 温度单位（实测标定）

| 量 | 单位 | 证据 |
|---|---|---|
| sysfs `cp_master/tdie` | **0.1°C** | 模块保险丝 `TDIE_FUSE=950` 在 tdie=950 时触发，日志 `tdie 950>=950`；55.0°C 电池用 550 |
| DT 里的温度（`batt_para` 等） | **°C** | `batt_para_atl` 分档为 13/18/23/25/35/40/48，明显是摄氏度原值 |
| `die_temp_max` / `adp_temp_max` | **°C** | 与上表同节点；值 125 若按 0.1°C 解释则为 12.5°C，与"快充能跑到 18.4A"矛盾 |

## 顺带解出的：电池温度 → 充电电流分档（工厂表）

来自 DT `mca_strategy_quick_charge/batt_para_atl`：

| 电池温度 | 电流 |
|---|---|
| 13~18°C | 4068 mA |
| 18~23°C | 10170 mA |
| 23~25°C | 18400 mA |
| 25~35°C | 18400 mA |
| 35~40°C | 18400 mA |
| 40~48°C | 18400 mA |
| ≥48°C | 快充允许max_curr=0；温度检查可停止快充（2026-10-06补验） |

该快充表在40≤T<48°C允许18400mA，T≥48°C允许值为0；这与模块曲线及总电流投票是不同层次。2026-10-06本机指令与运行观察见[module-runtime-observation.md](module-runtime-observation.md)。

## 复现方法

```sh
# 设备树（运行时只读）
cat /proc/device-tree/soc/mca_strategy_quick_charge/die_temp_max | od -An -tx1
# -> 00 00 00 7d  = 125

# 驱动默认值（反汇编）
objdump -dr /vendor_dlkm/lib/modules/mca_quick_wireless.ko | grep -A2 die_temp_max
# -> mov w3, #0x7d   // #125
```

DT 由 bootloader 加载、运行时只读；要改 `die_temp_max` 只能动 DTBO（刷机层面），模块改不了。
