# mi_thermald 二进制分析（2026-10-05 02:20）

对象：`/system/vendor/bin/mi_thermald`（860232 字节，AArch64 PIE，**已 strip**）。
本次首次拿到**函数级符号**，并解出了趋势/预测与 QoS 决策的完整算法。

## 当前结论速览

- **符号已恢复**：二进制 strip 但含 `.gnu_debugdata`（XZ）→ 227 个函数符号；
  PIE 的 va == 文件偏移，可直接按符号地址 `objdump`。
- **趋势算法**：`calculate_temperature_trend` = 四点最小二乘 `(-3y0-y1+y2+3y3)/10`；
  置信度 = R²×100；阈值 ±200/±1000 mC/s → 5 个类别。
- **预测输入是系统属性** `vendor.thermal.predict_temp`（`%d,%d,%d,%d`），**本机为空**
  → 永远 fallback（取 `thermal_zone0` 当前值 ×4）→ 趋势恒 STABLE。
  ⚠️ 补充更正：趋势机制服务于 `qos_mode=0`；本机 `qos_mode=1` 走
  `calculate_qos_level_phase1`，**不查趋势**（见 `qos-consumer.md`）。
- **QoS 决策**：查表 `[temp_min, temp_max, headroom_min, headroom_max, qos_level]`，20B/条。
- **语义修正**：`qos_level` 是**限流强度**（0=不限、3=最强），与配置文件注释字面相反。
- **QoS 消费者**：见 `qos-consumer.md`——值确有消费者，但本机等级恒 0。

**未结案**：QoS 决策所用温度源（`.bss` 全局 `0xd0d9c`，另一线程维护）未定位到具体传感器。

---

## 1. 符号恢复（方法）

二进制无 `.symtab`，但保留了 `.gnu_debugdata`（3016 字节）——这是 **XZ 压缩的迷你调试段**。
解压后得到 10448 字节的 ELF，含 **227 个函数符号**（名+地址+大小）。

```
# 提取（脚本 scripts/extract_debugdata.py）
.gnu_debugdata (3016B, 头 fd377a585a00 = XZ) --lzma--> mi_thermald.debug (10448B)
# 导出符号表（scripts/dump_symbols.py）
地址    大小   名称
0xc0114  416  calculate_temperature_trend
0xbfe88  504  calculate_qos_level_by_temp_and_trend_predict
0xbfcf8  400  calculate_qos_level_by_temp_and_trend
0xbf9b4  836  calculate_qos_level_phase1
0xc2474  380  poll_and_update_predict
0xc1b80 1660  handle_qos_message_thread
0xa94dc 2500  headroom_sensor_init
0xa9ea0 3016  update_headroom_level
...
```

产物：`references/disassembly/mi_thermald.symbols`（完整 227 项）。
本机 PIE 的 `.text`/`.rodata`/`.data` **虚拟地址 == 文件偏移**，故 `objdump` 可直接按符号地址反汇编。

## 2. 趋势算法（已完整解出）

`calculate_temperature_trend(y0, y1, y2, y3)` → 写回 3 个全局量：`slope`、`confidence`、`trend_category`。

### 2.1 斜率 = 四点最小二乘

反汇编得到的数值式：`slope = (-3*y0 - y1 + y2 + 3*y3) / 10`
（代码里先算 `2*(-3y0 - y1 + y2 + 3y3)` 再 `/20`）
这正是 x=0,1,2,3 四点的最小二乘斜率（Σ(x-x̄)²=5，Σ(x-x̄)(y-ȳ)=(-3y0-y1+y2+3y3)/2）。
单位 = 每个采样间隔的温度变化，日志标注为 **mC/s**。

### 2.2 置信度 = R² × 100

```
ŷ_i = b + slope*i          (b = 均值 − 1.5*slope)
SS_resid = Σ(y_i − ŷ_i)²
R² = 1 − SS_resid / SS_total
confidence = (int)(R² × 100)
```
特例：当 `SS_total < 1e-6`（序列几乎恒定）时，令 `confidence = (|slope| < 1e-6) ? 100 : 0`。
（常量 `1e-6` 位于 `.rodata` 偏移 0x95c8，已读出；`100.0` 为立即数 0x4059…）

### 2.3 趋势分类（阈值 ±200 / ±1000 mC/s）

