# Xiaomi 云控（CloudControl）机制

调查时间：2026-10-05。设备：Xiaomi 17（pudding），OS4.0.0.32.XPCCNXM。
所有结论基于设备上的实际文件、二进制与数据库，不含猜测的部分已明确标注。

## 当前结论速览

- **两套并行组件**：`com.miui.powerkeeper.cloudcontrol`（省电/性能/温控/刷新率）
  与 `com.miui.daemon.mqsas.cloudcontrol`（质量分析/日志采集）。
- **端点**：下发 `jupiter.sys.miui.com`（`/api/v4/detail/config` 等）；
  上报 `mqs-log.miui.com`（20+ 接口）、`port.sec.miui.com`。
- **云控位机制**：`/system_ext/bin/po_helper.sh`（明文）读 `persist.sys.perf_turbo_type` 位掩码
  → `bit10|bit6 = sys.po.cloud_enabled`、`bit8 = sys.po.lab_mode`。
  本机 `v=19`（bit0/1/4 置位）→ `cloud_enabled=0`（PerfObserve 云控关闭）。
- **本地落点**：`/data/system/cloud_control/cloud_control_cache.json`；
  PowerKeeper 的 `cloud_configure.db` / `user_configure.db` / `thermal.db`；
  `shared_prefs/Thermal.xml`（179 条场景决策表）。
- **温控与云控的交界**：`thermal_setting_is_cloud_control=false`、
  `thermal_setting_update_version` = ROM 版本、机型白名单不含 pudding、
  4 个 thermal 子模块的 md5 清单全为空（未下发）
  → **本机温控设置来自 ROM 内置，不是云端下发的**。云控实际生效的是省电/后台/刷新率类策略。
- `define` 语义：**0 = 通配符**、98 = 要求激活、99 = 要求空闲、97 = 未知。

**待验证**：`CLOUD_DIRECT_CTRL_MODE`（dex 中存在该常量，疑为"云端直接下发控制值"通道）。

2026-10-07复核：温控四个云模块仍为空，mi_thermald云配置目录为空；Joyose游戏加速的明文云配置含按场景的CPU上下限命令，见文末。


## 1. 云控的两套并行体系

MIUI/HyperOS 的云控由**两个独立组件**实现，各自有 manager / 数据库 / 上报通道：

| 组件 | 包路径（dex 命名空间） | 职责 |
|---|---|---|
| PowerKeeper 云控 | `com.miui.powerkeeper.cloudcontrol` | 省电/性能/温控/刷新率/后台 等策略 |
| MQSAS 云控 | `com.miui.daemon.mqsas.cloudcontrol` | 质量分析、日志采集规则、异常上报 |

涉及的类（从 `PowerKeeper.apk` 的 dex 字符串取出，**未反编译方法体**）：

```
com/miui/powerkeeper/cloudcontrol/CloudControlManager
                            /CloudFunctionConfig
                            /CloudUpdateReceiver
                            /CloudUpdateJobService
                            /CloudUpdateHideMode
                            /HttpUtils          ← 网络请求
                            /LocalUpdateUtils
                            /Constants /IUseCloud /AutoRegister
com/miui/daemon/mqsas/cloudcontrol/MQSCloudData
                             /CloudDataParser
                             /ICloudSyncListener
com/miui/daemon/mqsas/policy/CloudControlRuleManager
com/miui/daemon/hyperdevkit/control/CloudControl
```

## 2. 下发与上报端点

**配置下发主机：`jupiter.sys.miui.com`**（含 `intl` / `rus` / `preview` 变体）

```
/api/v4/detail/config          /api/v4/detail/config_common      /api/v4/detail/config_p
/api/ex/lastUseful             /api/open/device/writeBack        /api/v1/token
```

**数据上报主机：`mqs-log.miui.com` / `port.sec.miui.com` / `mqs-api.pt.miui.com`**

