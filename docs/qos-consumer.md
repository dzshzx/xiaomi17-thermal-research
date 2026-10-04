# QoS 等级的消费者追踪（第 2 项，2026-10-05）

问题：`mi_thermal_qos_level` 由 mi_thermald 写入，但**谁读它**？此前（`mithermald-analysis.md` §7）
把它列为未解，因为开源内核无引用、也没有进程持有该节点。

## 1. 结论：值被广播到 mca 事件总线，但未找到功能消费者

链路已确定：

```
mi_thermald（compute_qos_level → write_qos_to_sysfs）
   ↓ 写 /sys/class/thermal/thermal_message/mi_thermal_qos_level
mi_thermal_interface.mi_thermal_qos_level_store()
   ↓ mca_event_block_notify(block=6, val=62, data=&value)
mca_event.mca_event_block_notify()
   ↓ blocking_notifier_call_chain(&g_mca_event_bnh[6], 62, data)
block 6 的订阅者：mca_smart_charge / mca_connector_antiburn / mca_strategy_buckchg
   ↓
（未发现任何处理 val==62 的代码）
```

## 2. 证据

### 2.1 store 不只是存储，还会广播

`mi_thermal_interface.mi_thermal_qos_level_store`（0x1920，148 字节）反汇编：

```asm
1920: ... 保存 callee 寄存器、栈保护
195c: bl   snprintf                  ; 把 buf 复制到本地 128 字节
196c: bl   simple_strtol             ; val = atoi(buf)
1970: str  w0, [sp, #4]              ; 存到栈上
1974: add  x2, sp, #0x4              ; x2 = &val
1978: mov  w0, #0x6                  ; block = 6
197c: mov  w1, #0x3e                 ; val   = 62
1980: bl   mca_event_block_notify    ; ← 广播！
```

同样的调用在 `thermal_board_sensor_temp_store`（0xad8）里**也出现一次**（0xb30），
参数完全相同 (6, 62)。→ 说明 62 是**通用的"热参数变化"事件**，而非 QoS 专用。

### 2.2 `mca_event_block_notify` 的参数语义

`mca_event.ko` 的 `mca_event_block_notify`（0xb4，140 字节）：

```asm
b4:  cmp  w0, #0x9
b8:  b.hi ec                          ; block > 9 → 直接返回
fc:  mov  x21, x1                     ; x21 = val
f8:  mov  x20, x2                     ; x20 = data
f0:  mov  w19, w0                     ; w19 = block
10c: mov  w1, w19                     ; printk("receive blocking event type=%u event=%lu", block, val)
114: bl   _printk
124: umaddl x0, w19, w8, x9           ; x0 = &g_mca_event_bnh[block]   (每项 72 字节)
130: bl   blocking_notifier_call_chain ; 标准内核通知链
```

签名即：**`(int block, unsigned long val, void *data)`**，block 限 0..9。

### 2.3 谁注册在 block 6

从各模块的注册调用点提取 block 参数：

| 模块 | 注册的 block |
|---|---|
| `mca_connector_antiburn` | 6, 9, 4 |
| **`mca_smart_charge`** | **7, 6** |
| `mca_strategy_buckchg` | 6 |
| `mca_business_charger_comp` | 1, 4, 5 |
| `mca_business_battery_comp` | 2 |
| `hl7603` | 7 |
| `mca_protocol_pd_class` | 8, 1 |

`mca_smart_charge` 的处理器 `mca_smart_charge_process_event`（0x1eb4）实测分支值：

```
cmp w20, #0x1   cmp w20, #0x2   cmp w20, #0x3   cmp w20, #0x29(41)   cmp w20, #0x36(54)
```

**62 不在其中** → 该处理器对 val=62 落入 default 分支（`20bc`，直接返回）。

### 2.4 全局搜索：没有任何模块比较 62

对全部 47 个 mca 家族 `.ko`（含 hl7603、qcom_adsp_pd_protocol）反汇编后搜索
`cmp wX, #0x3e`（62）：**命中 0**。

（自检：同一命令在 `mca_smart_charge.ko` 上能找到 5 处 `cmp w20, #0x2`，证明扫描有效。）

### 2.5 经验测试

向节点写入 `3`（原值 0）：

- 节点读回 3，保持 3 秒未被 mi_thermald 覆盖（说明 mi_thermald 仅在等级变化时写）
- dmesg 无任何 mca 事件相关反应
- 充电参数无变化（当时正在 19V / 8.4A 快充）
- 已还原为 0

## 3. 判断

**`mi_thermal_qos_level` 的写入确实会进入 mca 事件总线**（这是此前不知道的），
但：

1. 事件值 62 不被任何模块分支处理；
2. 同一个 (6, 62) 也被 `thermal_board_sensor_temp_store` 使用 → 是通用广播，非 QoS 专用；
3. 经验测试无可观测效果。

**因此：该值在本 build 中是一条"广播但无订阅者"的路径**，QoS 等级对系统行为没有可识别的影响。
这与 `mithermald-analysis.md` 的推断（QoS 在本机不生效）**一致，且从"推断"升级为"有直接证据"**：
不是"QoS 算出来没人用"，而是"值传到了总线上，但没有处理器接"。

## 4. 仍未解

- QoS 决策所用的温度源（`.bss` 全局 `0xd0d9c`，由另一线程维护）——未定位到具体传感器。
  相关旁证：`ambient_sensor_temp`(ABT-SENSOR) 读数约 5–6°C，低于 QoS 规则表最低档 25°C。
- `mca_event` 的 block 0..9 各自语义（哪类事件走哪个 block）未系统整理。