| slope (mC/s) | 类别 | 名称 |
|---|---|---|
| `> 1000` | 2 | RISING_FAST |
| `200 … 1000` | 1 | RISING_SLOW |
| `−200 … 200` | 0 | STABLE |
| `−1000 … −200` | 3 | FALLING_SLOW |
| `< −1000` | 4 | FALLING_FAST |

类别名与编号的对应是通过**引用日志字符串的分支**确认的（每个名称串只在对应分支被引用），
例如 `c201c: add x1, x1, #0x4cf` → `0x84cf` = `"Trend RISING_FAST …"`，位于 `trend==2` 分支。

## 3. 关键发现：预测的输入是一个系统属性，而它在本机为空

`poll_and_update_predict()` 反汇编要点：

```
property_get("vendor.thermal.predict_temp", buf, "0,0,0,0")
sscanf(buf, "%d,%d,%d,%d", &v1,&v2,&v3,&v4)      // 必须解析出 4 个整数
对每个 v:  if (v + 50000) >= 15681 (无符号)  → 判为越界
           日志 "predict prop out of range, fallback to sensor"
若越界/解析失败：
   v = 读 /sys/class/thermal/thermal_zone0/temp 的当前值，四个采样点都填它
   （若该值 <= -40000 → "sensor invalid, skip predict update"）
最后调用 calculate_temperature_trend(v1,v2,v3,v4)
```

**设备实测结果：**

| 属性 | 值 |
|---|---|
| `vendor.thermal.predict_temp` | **（空，未设置）** |
| `ro.boot.hwversion` | `2.9.0` |
| `thermal_zone0/type` | `cpullc-0-0`（fallback 读的就是它） |

属性为空 → `property_get` 返回默认 `"0,0,0,0"` → 四个 0 必判越界（`0+50000 ≥ 15681`）
→ **永远走 fallback**：四个采样点 = 当前 zone0 温度 → 斜率恒为 0、方差 0
→ **趋势恒为 STABLE，置信度 100%**。

> ⚠️ **更正（2026-10-05）**：本段表述不准确。温度趋势机制服务于 **`qos_mode=0`** 的
> `calculate_qos_level_by_temp_and_trend`；而本机 `qos_mode=1` 实际走的是
> **`calculate_qos_level_phase1`**，它读 `mi_thermal_qos_alpha_*` 节点、**不使用趋势**。
> 详见 `qos-consumer.md` 末节《QoS 等级恒为 0 的根因》。

~~**结论：本机 `qos_mode=1`（Predict 模式）实际退化为"纯温度查表"**~~，趋势预测机制没有输入，
其设计中的"升温提前限流"能力未被使用。这也回答了此前列为"未解"的预测算法问题——
算法本身已解出，但本机未启用。

关于越界判据：合法区间要求 `v ∈ [-50000, -34320)`（32 位有符号解释下即为
"把温度取负后落在 (34.3, 50.0]°C"）。默认值 0 因此天然被拒——这是拒识默认值的正常手段。

## 4. QoS 决策链（已解出）

`handle_qos_message_thread` 每个 tick 的流程：

```
temp_c = temp_milli / 1000          // 除 1000：magic 0x10624DD3，即 (x*0x10624DD3)>>38
base = calculate_qos_level_by_temp_and_trend(temp_c, headroom)          // 查表
if (confidence < 70) {  log "Trend confidence too low (%d%%)";  result = base; }
else 按趋势微调 result:
     STABLE(0)        → 不变
     RISING_SLOW(1)   → 仅当 slope>500 且 base==0 时置 1，否则不变
     RISING_FAST(2)   → min(base+1, 3)
     FALLING_SLOW(3)  → 仅当 slope<-500 且 base==3 时置 2，否则不变
     FALLING_FAST(4)  → max(base-1, 0)
写 mi_thermal_qos_level（仅当值变化时写 + 通知）
```

**查表函数 `calculate_qos_level_by_temp_and_trend`** 确认了配置文件的行格式：

```
每条 20 字节 = 5 个 u32:  [temp_min, temp_max, headroom_min, headroom_max, qos_level]
- temp_min == -1  → 不设下界；temp_max == -1 → 不设上界
- 匹配条件: temp_min <= temp_c < temp_max  且  headroom_min <= headroom <= headroom_max
- 自上而下第一条命中即返回；无命中 → 返回 0
```
与 `thermal-qos-parameters` 文件里的 `45 -1 -6 6 3` 等行**逐字段吻合**。