```
https://mqs-log.miui.com/v2/data/mqsUpload        https://mqs-log.miui.com/data/sensorUpload
https://mqs-log.miui.com/data/matrixUpload        https://mqs-log.miui.com/data/killProcessUpload
https://mqs-log.miui.com/data/bootEventUpload     https://mqs-log.miui.com/data/screenOnUpload
https://mqs-log.miui.com/mqsas/fileUpload         https://mqs-log.miui.com/mqsas/reachLimit
https://port.sec.miui.com/mqsas/ffu/checkUpgrade
```

## 3. 云控数据的本地落点

| 位置 | 内容 | 本机状态 |
|---|---|---|
| `/data/system/cloud_control/cloud_control_cache.json` | 窗口管理类云控缓存（版本 `20260912`） | 2908 B |
| `/data/data/com.miui.powerkeeper/databases/cloud_configure.db` | `GlobalFeatureTable`(43 条) + `cloudAppTable`(716 条) | **lastUpdated = 2026-10-05 01:22**（开机后刷新） |
| `/data/data/com.miui.powerkeeper/databases/user_configure.db` | `misc`(134 条) + `userTable`(527 条) | 含全部 `thermal_*` 键 |
| `/data/data/com.miui.powerkeeper/databases/thermal.db` | `thermal_duration`(69 条) + `ThermalInfo`(0 条) | 采集侧 |
| `/data/data/com.miui.powerkeeper/shared_prefs/cloud_data_sub_module_md5.xml` | **云控子模块清单（45 个）+ 各自 MD5** | 多数为空 |
| `/data/mqsas/cloud/*.json` | MQSAS 侧云控规则 | 2 个文件 |

### 3.1 云控子模块清单（关键）

`cloud_data_sub_module_md5.xml` 列出 45 个可云控的子模块，每个记录**已收到的版本 MD5**
（为空 = 该模块未从云端收到）。与温控相关的四项：

```
thermal_scenario_switch      （空）
thermal_config_path          （空）
thermal_common               （空）
thermal_collectors           （空）
```

同时 dex 中存在对应的 bucket 常量：`BUCKET_NAME_THERMAL_COMMON`、`BUCKET_NAME_THERMAL_CONFIG_PATH`、
`ASSETS_THERMAL_IPA_CONFIG_FILE`、`APPID_THERMAL` / `APPID_THERMAL_INTERNATIONAL`。

**即：云控温控的通道是存在的，但本机这 4 个模块均为空（未下发）。**

已收到下发的模块举例（有 MD5）：`PerfTurbo`、`fps_group_config`、`doze_whitelist_apps`、
`sleep_mode_cloud`、`clear_unactive_apps`、`app_list_controller`、`audio_active_control`。

## 4. 云控位机制：`persist.sys.perf_turbo_type`（完整解出）

`/system_ext/bin/po_helper.sh`（1224 B，shell 脚本，**明文**）实现了一个"云控位派生"逻辑，
由 init 在 `persist.sys.perf_turbo_type` 变化时触发（`perfobserve_read_cloud_bits` 服务）：

```sh
v=$(getprop persist.sys.perf_turbo_type)
if [ $(( v & 1024 )) -ne 0 ] || [ $(( v & 64 )) -ne 0 ]; then cloud=1; else cloud=0; fi   # bit10 | bit6
if [ $(( v & 256 )) -ne 0 ]; then lab=1; else lab=0; fi                                   # bit8
setprop sys.po.cloud_enabled "$cloud"
setprop sys.po.lab_mode "$lab"
```

**语义：`persist.sys.perf_turbo_type` 是一个位掩码，bit10|bit6 决定云控是否开启，bit8 决定实验模式。**
这是一个可直接观测、可枚举的云控开关载体。

**本机实测：`persist.sys.perf_turbo_type = 19`**（二进制 `10011`）

| 位 | 权重 | 是否置位 |
|---|---|---|
| bit0 | 1 | 是 |
| bit1 | 2 | 是 |
| bit4 | 16 | 是 |
| bit6 | 64 | 否 |
| bit8 | 256 | 否 |
| bit10 | 1024 | 否 |

→ `sys.po.cloud_enabled = 0`、`sys.po.lab_mode = 0`（与实测一致）。
**即：PerfObserve 这条云控路径在本机是关闭的。**

