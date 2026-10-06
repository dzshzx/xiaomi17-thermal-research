# GPU 热控与可选曲线

> 目标：查清 GPU 侧被压频的机制、原厂策略与可控杠杆，判断是否值得纳入模块。
> 方法与 CPU 侧一致：**设备实测 + Xiaomi 开源仓库互证**（两条路）。

## 当前结论速览

2026-10-05当前候选已包含GPU曲线。578MHz上限和后续零档已真机验证（分别6/6命中），显示数字由用户确认；详见[safety-audit.md](safety-audit.md)。下面的25秒未回写等结果是特定观测窗口，模块仍每轮重写；其他控制方是否压住最终上限需单独检查。


- GPU 频率上限由**冷却设备**决定，有两路且等价叠加：`type=gpu`（内核 `qti_devfreq_cdev.c`）
  与 `type=kgsl`（专有 kgsl 驱动）。生效值 = **两者的较严者**，与 CPU 侧 `min(FREQ_QOS_MAX)` 同构。
- **`state` 就是频率档位序号**：`state 0 = 1200MHz`（满频），逐档降到 `state 17 = 160MHz`。
  与 `gpu_available_frequencies` 一一对应，18 档全部实测核对过。
- **原厂策略很激进**：体感 35°C 起就把 GPU 压到 826MHz（满频 1200MHz），40°C 压到 578MHz。
  即**上限在正常体温下就已经低于硬件满频**，与 CPU 侧同一套路。
- **放得开**：直接写 `cur_state` 立即生效；实测 25 秒内（体感 39.7→41°C）**没有被 mi_thermald 抢回**。
- **但日常未必是瓶颈**：非游戏负载下 GPU 只跑 160-382MHz，离上限还远；
  把负载加到 20 路原生合成+编码才逼到 826MHz。**真正会撞上限的是游戏和图形密集应用。**
- **binding 与否取决于热状态**：凉爽态（体感 39.7°C）重载会想要 826MHz，撞上原厂给的 578MHz；
  高温态（45°C）全系统先慢下来，同一负载只想要 <=382MHz，上限给多少都用不上。
- **场景层比温度层更狠**：`cgame` 场景把上限**钉死**在 461MHz（`trig 15000` 恒真），
  `navigation` 钉 646MHz，`class0`（浏览器等）钉 902MHz。这几个才是游戏里真正吃到的上限。

## 2026-10-06共享节点复核

持续观察中的36个GPU较低上限样本，全部在附近原厂MONITOR-GPU/CLASS0等日志中找到同state决策；mi_thermald持type=gpu节点可读写FD。此节点由qti_devfreq_cdev的一条QoS请求和单个cur_state承载，模块与原厂共用它，不是每个写入者独立占一条请求。它强支持原厂场景输出与模块重写之间的短暂状态改写，逐次write/setter调用仍待闭环。

本机probe将OPP Hz按ceil除1000构建内部表，DEV_PM_QOS请求为kHz；外部max_gpuclk及模块曲线为Hz。Perf另有GMU max_freq_mhz入口，当前-1，不能据该入口存在归因本次回落。指令、时间关联及单位见[module-runtime-observation.md](module-runtime-observation.md)末尾控制节点章节。

## 机制（源码 + 实测互证）

### 两路冷却设备

| 冷却设备 | type | 来源 | 施加方式 |
|---|---|---|---|
| `cooling_device36`（编号每次开机变） | `gpu` | 内核 `drivers/thermal/qcom/qti_devfreq_cdev.c` | `dev_pm_qos_update_request(DEV_PM_QOS_MAX_FREQUENCY, freq_table[state])` |
| `cooling_device34`（编号每次开机变） | `kgsl` | 专有 kgsl 驱动（不在开源仓库） | 同上语义，叠加 |

源码依据（`qti_devfreq_cdev.c`，popsicle-w-oss 分支）：

