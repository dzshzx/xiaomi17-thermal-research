# QoS 等级的消费者追踪（第 2 项，2026-10-05）

> ⚠️ **本节结论已于同日被推翻并更正**，见文末《更正：QoS 值有真实消费者》。
> 先前写的"广播但无订阅者"是**错的**——根因是我用 `cmp wX, #0x3e` 搜索，
> 而实际指令是 `cmp x1, #0x3e`（64 位比较），因此漏掉了全部 4 个处理器。

问题：`mi_thermal_qos_level` 由 mi_thermald 写入，但**谁读它**？此前（`mithermald-analysis.md` §7）
把它列为未解，因为开源内核无引用、也没有进程持有该节点。

## 当前结论速览

本文由**三段依次追加**组成，编号各自从 1 开始，请以本速览为准：

1. **QoS 值确实有消费者**（第一段的"广播但无订阅者"**是错的**）。
   事件 `(block=6, val=62)` 被 4 个 mca 模块的 `*_thermal_notifier_*` 处理器接收，
   载荷被当作**温度**：`mca_smart_charge` `/100` → `board_temp`（0.1°C）、
   `mca_connector_antiburn` `/1000`、`mca_strategy_buckchg` `/100`、`mca_strategy_fg_comp` `/100`。
   实测：写 `mi_thermal_qos_level` = 2500 → `smart_charge/board_temp` 立即 = 25。
   错因：用 `cmp wX, #0x3e` 搜索，而实际指令是 64 位 `cmp x1, #0x3e`，漏掉了全部 4 个处理器。

2. **但 `qos_level` 恒为 0**——计算环节坏了：本机 `qos_mode=1` 走
   `calculate_qos_level_phase1`，它需读 `mi_thermal_qos_alpha_enable` / `mi_thermal_qos_alpha_value`
   两个节点，而它们在 `mi_thermal_interface.ko` 中**根本不存在**（"alpha" 出现 0 次）
   → open 失败 → 返回 0。
   副作用：4 个充电模块的板温字段被周期性置 0，直到 `board_sensor_temp` 写入刷新。

3. **结论**：计算坏了，但广播与消费都是好的。日常限频的实际作用者仍是 SS 表，与 QoS 无关。

> 下行正文含三段完整推理与实测，另有 `cmp w/x` 的方法学教训。

---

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

---

# 更正：QoS 值有真实消费者（2026-10-05，同日）

上文"广播但无订阅者"的结论**错误**。追查后找到了完整且**经实测验证**的消费路径。

## 1. 我为什么会错

前文写"全部 47 个 mca 模块中搜索 `cmp #0x3e`：命中 0"。
但那次搜索的模式是 `cmp\s+w[0-9]+, #0x3e`（32 位）。

实际指令是 **`cmp x1, #0x3e`** —— 对 notifier 回调的 `unsigned long val` 参数做 **64 位**比较。
换成 64 位模式后，**4 个模块全部命中**：

```
mca_smart_charge      : cmp x1, #0x3e  @ 0x2188
mca_connector_antiburn: cmp x1, #0x3e  @ 0x0a64
mca_strategy_buckchg  : cmp x1, #0x3e  @ 0x3e40
mca_strategy_fg_comp  : cmp x1, #0x3e  @ 0x3f8c
```

教训：搜索反汇编里的立即数比较时，必须同时覆盖 `cmp wN` 与 `cmp xN` 两种宽度。

## 2. 四个处理器做同一件事：把事件载荷当温度

四者结构完全相同：

```asm
cmp  x1, #0x3e            ; if (val != 62) return 0
b.ne <return>
ldrsw x8, [x2]            ; x8 = *data        ← 事件载荷
<mul + asr 魔数除法>       ; x8 /= 100 或 1000
str  w8, [x0, OFFSET]     ; 存入模块私有结构体
```

| 模块 | 处理函数 | 除数（魔数→移位） | 存入偏移 | 单位 |
|---|---|---|---|---|
| `mca_smart_charge` | `smart_charge_thermal_notifier_cb` | `/100`（0x51EB851F»37） | drv+804 | **0.1 °C** |
| `mca_connector_antiburn` | `connector_antiburn_thermal_notifier_event` | **`/1000`**（0x10624DD3»38） | drv+132 | 1 °C |
| `mca_strategy_buckchg` | `strategy_buckchg_thermal_notifier_cb` | `/100` | drv+52 | 0.1 °C |
| `mca_strategy_fg_comp` | `strategy_fg_thermal_notifier_cb` | `/100` | drv+1048 | 0.1 °C |

**所以事件 62 的语义是"温度广播"，载荷是毫摄氏度**（与 `board_sensor_temp` 节点单位一致）。

## 3. `mca_smart_charge` 那一路已被完全追踪并实测

