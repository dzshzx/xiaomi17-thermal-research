# 充电泵（CP）的温度上限

## 当前结论速览

设备树和已分析驱动中的`die_temp_max=125`是充电策略参数；达到它的分支进行限流。这个参数不能单独证明有线CP的物理耐受极限或硬件OTP阈值。

WebUI允许CP die输入到125°C；守护对正整数没有同等上限/关系校验，这是一项待完善的参数约定。默认85°C和用户配置属于不同层次，详见[module-v2.md](module-v2.md)与[safety-audit.md](safety-audit.md)。

有线SC8585与无线SC96281证据分别保留；无线驱动的OTP字符串不能代替有线器件证明。后续结论以器件一手资料或独立控制路径证据为准。

## 器件与策略参数（设备树 + 专有驱动反汇编）

反汇编对象：`sc8581.ko`、`mca_strategy_quickchg.ko`、`mca_quick_wireless.ko`。

| 项 | 值 | 来源 |
|---|---|---|
| CP die 温度参数 | 125°C | DT `mca_strategy_quick_charge/die_temp_max`，驱动代码默认值也是 125 |
| 适配器温度参数 | 125°C | DT `adp_temp_max`（代码默认同为 125） |
| 达到参数时的动作 | **限流**（不是停充） | 反汇编：`cmp temp, die_temp_max` → `b.lt skip` → 否则 log `die temp too high(%d >= %d), limit to %dmA` |
| 有线 CP 芯片 | **SC8585**（`sc8585_master@6e`，驱动 `sc8581.ko`） | DT + 驱动字符串 |
| 有线 CP 自身的 OTP | **没有可配阈值**，驱动只读 ADC 上报 tdie | `sc8581.ko` 只有 `sc8581_get_tdie` / `ops_cp_get_tdie`，无 set_otp |
| 无线 CP 芯片 | SC96281（`sc96281@33`），**有** `set otp`，日志含 `OTP 125` | `sc96281_charger.ko` |
| 有线 CP 的 tdie 读数与过热事件 | `sc8581` 的 `ops_cp_get_tdie` 读 ADC 命令 0x27/0x28，输出 = 字节 × 5（0.1°C）；`sc8531`/`sc8581` 的 TSHUT 字符串只出现在寄存器 dump 里（状态位）；`mca_charge_mievent` 有 `CpTdieHot`、`masterTdie`、`slaveTdie` 事件 | `references/disassembly/` 的 sc8531、sc8581、mca_charge_mievent 副本 |

## 温度单位

| 量 | 单位 | 证据 |
|---|---|---|
| DT 里的温度（`batt_para` 等） | **°C** | `batt_para_atl` 分档为 13/18/23/25/35/40/48，明显是摄氏度原值 |
| `die_temp_max` / `adp_temp_max` | **°C** | 与上表同节点；值 125 若按 0.1°C 解释则为 12.5°C，与"快充能跑到 18.4A"矛盾 |

## 电池温度 → 快充电流分档

DT `mca_strategy_quick_charge/batt_para_atl`（原表见 `data/module-runtime/20261006/quickcharge-temperature-tables.json`）在40≤T<48°C允许18400mA，T≥48°C允许值为0、温度检查可停止快充；这与模块曲线及总电流投票是不同层次。本机指令与运行观察见[module-runtime-observation.md](module-runtime-observation.md)。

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