```
#define DEVFREQ_CDEV_NAME "gpu"
...
freq = cdev_data->freq_table[state];
dev_pm_qos_update_request(&cdev_data->qos_max_freq_req, freq);
...
devfreq_cdev->max_state = freq_ct - 1;          /* 档位数 = OPP 数 - 1 */
thermal_cooling_device_register(DEVFREQ_CDEV_NAME, devfreq_cdev, &devfreq_cdev_ops);
```

设备树侧同一件事（`canoe-thermal.dtsi`）：

```
qcom,devfreq-cdev {
        compatible = "qcom,devfreq-cdev";
        qcom,devfreq = <&msm_gpu>;
};
```

即：**冷却设备 `state` -> `freq_table[state]` -> GPU 的 `DEV_PM_QOS_MAX_FREQUENCY` 请求**。
`freq_table` 取自 GPU 的 OPP 表（降序），所以 `state` 越大频率越低。

### 实测 state 对照（冷却设备 -> 真实上限）

| state | 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14 | 15 | 16 | 17 |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| `max_gpuclk` (MHz) | 1200 | 1100 | 1050 | 1000 | 902 | 826 | 726 | 646 | 578 | 500 | 461 | 422 | 382 | 342 | 282 | 222 | 191 | 160 |

- 两个冷却设备写哪一个都生效，**结果是较严者**：先写 `gpu=7`（646）再写 `kgsl=5`（826），上限停在 646。
- 直接写 kgsl 的 `thermal_pwrlevel` **无效**（被冷却设备的 QoS 请求压过），只能走冷却设备或 `max_gpuclk`。
- 硬件：`gpu_model = Adreno840v2`（Adreno 840 v2），`num_pwrlevels = 18`。

## 原厂策略（normal 场景，`/data/vendor/thermal/decrypt.txt`）

```
[MONITOR-GPU]
algo_type   monitor
sensor      VIRTUAL-SENSOR-FORMULA     # 与 CPU 侧同一个五方位体感
device      gpu
polling     1000
trig        35000 37000 40000 45000 47000 50000
clr         33000 35000 38000 43000 45000 48000
target      5     6     8     11    13    15
```

| 体感(°C) | 35 | 37 | 40 | 45 | 47 | 50 |
|---|---|---|---|---|---|---|
| 冷却设备 state | 5 | 6 | 8 | 11 | 13 | 15 |
| GPU 上限 | 826 | 726 | 578 | 422 | 382 | 222 |

`monitor` 段的 `target` 是**冷却设备档位**（与 CPU 侧 `ss` 段是频率不同，见 `thermal-verify.md`）。
迟滞照旧：升档看 `trig`、跌回看 `clr`。

## 场景层（实测，`sconfig` 对照）

场景表里的 `MONITOR-GPU` 各场景差得很远，且多数用 `trig 15000`（恒真）**直接钉死**：

| 场景 | sconfig | target | 实测 `cur_state` | 实际上限 |
|---|---|---|---|---|
| normal | 0 | 5/6/8/11/13/15 | 5（体感 36.6°C） | 按体感 826MHz |
| nolimits | 6 | 3（但 `trig 51000` 达不到） | **0** | **1200MHz（不施加）** |
| class0 | 7 | 4（`trig 15000` 恒真） | 4 | **902MHz 钉死** |
| navigation | 10 | 7（恒真） | 7 | **646MHz 钉死** |
| cgame | 700 | 10（恒真） | 10 | **461MHz 钉死** |
| mgame | 19 | 5（恒真） | 5 | 826MHz 钉死 |
| class0 全表（`scenes/`） | 各种 | 3-15 | | 4/5/6/7/8/10/12/13/15 |

两条要点：

1. **`trig 15000` 是"恒真"写法**：阈值 15°C 永不跌破，等于无条件施加该档位。
   所以 `cgame`（游戏）和 `navigation`（导航）这类场景的 GPU 上限**与温度无关**。
2. **`nolimits` 之所以等于全开**，不是因为它的 target 低，而是它的 `trig 51000` 在正常温度下
   **永不触发** -> mi_thermald 从不施加 -> `cur_state` 留在默认 0 -> 1200MHz。
   这与 DDR 段"阈值不可达"是同一种现象（见 `thermal-verify.md` 3.3）。

## 实测证据

