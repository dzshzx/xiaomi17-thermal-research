# 场景切换链路：完整验证与一处重要更正（2026-10-05）

本文修正此前一个**错误结论**，并给出经运行时验证的完整链路。

## 当前结论速览

**自动场景切换正常工作**——此前"本机不可用 / 链路中断"的结论**是错的**，
根因是错把 `foreground_app_name` 当成切换通道（它属 `ThermalLogManager`，仅用于**写日志**）。

实际通道是 **`sconfig`**（PowerKeeper `SwitchProcessor.writeThermalId()` 写入）。
完整链路：前台包 → `ForegroundGroupListener` 查 `mForegroundMap`（397 包 → 组号）
→ 13 维状态向量 → `ScenarioTree.traverse` → `writeThermalId()` → `sconfig`
→ mi_thermald 解密对应 conf 覆盖 `decrypt.txt`。

最强证据：03:25 系统**自行**切至 11（video），首段 `[VIDEO-SS-CPU0]` 的
SS 首档 1900800 / 2112000 与实测 p0/p6 **逐位吻合**。

`define` 语义（反编译 + 运行时双重确认）：**0 = 通配符**、98 = 要求激活、
99 = 要求空闲、97 = 未知/不适用；两者都命中时取 **id 较大**者。

> ⚠️ 此前记的"99 = 通配、98 = 需激活"是错的，本段已更正。

---

## 0. 更正：自动场景切换**并未中断**

此前（`daily-thermal.md` 与 `cloud-control.md`）记有：

> "内核节点 `foreground_app_name` 在本机不存在 → PowerKeeper 写入失败 → **按应用切场景整条链是断的**"

**该结论错误。** 依据是三条实测证据（见 §2、§3）：

1. PowerKeeper 的 `ThermalService` **正在运行**，13 个监听器全部注册，场景引擎持续工作；
2. 它是通过 **`sconfig`** 切场景的，**不是** `foreground_app_name`；
3. 设备实测 `sconfig` 随场景变化（观测到 7 → 0），与 `dumpsys` 报告的场景号一致。

**错误的根源**：把 `foreground_app_name` 当成了切换通道。反编译后确认那是
`ThermalLogManager`（混淆类 `Lu/r;`）用于**写日志**的节点（失败日志原文：
`powerSingle changed, write to thermal log fg app file failed!`），与场景切换无关。
而 `SwitchProcessor.writeThermalId()` 写的是 `sconfig`——那个节点是存在的。

## 1. 完整链路（已验证）

```
① 前台应用
   ↓ ForegroundGroupListener 用 mForegroundMap 查包名 → 组号(1..16)
② 13 维状态向量 mElements[]
   ↓ ScenarioTree.traverse 按 define 向量匹配 → 场景 id
③ SwitchProcessor.writeThermalId(id) → 写 thermal_message/sconfig
   ↓
④ mi_thermald 读 sconfig → 解密对应场景 conf → 覆盖 /data/vendor/thermal/decrypt.txt
   ↓
⑤ [SS-CPU0]/[SS-CPU6] 表生效 → cpu_limits → freq_qos → scaling_max_freq
```

## 2. 运行时证据：`ThermalService` 的 dump

PowerKeeper 的 `ThermalService`（TAG `ThermalLogService`）支持 dumpsys，可直接观察：

```
dumpsys activity service com.miui.powerkeeper/.thermal.ThermalService
```

输出（节选）：

```
<<< Current Scenario >>>
current ScenarioName: 0
Element list :
    ForegroundGroup : 15      TopActivity : 97        Screen : 99
    SatelliteCall : 99        Camera : 99             FloatWindow_2 : 99
    SpecialForeground_4 : 2   PowerMode : 99          IEC : 99
    DemoPhoneMishow : 99      LowTempCharge : 0       SPTM_2 : 99
    ReverseChargeState : 99
```

