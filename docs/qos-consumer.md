# QoS 等级的消费者与运行条件

本文记录mi_thermald写入`mi_thermal_qos_level`后的消费链路、温度载荷与本机QoS等级的运行条件。

## 当前结论速览

1. **QoS 等级被 4 个 mca 模块消费，载荷按温度解释**：事件 `(block=6, val=62)` 被
   `mca_smart_charge`（`/100` → `board_temp`，单位 0.1°C）、`mca_connector_antiburn`（`/1000`）、
   `mca_strategy_buckchg`（`/100`）、`mca_strategy_fg_comp`（`/100`）接收。
   实测：写 `mi_thermal_qos_level` = 2500 → `smart_charge/board_temp` 立即 = 25。
2. **等级恒为 0**：本机 `qos_mode=1` 走 `calculate_qos_level_phase1`，它需读
   `mi_thermal_qos_alpha_enable` / `mi_thermal_qos_alpha_value`，而这两个节点在
   `mi_thermal_interface.ko` 中不存在 → open 失败 → 返回 0。
   副作用：4 个充电模块的板温字段被周期性置 0，直到 `board_sensor_temp` 写入刷新。
3. **日常限频的实际作用者是 SS 表**，与 QoS 无关。
4. **要改板温就写 `board_sensor_temp`（毫摄氏度），不要写 `mi_thermal_qos_level`**：两者单位相同，写小值（如 3）会把板温置 0。

## 消费链路

```
mi_thermald 写 /sys/class/thermal/thermal_message/mi_thermal_qos_level
  → mi_thermal_interface.mi_thermal_qos_level_store()
  → mca_event_block_notify(6, 62, &value)
  → 4 个模块的 notifier：板温字段 = value / 100（antiburn 为 /1000）
  → mca_smart_charge：update_smart_bypass_temp_section 读 board_temp → smart_bypass 档位
```

- `mi_thermal_interface.ko` 的 `thermal_board_sensor_temp_store` 发出同样的 `(6, 62)`：62 是通用的"温度广播"事件，载荷是毫摄氏度，不是 QoS 专用。`mi_thermal_qos_level` 与 `board_sensor_temp` 共用同一事件与同一套处理器；是否有意为之无法从二进制判断。
- `mca_event.ko` 的 `mca_event_block_notify` 签名为 `(int block, unsigned long val, void *data)`，block 限 0..9，内部走标准 `blocking_notifier_call_chain`。
- 写 `mi_thermal_qos_level` 后节点保持写入值，mi_thermald 只在等级变化时写。

四个处理器结构相同（`cmp x1, #0x3e` → 读 `*data` → 魔数除法 → 存入私有结构体）：

| 模块 | 处理函数 | 除数 | 存入偏移 | 单位 |
|---|---|---|---|---|
| `mca_smart_charge` | `smart_charge_thermal_notifier_cb` | `/100`（0x51EB851F»37） | drv+804 | 0.1 °C |
| `mca_connector_antiburn` | `connector_antiburn_thermal_notifier_event` | `/1000`（0x10624DD3»38） | drv+132 | 1 °C |
| `mca_strategy_buckchg` | `strategy_buckchg_thermal_notifier_cb` | `/100` | drv+52 | 0.1 °C |
| `mca_strategy_fg_comp` | `strategy_fg_thermal_notifier_cb` | `/100` | drv+1048 | 0.1 °C |

`mca_smart_charge` 的 drv+804 是 `board_temp`：导出符号 `mca_smartchg_set_board_temp`（0x7d4，直接写）与 `mca_smartchg_get_board_temp`（0x814）读写它，`update_smart_bypass_temp_section`（0x3250）读它决定 `smart_bypass` 档位，sysfs 暴露为 `/sys/class/xm_power/charger/smart_charge/board_temp`（可读可写）。实测 `board_temp` = `board_sensor_temp`/100；它是"最后一次写入的板温"，不是持久状态，被置 0 后数秒内随下一次 `board_sensor_temp` 写入回到真实值。

`mca_event` 各 block 的注册者（block 6 = 温度广播，其余语义未整理）：