三个观察，都用 `scripts/gpu_load.sh`（纯 Android 原生负载，见下）在设备上取得。

### 1. 上限可写、可保持（机制可用）

- 写 `type=gpu` 冷却设备的 `cur_state` **立即生效**（`max_gpuclk` 同步变化），
  不需要重启，也不需要停掉原厂服务。两个冷却设备写哪个都生效，结果是较严者。
- 把 `state 8`（578MHz）改成 `0`（1200MHz）后连续观察 25 秒、体感 39.7 -> 41.0°C：
  `cur_state` 全程稳定在 0，**mi_thermald 没有回写**，GPU 频率自由升到 826MHz。
- 但**场景切换会立即改写**（换场景 = 换表 = 换 target），所以模块若要做必须**每轮重写**，
  不能只写一次。这与 CPU 侧"曲线要持续持有"是同一个道理。

### 2. 上限 binding 与否取决于热状态（关键，也是本轮最大的实验难点）

| 实验 | 体感 | 施加上限 | 负载 | gpuclk 结果 | 读数 |
|---|---|---|---|---|---|
| A | 39.7°C | 放开 1200MHz | 20 路合成 + 3 路编码 | 峰值 826 / 众数 826 MHz | 负载**想要** 826MHz |
| B | 43.6°C | 578MHz | 同上（标称） | 峰值 382 / 众数 160 MHz | 同标称负载只要 382 |
| C | 45°C | 1200 -> 578 -> 1200 -> 422 | 同上 | avg/peak = 229/282、240/342、270/342、202/222 | **上限全程不 binding** |

- **A 是"原厂上限确实会限频"的间接证据**：凉爽态下负载想要 826MHz，而原厂在该温度
  （`target 8`）只给 578MHz -> 会把负载压住。注意这是**推断**：A 那一次上限是被放开的，
  没有同温直接对照。
- **B/C 说明高温态上限不 binding**：同一份标称负载只想要 <=382MHz，给 1200 也用不上。
  原因是**全系统先慢下来**——CPU 侧降频、编解码与内存带宽竞争，负载生成能力先掉，
  GPU 需求随之下降。所以"越热越没需求"。
- **实验难点（如实记录）**：顺序对照被温度漂移污染 —— B 的起始体温已被 A 抬到 43.6°C，
  两段负载强度不可比。C 是"同一负载内阶梯改上限"的干净设计，但只能在已经慢下来的 45°C 跑。
  **要拿到直接的 binding 证据，需要先让设备凉下来**（静置降温），再在同一段负载内切换上限；
  或者改用真实游戏做负载。

### 3. 日常其实离上限很远

`gpu_clock_stats` 的长期累计显示：**前四档（1200/1100/1050/1000MHz）使用时间恒为 0**，
历史主力档是 826 / 578 / 342MHz 一带 —— 这台机器**从来没有需要过满频**。
相册、相机预览、录屏这类负载全程 < 500MHz。

判读：**GPU 侧放宽的收益面比 CPU 侧窄**（只对游戏与图形密集应用有意义），
而且由于"越热越没需求"，收益集中在**设备还凉、正在打游戏**的那段时间。
## Debian 侧能不能当负载源（可用性探测，结论：不能）

本想用 Linux 工具环境（Debian）出 GPU 负载（glmark2 / vkmark 之类），实测走不通，
记录判据以免重复踩：

| 探测项 | 结果 | 说明 |
|---|---|---|
| `/sys/class/kgsl/kgsl-3d0/*` | 可读 | Debian 就是宿主内核，`/sys` 直接可见 |
| `open("/dev/kgsl-3d0", O_RDWR)` | **成功**（uid 0） | 必要时可直接 ioctl 驱动 GPU |
| `/dev/dri/renderD128` | 存在，但 `DRIVER=msm_drm`、`OF_NAME=qcom,mdss_mdp`、`OF_COMPATIBLE=qcom,sde-kms` | 这是**显示控制器**的渲染节点，不是 Adreno |
| Adreno 的渲染节点 | **不存在** | 本机 GPU 只通过 KGSL（`/dev/kgsl-3d0`）访问，不经 DRM |
| Debian 里加载 Android GLES/VK/OpenCL | **不可行** | `libGLESv2_adreno.so` / `libOpenCL_adreno.so` 是 bionic 二进制，glibc 加载器无法解析其依赖 |
| Debian 里执行 Android 二进制 | **不可行** | 见下 |