`Element list` 的 13 项与 `setting_dto` 的 listeners **顺序完全一致**：

| # | 监听器 | 实现类 |
|---|---|---|
| 0 | ForegroundGroup | ForegroundGroupListener |
| 1 | TopActivity | TopActivityListener |
| 2 | Screen | ScreenListener |
| 3 | SatelliteCall | SatelliteCallListener |
| 4 | Camera | CameraListener |
| 5 | FloatWindow_2 | FloatWindowListener2 |
| 6 | SpecialForeground_4 | SpecialForegroundListener4 |
| 7 | PowerMode | PowerModeListener |
| 8 | IEC | IECListener |
| 9 | DemoPhoneMishow | DemoPhoneMishowListener |
| 10 | LowTempCharge | LowTempChargeListener |
| 11 | SPTM_2 | SPTMListener2 |
| 12 | ReverseChargeState | ReverseChargeStateListener |

**这直接证实了 define 语义的推导**：`Screen : 99`（灭屏/不适用）、`Camera : 99`（空闲）、
`IEC : 99`（无外部电源）—— **99 = 空闲/不适用**；`SpecialForeground_4 : 2` 是具体状态值。

## 3. 匹配实测：define 向量与真实状态逐项吻合

### 3.1 组号语义（由 `mForegroundMap` 导出，397 个包）

| 组号 | 组名 | 包数 | 示例 |
|---|---|---|---|
| 5 | class0（低负载类，最大组） | 152 | com.taobao.taobao, com.sina.weibo |
| 4 | evaluation（跑分类） | 65 | com.antutu.ABenchMark, com.ludashi.benchmark |
| 13 | video | 52 | tv.danmaku.bili, com.youku.phone |
| 3 | game | 46 | com.tencent.tmgp.sgame |
| 10 | game2 | 23 | com.tencent.lolm, com.tencent.tmgp.cod |
| 11 | navigation | 22 | com.baidu.BaiduMap, com.autonavi.minimap |
| 15 | videochat | 17 | com.tencent.mm, com.tencent.mobileqq |
| 1 | huanji（换机） | 10 | com.miui.huanji |
| 6 | pubg | 4 | com.tencent.tmgp.pubgm |
| 7 | camera | 2 | com.android.camera, com.miui.gallery |
| 9 | arvr | 1 | com.futuremark.dmandroid.application |
| 14 | demo | 1 | com.xiaomi.mihomemanager |
| 16 | yuanshen 等 | 2 | com.miHoYo.Yuanshen, com.tencent.nrc |

完整映射归档：`data/cloud-control/thermal_group_map.txt`（397 条）。

### 3.2 观测到的两次匹配

| 观测 | 实际状态 | 命中场景 | 依据 |
|---|---|---|---|
| 03:16 | FG=**15**、Screen=**98** | `id=7` = `class0~videochatOrCamera` | define `[15,0,98,99,…]` 精确匹配 |
| 03:19 | FG=15、Screen=**99** | `id=0` = `normal` | 无精确匹配 → 走 key-0 通配分支 |

同期 `sconfig` 读数：**7 → 0**，与场景 id 一致。

**这条对照同时验证了三件事：**

1. define 向量的精确匹配语义（FG=15 且 Screen=98 → id 7）；
2. `0` 是通配符（FG=15 + Screen=99 无精确命中时回落 normal）；
3. `SwitchProcessor` 确实把场景 id 写进了 `sconfig`。

## 4. 对"日常降频"结论的影响

此前结论（SS 表是唯一实际限频者）**不受本次更正影响，反而被加强**：

- 场景**会**随前台应用自动切换，CPU 天花板随之变化；
- 因此"设备认为你在干什么"是一个**真实且动态**的因素，而非此前以为的固定 normal；
- 但 `sconfig` 只是 mi_thermald 的**输入**，最终限频仍由该场景的 SS 表执行；
- QoS/Predict 链路在本机仍闲置（`vendor.thermal.predict_temp` 为空，见 `mithermald-analysis.md`）。

