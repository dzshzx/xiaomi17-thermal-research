# mi_thermald 二进制分析

对象：`/system/vendor/bin/mi_thermald`（860232 字节，AArch64 PIE，**已 strip**）。
从`.gnu_debugdata`恢复了227个函数符号，并分析趋势/预测与QoS决策算法。

## 当前结论速览

- **符号已恢复**：二进制 strip 但含 `.gnu_debugdata`（XZ）→ 227 个函数符号；
  PIE 的 va == 文件偏移，可直接按符号地址 `objdump`。
- **趋势算法**：`calculate_temperature_trend` = 四点最小二乘 `(-3y0-y1+y2+3y3)/10`；
  置信度 = R²×100；阈值 ±200/±1000 mC/s → 5 个类别。
- **预测输入是系统属性** `vendor.thermal.predict_temp`（`%d,%d,%d,%d`），**本机为空**
  → 永远 fallback（取 `thermal_zone0` 当前值 ×4）→ 趋势恒 STABLE。
- 趋势机制服务于 `qos_mode=0`；本机 `qos_mode=1` 走 `calculate_qos_level_phase1`，不查趋势，因输入节点缺失恒返回 0（根因见 [qos-consumer.md](qos-consumer.md)「QoS 等级恒为 0 的根因」）。本机日常 CPU 限频的实际作用者是 SS 表（`decrypt.txt` 的 `[SS-CPU0]`/`[SS-CPU6]`），QoS/趋势/预测这一整套在链路上闲置。
- **QoS 决策**：查表 `[temp_min, temp_max, headroom_min, headroom_max, qos_level]`，20B/条。
- **`qos_level` 语义 = 限流强度**（0=不限、3=最强），与配置文件注释字面相反。

## 1. 符号恢复

二进制无 `.symtab`，但保留了 `.gnu_debugdata`（XZ 压缩的迷你调试段），解压后得到含 227 个函数符号（名+地址+大小）的 ELF。提取用 `scripts/frozen/extract_debugdata.py`，导出符号表用 `scripts/frozen/dump_symbols.py`，产物在 `references/disassembly/mi_thermald.symbols`。本机 PIE 的 `.text`/`.rodata`/`.data` 虚拟地址 == 文件偏移，故 `objdump` 可直接按符号地址反汇编。

## 2. 趋势算法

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

## 3. 预测的输入是一个系统属性，它在本机为空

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

合法区间要求 `v ∈ [-50000, -34320)`（32 位有符号解释下即为"把温度取负后落在 (34.3, 50.0]°C"），默认值 0 因此天然被拒。

本机 `vendor.thermal.predict_temp` 为空，`thermal_zone0/type` = `cpullc-0-0`（fallback 读的就是它）。属性为空 → `property_get` 返回默认 `"0,0,0,0"` → 四个 0 必判越界 → 永远走 fallback：四个采样点 = 当前 zone0 温度 → 斜率恒为 0、方差 0 → 趋势恒为 STABLE，置信度 100%。这条趋势链只被模式 0 使用，本机模式 1 不读它。

## 4. QoS 决策链（模式 0）

`handle_qos_message_thread` 在模式 0 下每个 tick 的流程：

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

## 5. qos_level 是"限流强度"，不是"性能档"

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

## 7. 未解

- QoS 所用温度（`.bss` 全局 `0xd0d9c`）的来源已缩小到 `board_sensor_*` 三者之一，具体字段未确认，见 [qos-consumer.md](qos-consumer.md)「仍未解」。
- `ambient_sensor_temp`（ABT-SENSOR）读数约 5–6 °C，低于 `thermal-qos-parameters` 最低温度档 25 °C。它是否是 QoS 温度源未证实；QoS 等级恒为 0 的根因是 phase1 输入节点缺失，与它无关。