关于"从 Debian 执行 Android 原生程序"这条路，实测细节：

- `ln -s /proc/1/root/system /system` 之后，**简单程序确实能跑**（`/system/bin/getprop` 正常输出）；
- 但 `screencap` / `screenrecord` 链接失败：bionic linker 的 **namespace 配置**
  （`/linkerconfig/ld.config.txt`）无法在 guest 内重建，先是 `libmisight.so` / `libdolbyeffect.so`
  找不到，加 `LD_LIBRARY_PATH` 后又出现符号错配
  （`_ZTVN7android21SurfaceComposerClient11TransactionE` 等）。
- 结论：**跨 rootfs 执行 Android 二进制只能应付无依赖的小工具**，走不通系统级 GPU 负载。

因此 Debian 侧唯一"真 GPU 负载"的路子是**直接 ioctl `/dev/kgsl-3d0` 提交 IB**：
需要 KGSL UAPI 结构体定义，且提交畸形的 IB 有 **GPU hang 风险**（本机是日常机，未做）。
现阶段不划算：Android 原生负载已经够用，见下。

## 工具：`scripts/gpu_load.sh`

设备端执行（需 root）。纯 Android 原生负载，无 WebGL、不占前台：

```sh
sh scripts/gpu_load.sh -s 40 -n 20 -r 3          # 重载 40 秒，只采样
sh scripts/gpu_load.sh -s 40 -n 20 -r 3 -c 0     # 同上，并把 GPU 上限放开到 1200MHz
sh scripts/gpu_load.sh -s 40 -n 20 -r 3 -c 8     # 同上，上限钉 578MHz（对照组）
```

- `-n` 路 `screencap`（GPU 合成/回读）+ `-r` 路 `screenrecord`（GPU 合成 + Adreno 硬编）；
- `-c STATE` 期间覆盖 `type=gpu` 冷却设备的 `cur_state`，**退出自动还原**（trap）;
- 节点全部按 `type`/特征动态解析，不写死编号（编号每次开机都会变）；
- 证据是 **`gpu_clock_stats` 起止差值**（每档累计 jiffies），不是瞬时读数 ——
  瞬时 `gpuclk` 会漏掉跑过的高档位；
- 输出：`/data/local/tmp/thermal_work/gpu/gpu_load_<时间戳>.{log,csv}`。
- 本轮原始证据已归档 `data/gpu-probe/`（含被淘汰的对照组与原因）。

注意：别用 `pkill -f` 之类**子串**匹配去清理它（会误杀自己的 shell）；
脚本内部用 `pkill -x`（精确进程名）。若进程被 `kill -9`，trap 不会执行，
`cur_state` 会停在覆盖值，需要手动还原。

## 待办与判断

1. **是否纳入模块**：GPU 侧机制清楚、杠杆可用、写入可持续，技术上是可行的；
   但收益面窄（只对游戏/图形密集应用有意义），且与 CPU 侧共享体感公式。
   建议：**先做成可选开关**（默认关），与 CPU 曲线解耦。
2. **必须覆盖场景钉死值**：`cgame`(461MHz)/`navigation`(646MHz)/`class0`(902MHz) 才是游戏里的真实天花板，
   模块若只按温度施加，会被场景表压得更低 —— 这与 CPU 侧"场景决定台阶"是同一问题。
3. **未实测**：真实游戏下的对照（本次用原生合成负载代替）。需要一个能持续跑高 GPU 占用的应用。
   更关键的是**先降温再做同温对照**：本轮顺序对照被温度漂移污染，只在 45°C 拿到干净结论。
4. **未做**：KGSL 直投 IB 负载（风险见上）；GPU 侧迟滞（原厂有 trig/clr，模块侧仍无）。