## 5. 重要语义修正：qos_level 是"限流强度"，不是"性能档"

配置文件的注释写着 `0: Lowest performance / 3: Highest performance`，但从规则表本身看**恰好相反**：

| 温度区间 | 规则给出的 qos |
|---|---|
| 28–30°C（最凉） | 0 |
| 30–33°C | 0 → 2（随趋势） |
| 35–38°C | 1 → 3 |
| 38–40°C | 2 → 3 |
| 40–43°C | 2 → 3 |
| **45°C 以上** | **3** |

温度越高、qos 越大；且趋势调整方向是 **RISING_FAST → +1（更限）**、**FALLING_FAST → −1（更松）**。
两处独立证据一致：

> **`qos_level` 的实际语义是"限流强度"：0 = 不限制，3 = 最强限制。**
> 配置注释中的 performance 描述会误导（若按"允许的性能档"理解才与注释相容，但字面相反）。

这解释了 §4 中"升温却提高 qos"的直觉冲突——不是矛盾，而是等级方向与注释相反。

## 6. 顺带确认的两件事

- **`ro.boot.hwversion = 2.9.0`**：不在 `thermal-region-map.conf` 的键里
  （该表只有 `2.11.x / 2.19.0 / 2.12.0 → gl`、`2.29.0 / 2.22.0 / 2.21.1 → ind`）
  → **独立印证了"回落到基础表、当前场景为索引 0（normal）"** 这一此前的结论。
- **二进制读取的属性全集**（11 个）中，以下为**空**：
  `vendor.thermal.predict_temp`、`vendor.thermal.performance.boost`、
  `vendor.thermal.brightness.bcl`、`vendor.sys.thermal.bcl.boot_completed`。
  已设置的：`persist.vendor.aes_whitebox.encrypt=true`（与场景文件的 16 字节分组加密吻合）、
  `persist.vendor.thermal.shutdown.bcl=true`、`persist.vendor.tracking.dfs=true`、
  `vendor.sys.thermal.data.path=/data/vendor/thermal/`。

## 7. 未解 / 待验证

1. **QoS 用的温度来自哪个传感器**：`handle_qos_message_thread` 从 `.bss` 全局 `0xd0d9c` 读取，
   由另一线程更新，未定位其传感器来源（`poll_and_update_predict` 的 fallback 用的是 `thermal_zone0 = cpullc-0-0`）。
2. **`mi_thermal_qos_level` 的消费者**：开源内核部分无该节点的引用；当前无进程持有它。
   因此"QoS 等级实际影响什么"未确认。
3. **QoS 是否真正生效**：本机 `mi_thermal_qos_level` 恒为 0，而按规则表在 43°C 时应为 3
   ——要么其温度源比 zone0 凉得多，要么该机制在本机未被驱动。**需实测验证**。

### 7.3 补充观测（02:20）

45 秒监视中 `mi_thermal_qos_level` 恒为 0，同期：

| 传感器 | 读数 |
|---|---|
| `thermal_zone0`（cpullc-0-0） | 38.4 – 41.8 °C |
| `quiet_therm` | 34.9 – 35.2 °C |
| `board_sensor_temp` | 33.6 °C |
| `battery` | 33.7 – 34.0 °C |
| **`ambient_sensor_temp` = ABT-SENSOR** | **5.1 °C**（thermal.dump 中记作 `ambient_temp 6278`） |

`thermal-qos-parameters` 的**最低温度档是 25 °C**（`25 28 …`）。若 QoS 采用的是 ambient/ABT 这一路，
则其读数（约 5–6 °C）**永远低于规则表下限 → 永不命中任何规则 → 等级恒为 0**，
与实测完全一致。

> 这仍是**假设**：§7.1 已说明 QoS 的温度来自另一个线程维护的 `.bss` 全局量，未定位其传感器。
> 但"存在一路读数远低于规则表下限" + "等级恒为 0" 两点是实测的，
> 二者共同指向 **QoS 机制在本机实际上不起作用**。

如果该结论成立，那么本机日常 CPU 限频的**唯一实际作用者就是 SS 表**（`decrypt.txt` 的
`[SS-CPU0]`/`[SS-CPU6]`），QoS/趋势/预测这一整套在链路上是闲置的。