> 注：该脚本与 init.rc 内含**大段中文注释**，明确写出"云控【启动】路径 / 云控【关闭】路径"、
> 三源聚合唤醒（M/C/J）、以及"init 的 stop 会 SIGKILL 中断 PO 服务，故关闭走进程内 graceful 处理"等设计说明。
> 相关文件已归档：`data/cloud-control/po_helper.sh`、`com.xiaomi.perfobserve.rc`。

## 5. 温控与云控的交界面

### 5.1 明确写死为"非云控"

`user_configure.db` 的 `misc` 表中有两个直接回答问题的键：

```
thermal_setting_is_cloud_control          = false
thermal_system_ipa_config_is_cloud_control = false
thermal_setting_update_version            = OS4.0.0.32.XPCCNXM     ← ROM 版本号，而非云控版本
```

**含义：本机的温控设置（SS 表 / 场景文件 / IPA 参数）来自 ROM 内置，不是云端下发。**
`thermal_setting_update_version` 记录的是**系统版本**，说明这套设置在换 ROM 时才会更新。

### 5.2 场景配置的启用范围不含本机

```
thermal_scenario_config_enable        = true
thermal_scenario_config_enable_params = nuwa_cn;nuwa_gl;fuxi;marble
```

`params` 是**机型代号白名单**。`nuwa` / `fuxi` / `marble` 均为较早机型的代号，
**`pudding`（Xiaomi 17）不在其中** —— 与 §3.1 中 `thermal_scenario_switch` 为空互相印证。

同类键还有 `thermal_sptm_config_enable_params = thor;unicorn;mayfly`、
`thermal_videochat_config_enable_params = flame,lake,pond,…`（同样不含 pudding）。

### 5.3 IEC（电池温度触发的应用管控）—— 这是充电侧那条线

```
thermal_IECtest_config_enable         = true
thermal_IECtest_config_enable_params  = {"IECAll48Enabled":"false","IECMonitorEnabled":"true",
    "IECKillBatteryTemp":"44","IECKillSomeBackProBatteryTemp":"44","IECKillAllBackProBatteryTemp":"44"}
thermal_IECtest_config_enable_params2 = {"monitorSceneFunc":"101111011","IECTestScore":"4",
    "keepIECInterval":"7200000","allowedIECBatteryAvgTemp":"300","allowedIECBatteryTemp":"300",
    "IECScreenOffTimePeriod":"600000","IECScreenOffUpdateTime":"43200000","activityStateLevel":"14",
    "batteryMonitorEnabled":"false","uploadForStatsEnabled":"true","uploadForStatsConfigSwitchEnabled":"true",
    "boardSensorTempEnabled":"1","boardSensorTempValue":"40","boardSensorTempResetValue":"38",
    "boardSensorTempUpDiffValue":"1","boardSensorTempDownDiffValue":"1"}
```

- `IEC` 同时是**场景决策表里的一个监听器**（见 §6），也是电池温度阈值管控。
- 触发温度 **44°C**（`IECKillBatteryTemp`），板级传感器阈值 40°C（回滞 38°C）。
- `IEC` 在 `Thermal.xml` 场景向量中占第 9 位。

### 5.4 BCAS（电池充电自适应）

```
bcas_group = {"bcasSwitch":true,
  "mode_temp":"10:0:-10:-20", "mode_temp_gap":"2,2,2,2:-2,-2,-2,-2",
  "mode_battery_level":"5,2,-10:10,5,-10:15,10,1:50,25,1:60,35,1",
  "temp_aware_val":"9:2:1:0", "power_save_temp_mode_value":4}
```

dex 中的 `bcasconfig` 字段名（`mCurRealTempAwareVal` / `mUpTempModeThreshold` / `mDownTempModeThreshold`
/ `mTempModeThreshold` / `mPowerModeThreshold`）说明这是一套**基于温度与电量动态切换充电/省电模式**的机制。

## 6. 场景决策表（PowerKeeper 侧）—— 补上了"场景怎么切换"的最后一环

`shared_prefs/Thermal.xml`（23711 B）是 PowerKeeper 保存的**温控场景决策表**，四个键：