偏移 804 的字段经函数边界确认是 **`board_temp`**：

| 地址 | 函数 | 操作 |
|---|---|---|
| 0x7d4 | `mca_smartchg_set_board_temp`（**导出符号**） | 写（直接写，无除法） |
| 0x814 | `mca_smartchg_get_board_temp`（**导出符号**） | 读 |
| 0x3250 | `update_smart_bypass_temp_section` | 读（决定 `smart_bypass` 档位） |
| 0x278 | `smart_charge_sysfs_show` | 读（sysfs 暴露） |

**sysfs 节点存在**：`/sys/class/xm_power/charger/smart_charge/board_temp`

链路：

```
mi_thermald 写 mi_thermal_qos_level
  → mi_thermal_interface.mi_thermal_qos_level_store()
  → mca_event_block_notify(6, 62, &value)
  → smart_charge_thermal_notifier_cb:  board_temp = value / 100
  → update_smart_bypass_temp_section 读取 board_temp → smart_bypass 档位
```

### 3.1 实测证据（四组）

**① 被动观测**：`board_temp` 与 `board_sensor_temp` 严格成正比 ÷100

```
board_temp=410   board_sensor_temp=41023   → 41023/100 = 410  ✓
board_temp=407   board_sensor_temp=40761   → 40761/100 = 407  ✓
board_temp=402   board_sensor_temp=40277   → 40277/100 = 402  ✓
```

**② 主动写入**：向 `mi_thermal_qos_level` 写值，`board_temp` 立即跟随

```
写前                  board_temp=407
echo 2500 > mi_thermal_qos_level
  t+1s                board_temp=25       ← 2500/100 = 25  ✓
echo 0 > mi_thermal_qos_level
  t+1s                board_temp=0        ← 0/100 = 0      ✓
```

**③ 自恢复**：`board_temp` 随后续 `board_sensor_temp` 写入自动刷新回真实板温
（数秒内从 0 回到 402~403）。说明该字段不是持久状态，而是"最后一次写入的板温"。

**④ 反向确认**：把 `board_sensor_temp` 原值写回，`board_temp` 立即变为该值/100。

## 4. 修正后的结论

1. **QoS 值确实被消费** —— 路径：事件 (6,62) → 4 个充电模块 → 各自的板温字段。
2. 但它的**语义是"温度"而非"等级"**：`mi_thermal_qos_level` 与 `board_sensor_temp`
   共用同一事件与同一套处理器，载荷都被当作毫摄氏度。
3. 因此 `mi_thermald` 写入的 QoS 等级（0–3）会被解释为 0–3 毫摄氏度，
   经 `/100` 后得到 **0**（0.0 °C），使四个模块的板温字段被置 0，
   直到下一次 `board_sensor_temp` 写入刷新。
4. 这看起来是**两个不同语义的写入者共用了一个事件编号**。
   （这是观察到的行为；是否有意为之无法从二进制判断。）

## 5. 由此产生的实用结论

- `board_temp` 是**可读可写**的实际生效量：`/sys/class/xm_power/charger/smart_charge/board_temp`
- 影响面：`update_smart_bypass_temp_section` → `smart_bypass` 档位（旁路充电的温度门槛）
- 设置方式：向 `/sys/class/thermal/thermal_message/board_sensor_temp` 写**毫摄氏度**
  （如 40.0 °C 写 `40000`）
- **不要**用 `mi_thermal_qos_level` 改板温——单位同为毫摄氏度，写小值（如 3）会把它置 0

## 6. 仍未解

- QoS 决策所用温度源（`.bss 0xd0d9c`，另一线程维护）——仍未定位到具体传感器。
  旁证未变：`ambient_sensor_temp`(ABT-SENSOR) ≈ 5–6 °C，低于 QoS 规则表最低档 25 °C。
- `mca_event` 的 block 0–9 语义（本次已确定 block 6 = 温度广播，其余仅列出注册者）：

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

---

# QoS 等级恒为 0 的根因（2026-10-05，收口）

前文确认了 QoS 值的去向（事件 6/62 → 板温）。这里补上**为什么它恒为 0**。

## 1. 结论

```
mi_thermald::handle_qos_message_thread
  qos_mode = 1
    → calculate_qos_level_phase1()                 ← 模式 1 走这一条
       → open("/sys/class/thermal/thermal_message/mi_thermal_qos_alpha_enable")
          → 打开失败：该节点在本 build 中不存在
       → 返回 0
    → write_qos_to_sysfs(0)                        ← 因此 mi_thermal_qos_level 恒为 0
```

**QoS 的失效不是"没有消费者"，而是"它的输入节点缺失，导致算出来的永远是 0"。**

## 2. 证据

### 2.1 三个模式的分配

`handle_qos_message_thread` 中（`w25` = qos_mode）：