```
block 1  mca_business_charger_comp, mca_protocol_pd_class
block 2  mca_business_battery_comp
block 3  mca_business_charger_comp
block 4  mca_business_charger_comp, mca_connector_antiburn
block 5  mca_business_charger_comp, qcom_adsp_pd_protocol
block 6  mca_connector_antiburn, mca_smart_charge, mca_strategy_buckchg, mca_strategy_fg_comp   ← 温度
block 7  hl7603, mca_smart_charge, mca_strategy_buckchg, mca_strategy_fg_comp
block 8  mca_protocol_pd_class
block 9  mca_business_charger_comp, mca_connector_antiburn
block 0  （无人注册）
```

地址锚点：`mi_thermal_qos_level_store` @0x1920（0x1980 调 notify），`thermal_board_sensor_temp_store` @0xad8（0xb30 调 notify），`mca_event_block_notify` @0xb4；四个 handler 的 `cmp x1, #0x3e` 分别在 smart_charge 0x2188、antiburn 0x0a64、buckchg 0x3e40、fg_comp 0x3f8c。

在反汇编里搜立即数比较时，必须同时覆盖 `cmp wN` 与 `cmp xN` 两种宽度：notifier 回调对 `unsigned long val` 做的是 64 位比较，只搜 32 位会得出"没有消费者"的错误结论。

## QoS 等级恒为 0 的根因

`handle_qos_message_thread` 按 qos_mode 分派（`w25` = qos_mode）：0 → `calculate_qos_level_by_temp_and_trend`，1 → `calculate_qos_level_phase1`，2 → `calculate_qos_level_by_temp_and_trend_predict`。`thermal-qos-config` 的 `qos_mode=1`，所以走 phase1；温度趋势（`calculate_temperature_trend` / `vendor.thermal.predict_temp`）服务于模式 0，模式 1 根本不查趋势。

`calculate_qos_level_phase1`（@0xbf9b4，0xbfa1c 调 `__open_2`，fd<0 跳 0xbfa7c 返回 0）先 open `/sys/class/thermal/thermal_message/mi_thermal_qos_alpha_enable`（另一处引用 `mi_thermal_qos_alpha_value`），fd < 0 走错误路径返回 0。

| 检查 | 结果 |
|---|---|
| `mi_thermald` 中引用 | `mi_thermal_qos_alpha_enable`、`mi_thermal_qos_alpha_value` 各 1 次 |
| `mi_thermal_interface.ko` 中 `alpha` 出现次数 | 0 |
| 该模块提供的 QoS 节点 | 仅 `mi_thermal_qos_level`（`dev_attr_mi_thermal_qos_level`） |
| 设备实际节点 | `/sys/class/thermal/thermal_message/` 下无 `mi_thermal_qos_alpha_*` |

即调用方（mi_thermald）期待这两个节点，提供方（mi_thermal_interface.ko）没有实现。实测 `board_sensor_temp` 落在规则表有效区间（38.6 °C，规则表应给 2 或 3）时 `mi_thermal_qos_level` 仍为 0。

| 环节 | 状态 |
|---|---|
| mi_thermald 计算 QoS 等级 | 失效（phase1 输入节点缺失 → 恒 0） |
| 写 `mi_thermal_qos_level` | 照常执行（写 0） |
| 事件 (block 6, val 62) 广播 | 照常执行 |
| 4 个模块消费该值当板温 | 生效，但拿到的总是 0 |

## 仍未解

- QoS 决策所用温度（`.bss 0xd0d9c`）由 `other_sensor_temp_thread` 读 `board_sensor_other_temp` / `board_sensor_charge_temp` / `board_sensor_temp` 三者之一后 `ldr w0, [x24, #76]` 传入 setter（@0xc0080：写全局 + 置标志 + `pthread_cond_signal`）。具体是哪一个字段（offset 76）未确认；三者读数都落在 QoS 规则表范围内，无法靠数值区分。
- `mi_thermal_qos_alpha_*` 节点的预期语义未知：这份固件没有实现它们。