```
total        f6359b1db4b5c7dbb966c643089e4a1c     ← 云控版本指纹（MD5）
setting_md5  f3dc13685c6521b63f1a55699f03d54f     ← 设置 MD5
genApps      96a6705a8370c3c2b46b9e03b910f07e
apps         bd12c8579c4572e8cf33660096dbc02a
setting_dto  {…}                                  ← 15855 B，决策表本体
```

`setting_dto` 结构：`listeners`(13) + `processors`(2) + `scenarios`(179) + `modelName`。

### 6.1 13 个监听器（场景输入）

```
[ 0] ForegroundGroup      [ 1] TopActivity         [ 2] Screen
[ 3] SatelliteCall        [ 4] Camera              [ 5] FloatWindow_2
[ 6] SpecialForeground_4  [ 7] PowerMode           [ 8] IEC
[ 9] DemoPhoneMishow      [10] LowTempCharge       [11] SPTM_2
[12] ReverseChargeState
```

### 6.2 场景定义 = 13 维匹配向量

每条场景 = `id` + `scenario_name` + `define[13]`。取值语义（从数据分布推断）：
`99` = 通配（不关心），`98` = 需满足/激活，其余为具体枚举值。匹配自上而下。

```
id=0    normal          [0, 0, 0, 0, 0, 0, 0, 0, 0, 99, 0, 0, 0]
id=5    phone           [0, 0, 0,98, 0, 0, 0, 0,99, 99, 0,99, 0]
id=6    nolimits        [4, 0,98,99, 0, 0, 0, 0,99, 99, 0,99, 0]
id=7    class0          [5, 0,98,99, 0, 0, 0,99,99, 99, 0,99, 0]
id=9    arvr            [9, 0,98,99, 0, 0, 0, 0,99, 99, 0,99, 0]
id=10   navigation      [11,0,98,99, 0, 0, 0,99,99, 99, 0,99, 0]
id=11   video           [13,0,98,99, 0, 0, 0,99,99, 99, 0,99, 0]
id=15   camera          [7, 0,98,99, 0, 0, 0, 0,99, 99, 0,99, 0]
id=19   game/pubg/…     [3/6/10/12/16, 0,98,99, 0, 0, 0,99,99, 99, 0,99, 0]
id=27   LowTempCharge   [0, 0,99,99, 0, 0, 0,99,99, 99, 1, 0, 0]
```

**这些 `id` 与 `thermal-map.conf` 的场景索引、以及 `sconfig` 完全对应**
（0=normal、6=nolimits、7=class0、10=navigation、19=game/mgame、27=charge …）。

### 6.3 processors：把"组"映射到场景 id

```
CallSwitch → {game:[19,69,919,969], unperfromance:[64,960,65,…], yuanshen:[19,69,919,969],
              camera:[914,14], need_map:[…], callGame:[1602,702]}
Game       → {tgame:[19,69,919,969]}
```

四个数字是同一场景在不同前缀下的编号（19 普通 / 69 per- / 919 demo- / 969 …）。

### 6.4 组名 → 包名单（`user_configure.db::misc.thermal_group`，9325 B）

```
game       ← 40+ 款游戏（含 com.miHoYo.Yuanshen、com.tencent.tmgp.sgame …）
pubg       ← 4 款
game2      ← 20+ 款
class0     ← 150+ 个"低负载类"应用（淘宝/微信/浏览器/阅读器…）
navigation ← 百度/高德/Google Maps/PETAL 等
video      ← 80+ 视频类
camera     ← com.miui.gallery, com.android.camera
huanji     ← 换机类；arvr ← 仅 com.futuremark.dmandroid.application
```

以及 `thermal_camera_group_activities`（767 B，扫码类 Activity）——说明 `TopActivity` 监听器
是按**具体 Activity** 而非包名判定的。

### 6.5 写入路径：它想写 `foreground_app_name`，但节点不存在

PowerKeeper dex 中含完整路径：

```
/sys/class/thermal/thermal_message/foreground_app_name     ← 仅 1 处
/sys/class/thermal/thermal_message/sconfig
/sys/class/thermal/thermal_message/{boost,temp_aware,temp_state,flash_state,
                                    perf_status,balance_mode,charger_temp,screen_state,
                                    ipa_cdev_load,ipa_dump_info,display_status,
                                    therm_log_enable,torch_real_level}
thermal-global-mode      thermal-switch-socket      thermal-perfd-recv-client
```