## 5. 附带发现：两个此前未编目的热控参与者

排查过程中在 logcat 发现，二者均运行于 **system_server**（不属于 PowerKeeper）：

| 组件 | 位置 | 行为 |
|---|---|---|
| `SLM-SRV-SlaThermalGuard` | `com.xiaomi.NetworkBoost.slaservice.SlaThermalGuard`（`miui-services.jar` / `NetworkBoost.jar`） | 每 10 秒 `checktemp temperature=… temperature_average=… isPerformanceMode=false thermal_enable_slm=true` |
| `ThermalObserver` | services.jar | `Temperature control has been released.` |

**SLA = 网络加速服务（NetworkBoost）**中的温控守卫，按温度均值与 isPerformanceMode 行事。
`thermal_enable_slm` 不是系统属性（`getprop` 为空），应为代码内常量。

## 6. 附：机型特性开关

`ThermalFeatureConfig.getDefaultEnabledFeature()` 经
`miui.os.HyperOSCustFeatureResolve.getBoolean("thermal_%s_enabled")` 查询按机型配置的特性。

- `ro.mi.os.custfeatureresolve = true`（特性系统启用）
- 数据：`/product/etc/cust_features/`、`/mi_ext/product/etc/cust_features/`
- 本机 `device_features.xml` 中 5 个热控特性**均为 true**：

```
thermal_pwm_90hz_enabled                  true
thermal_fifty_battery_temp_popup_window_enabled  true
thermal_ninety_fps_thermal_limit_enabled  true
thermal_cgame_qq_intent_enabled           true
thermal_cgame_wechat_intent_enabled       true
```

## 7. 端到端实时验证（03:25 观测）

在排查过程中，设备**自行**完成了一次完整的场景切换，留下了全程可核对的一次观测：

| 观测项 | 值 | 对照 |
|---|---|---|
| `sconfig` | **11** | 基础表索引 11 |
| `decrypt.txt` 首段 | **`[VIDEO-SS-CPU0]`** | 索引 11 → `thermal-video.conf` |
| `decrypt.txt` 段数 / 大小 | 21 段 / **4473 字节** | 与 §3 遍历记录 `11\|VIDEO-SS-CPU0\|4473\|21\|1900800\|2112000` **逐项一致** |
| 表 `SS-CPU0` 首档 | **1900800** | = 实测 `policy0/scaling_max_freq` |
| 表 `SS-CPU6` 首档 | **2112000** | = 实测 `policy6/scaling_max_freq` |

```
sconfig=11   p0=1900800   p6=2112000
[VIDEO-SS-CPU0] target 首档 1900800   [VIDEO-SS-CPU6] target 首档 2112000
```

**这是链路的最强证据**：一个**非我方干预**的、由系统自身驱动的场景切换，其
`sconfig` 值、被解密的场景文件身份（首段名 + 段数 + 字节数）、以及 SS 表首档，
**全部与实测频率逐位吻合**。

同时它证明：场景**确实会随使用自动变化**（此前观测到 7→0，本次为 11），
因此 CPU 天花板是**动态**的。归档样本：`data/thermal-config/scene-sample-VIDEO.conf`
（md5 `448a12e6a5ea7adac9855547bf1cfa83`，4473 字节）。

### 7.1 三个场景的天花板对照（实测）

| 场景 | sconfig | SS-CPU0 首档 | SS-CPU6 首档 | 实测 p0/p6 |
|---|---|---|---|---|
| normal | 0 | 2745600 | 2668800 | 2745600 / — |
| class0~videochatOrCamera | 7 | 1670400 | 2112000 | — |
| **video（本次）** | **11** | **1900800** | **2112000** | **1900800 / 2112000** ✓ |

注：`cap` 取 SS 段 target 最大值（设备最凉时可达到的频率），实际运行值会因温度再降档。
