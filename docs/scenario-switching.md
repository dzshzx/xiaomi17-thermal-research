# 场景切换链路：源码与运行时验证

本文记录PowerKeeper经`sconfig`驱动mi_thermald场景切换的链路与运行证据。

## 当前结论速览

**自动场景切换正常工作**，其通道是 **`sconfig`**：PowerKeeper 的 `SwitchProcessor.writeThermalId()`
写入场景 id，mi_thermald 解密对应 conf 覆盖 `decrypt.txt`。

完整链路：前台包 → `ForegroundGroupListener` 查 `mForegroundMap`（397 包 → 组号）
→ 13 维状态向量 → `ScenarioTree.traverse` → `writeThermalId()` → `sconfig`。

容易误认的是 `foreground_app_name`：它属 `ThermalLogManager`（混淆类 `Lu/r;`），
**只用于写日志**，不是切换通道。

运行时实证：系统**自行**切至 11（video）时，首段 `[VIDEO-SS-CPU0]` 的 SS 首档
1900800 / 2112000 与实测 p0/p6 **逐位吻合**。

`define` 语义（反编译 + 运行时双重确认）：**0 = 通配符**、98 = 要求激活、
99 = 要求空闲、97 = 未知/不适用；两者都命中时取 **id 较大**者。


`foreground_app_name` 写日志失败时的日志为 `powerSingle changed, write to thermal log fg app file failed!`，它与 `sconfig` 控制通道分别处理。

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

输出里 `Element list` 的 13 项与 `setting_dto` 的 listeners **顺序完全一致**：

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

dump 读数证实 define 语义：`Screen : 99`（灭屏）、`Camera : 99`（空闲）、`IEC : 99`（无外部电源）即 99 = 空闲/不适用。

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

### 3.2 匹配实测

FG=15、Screen=98 时命中 `id=7`（`class0~videochatOrCamera`，define `[15,0,98,99,…]` 精确匹配）；灭屏后 FG=15、Screen=99 无精确匹配，回落 `id=0`（normal），同期 `sconfig` 从 7 变为 0。这同时验证了 define 精确匹配、`0` 为通配、`SwitchProcessor` 把场景 id 写进 `sconfig`。

## 4. 对"日常降频"结论的影响

运行证据将场景输入与SS表输出连接起来：

- 场景**会**随前台应用自动切换，CPU 天花板随之变化；
- 前台应用和监听器状态共同影响场景选择，场景切换是动态过程；
- 但 `sconfig` 只是 mi_thermald 的**输入**，最终限频仍由该场景的 SS 表执行；
- QoS/Predict 链路在本机闲置（QoS 等级恒为 0，根因见 `qos-consumer.md`）。

## 5. 附带发现：两个此前未编目的热控参与者

logcat 里可见，二者均运行于 **system_server**（不属于 PowerKeeper）：

| 组件 | 位置 | 行为 |
|---|---|---|
| `SLM-SRV-SlaThermalGuard` | `com.xiaomi.NetworkBoost.slaservice.SlaThermalGuard`（`miui-services.jar` / `NetworkBoost.jar`） | 每 10 秒 `checktemp temperature=… temperature_average=… isPerformanceMode=false thermal_enable_slm=true` |
| `ThermalObserver` | services.jar | `Temperature control has been released.` |

**SLA = 网络加速服务（NetworkBoost）**中的温控守卫（SlaThermalGuard），按温度均值与 isPerformanceMode 行事。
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

## 7. 端到端验证

系统自行切到 video 场景（非干预）时，`sconfig`=11，`decrypt.txt` 首段为 `[VIDEO-SS-CPU0]`、21 段、4473 字节（即 `thermal-video.conf`），SS-CPU0/SS-CPU6 首档 1900800/2112000 与实测 `policy0`/`policy6` 的 `scaling_max_freq` 逐位吻合。场景会随使用自动变化，CPU 天花板是动态的。归档样本：`data/thermal-config/scene-sample-VIDEO.conf`。

### 7.1 三个场景的天花板对照（实测）

| 场景 | sconfig | SS-CPU0 首档 | SS-CPU6 首档 | 实测 p0/p6 |
|---|---|---|---|---|
| normal | 0 | 2745600 | 2668800 | 2745600 / — |
| class0~videochatOrCamera | 7 | 1670400 | 2112000 | — |
| **video（本次）** | **11** | **1900800** | **2112000** | **1900800 / 2112000** 通过 |

注：`cap` 取 SS 段 target 最大值（设备最凉时可达到的频率），实际运行值会因温度再降档。
