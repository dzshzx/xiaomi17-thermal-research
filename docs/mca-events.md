# mca 事件总线（block/val）完整路由表（2026-10-05）

收口"`mca_event` 的 block 0–9 各自语义"这一项。

## 1. 机制

```c
mca_event_block_notify(int block /*w0*/, unsigned long val /*x1*/, void *data /*x2*/)
{
    if (block > 9) return;                                   // block 限 0..9
    printk("receive blocking event type=%u event=%lu", block, val);
    blocking_notifier_call_chain(&g_mca_event_bnh[block], val, data);
    // g_mca_event_bnh 每项 72 字节，数组共 720 字节
}
```

- 订阅：`mca_event_block_notify_register(block, nb)`
- 分发：标准内核 `blocking_notifier_call_chain`；回调签名 `(nb, val, data)`
- **`block > 9` 的调用被静默拒绝**（只 return，无日志）

## 2. 完整路由表（对 48 个模块反汇编提取）

提取方法：定位每个 `bl mca_event_block_notify`，向前回溯 `w0`（block）与 `w1`（val）的赋值。

| block | 事件值 | 发送者 | 订阅者 |
|---|---|---|---|
| **0** | 0, 1, 3, 4, 70 | `mca_qcom_subpmic_proxy`、`mca_strategy_buckchg`、`mca_strategy_quickchg`、`mca_basic_wireless`、`mca_wireless_revchg` | **（无）** |
| 1 | 5, 7 | `mca_pd_auth`、`mca_qcom_subpmic_proxy` | `mca_business_charger_comp`、`mca_protocol_pd_class` |
| 2 | 19, 20 | `mca_charge_interface`、`mca_strategy_fg_comp`、`mca_bmd` | `mca_business_battery_comp` |
| **3** | **（无）** | **（无）** | `mca_business_charger_comp` |
| 4 | 37, 38, 40, 43, 45, 46, 47, 48, 73 | `mca_connector_antiburn`、`mca_bmd`、`mca_strategy_fg_comp`、`mca_qcom_subpmic_proxy`、`mca_vbat_ovp_monitor`、`mca_ibat_ocp_monitor` | `mca_business_charger_comp`、`mca_connector_antiburn` |
| 5 | 21, 50, 51, 52, 54, 55, 57 | `mca_strategy_fg_comp`、`mca_strategy_buckchg`、`mca_qcom_subpmic_proxy`、`mca_smart_charge`、`mca_business_charger_comp` | `mca_business_charger_comp`、`qcom_adsp_pd_protocol` |
| **6** | **62** | **`mi_thermal_interface`（唯一）** | `mca_connector_antiburn`、`mca_smart_charge`、`mca_strategy_buckchg`、`mca_strategy_fg_comp` |
| 7 | 65 | `mca_qcom_panel` | `hl7603`、`mca_smart_charge`、`mca_strategy_buckchg`、`mca_strategy_fg_comp` |
| 8 | 66 | `mca_qcom_subpmic_proxy` | `mca_protocol_pd_class` |
| 9 | 75, 76, 77, 78 | `mca_business_charger_comp` | `mca_business_charger_comp`、`mca_connector_antiburn` |

共 **32 个 (block, val) 组合**，实际用到 block 0/1/2/4/5/6/7/8/9。

## 3. 三个结构性发现

### 3.1 `block 0` 有 5 个发送者，却没有任何订阅者

`mca_qcom_subpmic_proxy` / `mca_strategy_buckchg` / `mca_strategy_quickchg` /
`mca_basic_wireless` / `mca_wireless_revchg` 都在 block 0 上发事件（值 0/1/3/4/70），
**但没有任何模块注册在 block 0**。
→ 这些事件被广播到一条空的 notifier 链，**全部丢弃**。
（可能是有意保留，也可能是版本演进中的残留。）

### 3.2 `block 3` 有订阅者，却没有任何发送者

`mca_business_charger_comp` 注册在 block 3，但全模块中**没有一处**向 block 3 发事件。
→ 一个**休眠订阅**。

### 3.3 `block 6` 是单发送者、单事件的"温度广播"通道

- 发送者只有 `mi_thermal_interface`，值恒为 **62**
- 两个触发点：`mi_thermal_qos_level_store` 与 `thermal_board_sensor_temp_store`
- 4 个订阅者把它当**温度**（毫摄氏度）使用（详见 `qos-consumer.md`）

**所以 block 6 的 "val=62" 并不是"事件类型 62"，而是这个通道的固定标识。**
其余 block 的 val 则各不相同（1–4 个取值），是真正的多事件通道。

## 4. 提取过程中的自我修正（留档）

本表第一版**有两处错误**，均已修正：

| 错误 | 现象 | 根因 |
|---|---|---|
| 出现 `block=32 / val=4` | `mca_wireless_revchg` 被记为 block 32 | 该调用是 `mov w0, wzr`（寄存器形式），我的解析器只匹配 `mov w0, #imm`，于是继续向前误取了别的 `mov w0, #0x20` |
| 首轮修正后结果为 0 条 | 全部调用都提取不到 | `objdump` 的输出被我用正则拆成 4 组后，第 4 组**已不含助记符**，而我在新模式里多写了 `mov\s+` |

**教训**：从反汇编提取参数时，
① 必须同时处理 `mov wN, #imm` 与 `mov wN, wzr`（及 `mov wN, wM` 的未知情形）；
② 解析器必须先用已知样本自检（本次用 `pw('w1, #0x4',1)` 一行即可发现第二个 bug）。

修正后的脚本：`scripts/mca_events.py`。