> **更正（2026-10-05）**：下面的"闭环"推断有误——实际切场景走 **`sconfig`**，`foreground_app_name` 仅用于日志，链路**未中断**。见 `scenario-switching.md`。

**闭环至此完成：**

```
PowerKeeper 判定前台组(Thermal.xml + thermal_group)
   → 写入 /sys/class/thermal/thermal_message/foreground_app_name
   → mi_thermald 读取该节点 → 切换场景（解密对应 thermal-*.conf）
   → mi_thermal_interface 经 mca_smartchg_set_scene 通知 mca_smart_charge
   → SS 表生效
```

而**该内核节点在本机不存在**（`mi_thermal_interface.ko` 的字符串表中无 `foreground_app_name`；
DT 的 `thermal_message` 节点只定义了 `board-sensor`）→ PowerKeeper 的写入失败
→ mi_thermald 只能打印 `foreground package read failed` → **按应用切场景整条链在本机是断的**。

这与 mi_thermal_interface 依赖 mca_smart_charge、以及 `sconfig` 手动可用的现象全部自洽：
**自动切换断了，但手动写 `sconfig` 仍可强制场景。**

## 7. 采集侧：`thermal.db::thermal_duration`

CloudControl 不只是"下发"，也"上传"。`thermal.db` 的 `thermal_duration` 表记录
**每日设备停留在各温控档位的累计时长**，每日约 10:07 写一组：

| 日期 | 档数 | 合计 | 档位分布（小时） |
|---|---|---|---|
| 2026-09-28 | 10 | 24.07 h | 1:2.1 2:4.1 3:5.6 4:4.8 5:4.1 6:1.5 7:1.0 8:0.7 9:0.1 |
| 2026-09-29 | 10 | 23.94 h | 0:0.7 1:6.4 2:4.1 3:4.2 4:4.0 5:2.3 6:1.1 7:0.8 8:0.3 |
| 2026-09-30 | 10 | 24.04 h | 0:2.1 1:3.4 2:4.8 3:6.9 4:3.7 5:2.1 6:0.5 7:0.3 8:0.3 |
| 2026-10-01 | 13 | 24.04 h | 0:3.0 1:1.9 2:4.0 3:4.1 4:3.5 5:2.7 6:2.0 7:0.8 8:1.1 9:0.8 10:0.1 11:0.1 12:0.1 |
| 2026-10-02 | 10 | 24.07 h | 0:2.0 1:4.3 2:3.9 3:4.0 4:4.1 5:3.5 6:1.1 7:0.5 8:0.5 9:0.3 |
| 2026-10-03 | 6 | **0.89 h** | 10:0.7 11:0.1 …（当天设备处于实验/重载状态） |
| 2026-10-04 | 10 | 16.05 h | 0:0.4 1:3.3 2:2.5 3:1.9 4:2.6 5:3.1 6:1.1 7:0.8 8:0.5 |

字段：`column0`=时间戳、`column1`=档位、`column2`=时长(ms)、`column5`=标签(均为 `other`)。
档位即 §6 的场景 id（观察到 0–13）。

**含义**：设备把"一天里有多少时间落在哪个温控档"上报云端。这是温控行为的量化回传，
也是云端能据此调整（若该机型在云控白名单内）的数据基础。

## 8. 本机实际状态汇总（截至 2026-10-05 02:30）

