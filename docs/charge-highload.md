# 目标：充电时仍能跑高频高负载（调查）

## 当前结论速览

tdie来源只交还充电，CPU/GPU按体感曲线继续；电池来源默认同样保留曲线，FUSE_CPU_KEEP=0时撤回运行侧。隔离分支通过，真实保险丝/re-arm全路径验收保持开放。
候选身份、已完成的充电/开关/GPU测试与待办统一见[safety-audit.md](safety-audit.md)。

以下为故障发生时的取证与建议，保留过程；控制解耦不等于各部件热状态彼此独立。

## 原始问题调查

> 用户目标：**边充电边跑高负载时，CPU 仍要保持高频率**。
> 结论：当前**做不到**，主因是模块自身的三处设计问题，**不是 LMH**。
> 证据：`data/charge-highload/`。

## 症状（实测）

充电 + 8 线程持续满载时，CPU 上限在 1.3~1.7GHz 与 3.6GHz 之间**来回摆**，约 1.5~6 分钟一个周期。

```
p0max: 1324800 / 1555200 / 1670400 / 3628800 ...   （反复）
lmh0/lmh6: 全程 3628800 / 4608000                  （LMH 根本没限！）
```

**关键判据**：被压在 1.3~1.5GHz 时，`lmh0/lmh6` 显示**不限** —— 说明限频的不是 LMH，
而是 `nolimit=0` 之后接手的**工厂 SS 表**。

## 因果链（实测闭环）

```
re-arm              → charge_bypass（撤销全部充电热控）→ 快充
   ↓ 54s~3min
CP die 冲到 95°C    → fuse trip: tdie >=950
   ↓
runtime_release     → nolimit=0 → 工厂 SS 表 → CPU 被压到 1.3~1.7GHz
charge_original     → 充电回工厂热控（300mA）→ CP 凉、电池降
   ↓
batt ≤ 43.0°C 持续 120s → re-arm → 回到开头
```

实测日志（`trip_cycle.log`）：

```
18:41:16 re-arm: batt=376 tdie=420 held 120s
18:41:18 charge: bypass (batt=375)          ← 撤销充电热控，全速充
18:42:12 fuse trip: tdie 855>=850           ← 54 秒后又过热
18:44:40 re-arm: batt=406 tdie=475 held 120s
18:44:42 charge: bypass
18:47:44 fuse trip: tdie 855>=850
18:54:41 re-arm
18:58:59 fuse trip: tdie 970>=950
19:04:35 re-arm
19:06:09 fuse trip: tdie 955>=950
```

当天累计 **9 次** fuse trip。

### 插电本身不触发

对照组：**只插电、不加负载**时 `mode=ARMED`、`p0max=3628800`、`p6max=4608000` 全程不发限
（`charge_load.csv` 的 IDLE 段 30/30 样本）。所以触发条件是"**充电 + 持续高负载**"的叠加。

## 三处设计问题

### A. `tdie` 保险丝连带撤销了 CPU 曲线（主因）

```sh
runtime_release; RT_ACTIVE=0; RT_DESC="fuse"   # nolimit=0 + CPU cdev 归零 → 交还原厂
charge_original
```

`tdie` 是**充电泵（CP）**的温度（`/sys/class/xm_power/cp_master/tdie`），它被**充电**加热，
不是被 CPU 加热。但触发时把 **CPU 曲线一起撤了** → CPU 落到工厂表 1.3~1.7GHz。

而工厂表比模块曲线**严得多**：模块曲线在你配置下 51°C 以下完全不限；
工厂表 45°C 就给 1324800。**撤掉 CPU 曲线反而更保守**，且与"保护充电泵"无关。

### B. `REARM_TEMP=430` 在充电时天然达不到

re-arm 要求 `batt ≤ 43.0°C` 且 `tdie ≤ 75°C` 持续 120 秒。
但**充电时电池常驻 44~46°C** → 只能等充电被热保护压到接近 0（`ibus=5mA`）才降下来。
这期间 CPU 一直卡在 1.3~1.7GHz。

实测：19:04:35 那次能 re-arm，是因为充电已被热保护压到 300mA、电池降到 41.8°C。
**正常快充状态下永远等不到。**

### C. `charge_bypass` 让循环自我维持

re-arm 后立刻 `charge_bypass`（撤销**全部**充电热控）→ 全速充 → CP 54 秒后就又过热。
于是 trip↔re-arm 循环不停。这既是 A/B 的放大器，本身也让充电体验变差。

## 建议的改法（待确认）

| # | 改动 | 理由 | 对目标的效果 |
|---|---|---|---|
| 1 | **tdie 跳闸只撤充电曲线，保留 CPU 曲线** | CP die 由充电加热；CPU 曲线按体感调，自己会管 CPU 热 | **直接解决**：充电时 CPU 保持模块曲线（<51°C 不限频） |
| 2 | **re-arm 只依赖触发它的那个条件**：tdie 触发看 `tdie ≤ TDIE_REARM`；batt 触发才看 `batt ≤ REARM_TEMP` | tdie 降得快（几秒），电池在充电时降不下去 | 消除"充电时永久卡住" |
| 3 | （可选）`charge_bypass` 改为保留温和充电上限，而非撤销全部 | 避免 re-arm 后立刻再过热 | 减少循环、充电更稳 |

改 1+2 之后，预期：**充电 + 满载时 CPU 上限由模块曲线决定**（<51°C 不限），
CP die 过热只影响充电速度，不再拖累 CPU。

> 注意：改 1 之后，CP die 过热不再有 CPU 侧联动。若用户希望"CP 过热时 CPU 也退让"，
> 应作为**独立可选开关**，而不要默认绑在一起。

## 顺带更正的前期结论

- "充电时 CPU 被 LMH 限制" —— **错**。实测充电+满载时 `lmh0/lmh6` 显示不限，
  限频来自工厂表；LMH 只在**不充电**的纯满载下才成为约束（Tj 93~94°C）。
- "抬高 `dynamic_tj` 无效" —— 该测试**无效**（写入 1 秒内被 mi_thermald 改回 95000）。
  更正见 `lmh-hardware-limit.md`。