```asm
c1f58: cmp  w25, #0x2
c1f60: b.hi  c1f78
c1f9c: cmp  w25, #0x2
c1fa0: b.eq  c1fb4        ; w25 == 2 → calculate_qos_level_by_temp_and_trend_predict
c1fa4: cbnz w25, c1fc4    ; w25 != 0 → calculate_qos_level_phase1
c1fa8:                    ; w25 == 0 → calculate_qos_level_by_temp_and_trend
```

配合 `thermal-qos-config` 的 `qos_mode=1` → 实际走 **`calculate_qos_level_phase1`**。

### 2.2 phase1 依赖 alpha 节点

`calculate_qos_level_phase1` @0xbf9b4 反汇编（字符串已解析）：

```asm
bfa0c: adrp x0, 9000
bfa10: add  x0, x0, #0x42a     ; = 0x942a
bfa14: mov  w1, wzr            ; O_RDONLY
bfa1c: bl   __open_2           ; open("/sys/class/thermal/thermal_message/mi_thermal_qos_alpha_enable")
bfa2c: tbnz w0, #31, bfa7c     ; fd < 0 → 错误路径
...
bfa7c: (错误路径)
bfa9c: ldrb w8, [x26, #3300]
bfaa0: tbnz w8, #0, bfae0
bfaa4: mov  w23, wzr           ; 返回 0
```

另一处引用 `0x7121` = `/sys/class/thermal/thermal_message/mi_thermal_qos_alpha_value`。

### 2.3 这两个节点在本机不存在，且模块也不创建

| 检查 | 结果 |
|---|---|
| `mi_thermald` 中引用 | `mi_thermal_qos_alpha_enable` **1 次**、`mi_thermal_qos_alpha_value` **1 次** |
| `mi_thermal_interface.ko` 中 `alpha` 出现次数 | **0** |
| 该模块提供的 QoS 节点 | 仅 `mi_thermal_qos_level`（`dev_attr_mi_thermal_qos_level`） |
| 设备实际节点 | `/sys/class/thermal/thermal_message/` 下**无** `mi_thermal_qos_alpha_*` |

**即：调用方（mi_thermald）期待这两个节点，提供方（mi_thermal_interface.ko）根本没有实现它们。**

### 2.4 实测吻合

`mi_thermal_qos_level` 在多次观测中恒为 0，即使 `board_sensor_temp` 处于 QoS 规则表的有效区间：

```
board_sensor_temp = 38638 (38.6 °C)   ← 规则表在 [38,40) 档应给 2 或 3
mi_thermal_qos_level = 0
```

按 §2.2 的路径，返回 0 是必然结果。

## 3. 对前文两处表述的修正

| 前文表述 | 修正 |
|---|---|
| `mithermald-analysis.md`："qos_mode=1（Predict 模式）实际退化为纯温度查表" | **不准确**。温度趋势（`calculate_temperature_trend` / `vendor.thermal.predict_temp`）服务于**模式 0** 的 `calculate_qos_level_by_temp_and_trend`；而模式 1 走 `calculate_qos_level_phase1`，**根本不查趋势**，而是读 alpha 节点 |
| `qos-consumer.md` 首版："广播但无订阅者" | 已更正为"有订阅者（4 个模块当温度用）"，并补充本节：**值为 0 是因为 phase1 的输入缺失** |

综合起来，QoS 这条链在本机的真实状态是：

| 环节 | 状态 |
|---|---|
| mi_thermald 计算 QoS 等级 | **失效**（phase1 输入节点缺失 → 恒 0） |
| 写 `mi_thermal_qos_level` | 照常执行（写 0） |
| 事件 (block 6, val 62) 广播 | 照常执行 |
| 4 个模块消费该值当板温 | **生效**，但拿到的总是 0 |

即：**QoS 的"计算"坏了，"广播"和"消费"都是好的。**
副作用是四个充电模块的板温字段会被周期性置 0（直到 `board_sensor_temp` 写入刷新，见前文 §3.1 实测）。

## 4. 仍未解

- `.bss 0xd0d9c` 的赋值来源已定位：`other_sensor_temp_thread` 读
  `board_sensor_other_temp` / `board_sensor_charge_temp` / `board_sensor_temp` 三者之一后
  `ldr w0, [x24, #76]` 传入 setter（setter @0xc0080：写全局 + 置标志 + `pthread_cond_signal`）。
  **具体是三者中的哪一个字段（offset 76）未逐条确认**；三者当前读数为
  38638 / 44255 / 38638，均落在 QoS 规则表范围内，故无法靠数值区分。
- `mi_thermal_qos_alpha_*` 节点的**预期语义**（"alpha" 平滑系数？）未知——
  它们在这份固件里没有实现，也无从观察。