| 项 | 值 | 判读 |
|---|---|---|
| 云控配置最后更新时间 | `2026-10-05 01:22`（开机时） | 云控通道**活跃**，会定期拉取 |
| `persist.sys.perf_turbo_type` | `19` | bit6/bit8/bit10 均 0 |
| `sys.po.cloud_enabled` | `0` | PerfObserve 云控**关闭** |
| `sys.po.lab_mode` | `0` | 实验模式**关闭** |
| `thermal_setting_is_cloud_control` | `false` | 温控设置**不来自云控** |
| `thermal_system_ipa_config_is_cloud_control` | `false` | IPA 配置**不来自云控** |
| `thermal_setting_update_version` | `OS4.0.0.32.XPCCNXM` | 跟随 **ROM 版本** |
| `thermal_scenario_config_enable_params` | `nuwa_cn;nuwa_gl;fuxi;marble` | 机型白名单**不含 pudding** |
| `cloud_data_sub_module_md5` 的 4 个 thermal 模块 | 全空 | 温控云控模块**未下发** |
| `foreground_app_name` 内核节点 | **不存在** | 自动场景切换**链路中断** |
| `sconfig` | `-1`（未设置） | 手动强制场景可用 |

**结论：本机温控完全由 ROM 内置配置驱动，云控通道虽在运行但未接管温控。**

云控在本机**实际生效**的是省电/后台/刷新率一类策略（`cloud_configure.db` 中 43 条特性、
`cloudAppTable` 716 条应用策略、以及已下发的 `PerfTurbo`/`fps_group_config`/`doze_whitelist_apps` 等模块），
**不包含 CPU 频率/温控档位**。

## 9. 未解 / 待验证

1. **`setting_dto` 的 `define` 取值语义**：`98` / `99` 之外的**具体数值**如何与监听器状态对应，
   未从代码确认（本节据数据分布推断 99=通配、98=需激活）。需反编译 `CloudFunctionConfig` 或
   `ThermalScenarioValue` 才可定论。
2. **PowerKeeper 是否真的尝试写 `foreground_app_name`**：dexe 里有该路径字符串，
   但未确认调用点与触发条件（可能受 §8 的白名单门控）。
3. **`CLOUD_DIRECT_CTRL_MODE`**：dex 中存在该常量，疑为"云端直接下发控制值"通道，未解。
4. **`processors` 中 969 / 960 / 914 / 1602 等编号** 的含义未逐一对应到场景名。
5. 云控白名单（`..._enable_params`）中的代号是**机型**还是**区域+机型**组合，未确证。

> 本次调查全程只读：未修改任何云控配置、未写 `sconfig`、未改任何数据库。
> 归档产物见 `data/cloud-control/`。

---

# 场景匹配算法与 `define` 语义（2026-10-05，反编译确认）

上一节 §9.1 把 `define` 取值语义标为"推断"。本节用 **MT 的 smali 读取**（权威解码）确认了算法与语义。

> 工具注记：先用自写的 dexutil 包装器读，`describe()` 把 `const/4` 的操作数渲染错了
> （字节 `12 02` 被读成 "v0, 2"，实际是 "v2, 0"），据此推出的"key=1 回退分支"是**错的**。
> 换 MT 的 smali 后语义立刻自洽。**结论：机器解码要用权威工具，自建解码器只做交叉验证。**

## 1. 建树：按 define 原值，无归一化

`ScenarioManager$ScenarioTree.addScenario(ScenarioDTO)`：

```smali
id     = dto.getID()
defines = dto.getDefine()          # List<Integer>，13 个
node   = this.mRoot
for (Integer d : defines) {
    v = node.children().getOrDefault(d, null)
    if (v == null) { v = new ScenarioNode(); node.children().put(d, v); }
    node = v
}
node.setId(id)                     # 叶子存场景 id
```

每个 define 值原样作为树的子键。**不存在 98→1 / 99→2 之类的改写。**

## 2. 匹配：双分支树遍历，取较大 id

`ScenarioTree.traverse(ScenarioNode node, int depth)`：

```smali
if (node == null) return Integer.MIN_VALUE
if (node.children().isEmpty()) return node.getId()          # 叶子 = 场景 id

state = ThermalScenario.mElements[depth]                    # 该维监听器当前状态
r1 = traverse(node.children().getOrDefault(Integer(state), null), depth + 1)
r2 = traverse(node.children().getOrDefault(Integer(0),     null), depth + 1)
return Math.max(r1, r2)
```

两个分支：
- **分支一**：按**监听器当前状态**精确匹配
- **分支二**：固定走 **key = 0** 的子树

因此：**`define` 里的 `0` 是通配符**（无论监听器当前是什么状态都能命中 key-0 分支），
而其它数值（含 98/99）都是**必须精确相等**的要求值。两者都命中时取 **id 较大者**。

## 3. `define` 取值语义 (observed)

| 值 | 含义 | 依据 |
|---|---|---|
| **0** | 通配（不关心该监听器） | traverse 显式走 key-0 分支 |
| **98** | 要求该监听器**激活/成立** | `CameraListener.onSmartScenarioChanged` 在标志位**置位**时返回 98 |
| **99** | 要求该监听器**空闲/不适用** | `CameraListener.initCurrentState()` 与 `ScreenListener` 的默认值；`VideoChatListener` 在前台**不**属于视频通话类时返回 99 |
| **其它** | 监听器具体状态值 | 如 `ForegroundGroup=11` 对应 navigation；`Screen=98` 即亮屏 |

例：`id=6 nolimits [4,0,98,99,0,0,0,0,99,99,0,99,0]`
= ForegroundGroup=4 且 亮屏(98) 且 卫星通话=99 且 IEC=99 且 演示机=99 且 SPTM=99，其余不关心。

## 4. `CLOUD_DIRECT_CTRL_MODE` 已定性：与温控无关

上一节把它列为"疑为云端直接下发控制值的通道"（§9.3）。反编译后**假设不成立**：

它是 `Lcom/miui/powerkeeper/statemachine/DebugLabelSetting` 的一个 **`private final int`**，
构造器里赋值为 **2**，与 `SECRET_CODE_CTRL_MODE`(1)、`DEFAULT_CTRL_MODE`(0) 并列；
同类的还有 `CLOUD_DIRECT_VALUE_MAX_LENGTH = 0x18`(24)。

该类的云控键为 `label_content`、`label_content_secret_code`、`gpio_regulator_debug`、`ramdump_debug`，
另有 `MI_TEST_PKG = "com.jtom.userprobation"` —— 这是一个**调试标签/诊断开关**机制
（云端可给白名单机型下发标签内容、GPIO regulator 调试、ramdump 调试），

**`CLOUD_DIRECT_CTRL_MODE = 2` 只表示"标签内容由云控直接下发"这一来源枚举，不是热控通道。**

---

## 2026-10-07复核：温控仍无云下发，游戏加速的CPU上下限为明文云配置

证据见[data/cloud-control/20261007](../data/cloud-control/20261007/README.md)。全程只读。

### 1. 温控

- mi_thermald的云端配置目录`/data/vendor/thermal/config/`为空。
- PowerKeeper的`thermal_scenario_switch`、`thermal_config_path`、`thermal_common`、`thermal_collectors`四个子模块MD5仍为空；`PerfTurbo`、`fps_group_config`有MD5。
- 本机温控表仍来自ROM内置加密配置（解码见[strategy-engineering.md](strategy-engineering.md)）；mi_thermald把当前场景明文写在`/data/vendor/thermal/decrypt.txt`。

### 2. Joyose游戏加速

- `teg_config.db`中的booster_config（版本2026042801）为明文JSON，不需要解密。`teg_config_pref.xml`记录最近一次拉取为2026-10-06 13:45，更新间隔字段为780。`SmartP.db`中另有2026090401版本，但其booster_config为延迟加载，库内没有场景命令。
- 场景命令中的`glk#`串含CPU上下限，`MA`/`MM`的两个数依次对应cluster0和cluster6（`clusterList=[0,6]`）。共提取143条，涉及默认配置及31组按游戏/游戏类别的覆盖。
- 默认前台场景（scene 10001）：进入时`MA=2745600,1958400`，结束时`MA=3513600,4185600`、`MM=384000,768000`。
- 本页之外记录过MSM请求中Prime 4185600、cluster0 2745600等取值，这两个默认值与之相同，是这些请求来源的候选。尚未在打开/退出游戏时同时观察MSM请求，未作归因。

### 3. 边界

- `glk`命令由Joyose解释执行，本轮没有追踪它最终写入的节点；MA/MM的上下限含义依据取值判断。
- 已安装游戏的应用名单和本机使用记录保留在设备副本中，不入库。
