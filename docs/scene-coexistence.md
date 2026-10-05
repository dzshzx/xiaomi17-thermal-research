# Scene（com.omarea.vtools）与模块的分工边界

> 目的：划清 Scene 与模块的边界。**先结论：交集在温控，不在调度** —— 详见下方速览。
> 取证：本机实测（Debian 共享挂载 + MT MCP + shell）+ APK 字符串。

## 当前结论速览

Scene 与模块的交集在**温控**这一层，不在调度。它具备两套能力：

- **温控组（与模块正面冲突，须二选一）**：
  1. **整套替换温控表** —— 自带 4 档 `miui-thermal/{cool,danger,extreme,pro}`，
     每档 98 个加密 `.conf`。经字节级比对，**`cool` 档就是原厂 `/odm/etc` 表本身**
     （95/98 逐字节相同），其余三档是重写的模板化表且体积远小。
     部署时**删除重建 `/data/vendor/thermal`**、改属主、清模式标记。
  2. **写死模块的核心节点** —— 性能模式脚本把 `thermal_message/cpu_nolimit_temp`
     写成 **49500**（模块写 51000），并 `hide_value` 伪造若干节点（含 `msm_performance`）。
  3. **接管充电限流** —— `charge_limit_ma=22000`、`bypass_power`。
- **调度组（可以交给它）**：FAS 帧感知调度、WALT 调参、core_ctl、cpuset、每应用模式。
  组内都不碰温控节点，交给它没有冲突。

**分工可以成立，但前提是显式关掉 Scene 的"温控组"**；"把调度交给它"这句话若照字面执行，
会把温控一起交出去。

**当前实测状态：温控组全部未启用** —— `/data/vendor/thermal/config/` 为空、
无 `thermal.current.ini` 标记、`cpu_nolimit_temp` 仍是模块的 51000、
我们与 mi_thermald 的挂载命名空间里都没有伪造挂载。所以此刻共存无冲突。

## 取证方式

- 包名 `com.omarea.vtools`，versionName **9.3.8** / versionCode **920260712**（uid 10369）；
  常驻守护 `scene-daemon`（自报 3.0.3，PPid=1，root）。
- 数据目录直读：Debian 侧经共享挂载 `/workspace/mounts/data/...`（Android 的 `/data`）；
  APK 侧用 MT 管理器 MCP 读 dex 字符串。
- **取证陷阱（两次踩到）**：Eta 的 Android shell 命名空间里 `/data/data` 只剩 6 项（受限视图），
  `pm list packages` 也会间歇报 `Failed transaction` 并返回残缺列表（第三方只剩 1 项）。
  **不要据此判断"应用没装"或"目录不存在"** —— 换 MT MCP 或 Debian 共享挂载看。

## A 组：调度能力（可以交给 Scene）

| 能力 | 落点 | 证据 |
|---|---|---|
| FAS 帧感知调度 | `files/features/fas.conf`（`governor_middle/prime`、`variance_adjust`、`fast_down_always`）+ `fas_whitelist.conf`（游戏白名单） | 配置文件 |
| WALT / 调度器调参 | `/proc/sys/walt/*`、`cluster0/smart_freq/ipc_freq_levels`、`/proc/sys/kernel/sched_util_clamp_max` | `powercfg.sh` 尾部 |
| core_ctl 阈值 | `cpu6/core_ctl/busy_up_thres`、`busy_down_thres`、`offline_delay_ms` | 同上 |
| cpuset 编排 | `/dev/cpuset/*`、kswapd 绑核 | 同上 + `features/cpuset.conf` |
| 每应用模式 | `shared_prefs/powercfg.xml`（`*`->balance、游戏->performance…）；档位定义在 `_Games.json`/`_Apps.json` | 配置文件 |
| 性能参数锁定 | Xiaomi `migt`/`metis`/`mi_game` 一批参数 `lock_value`（写值后 chmod 444） | `powercfg.sh` |

`_Games.json` 里 4 档（`powersave`/`balance`/`performance`/`fast`）写的是
`@cpu_freqs_max`、`@cpu_freqs_min`、`@target_loads`，另加 `fas.freq` 双簇上限。
**这些正是"调度"该管的东西**，与模块的温度曲线可以并存。

## B 组：温控与电源能力（与模块重叠，必须显式关闭）

### B1 性能模式脚本：直接抢模块的节点

`files/powercfg.sh`（调用方式见 dex：`sh /data/powercfg.sh "$@"`）里，与温控相关的部分：

```
t_message=/sys/class/thermal/thermal_message
... 写 cpu_limits = 每核 cpuinfo_max_freq，然后 chmod 444
hide_value $t_message/temp_state 0
hide_value $t_message/market_download_limit 0
hide_value $t_message/cpu_nolimit_temp 49500      # 模块写的是 51000
```

**同一个节点、不同取值** —— 这是共存的第一个硬冲突点。

脚本里的 `hide_value()` 手法值得单独记住：

```sh
dev_mount=/dev/$(cat /dev/urandom | tr -dc 'a-z_' | head -c 8)
hide_value() {
  umount "$1" 2>/dev/null
  cp -f "$1" "$dev_mount$1"      # 把真节点复制到 /dev/<随机8位>/<原路径>
  set_value "$2" "$1"            # 先在真节点写一次
  mount --bind "$c_path" "$1"    # 再把副本 bind 回原路径
}
```

即 **先复制、后 bind 覆盖**，被覆盖的节点在**该挂载命名空间内**读到的是伪造值。
本机用它伪造了 `msm_performance/parameters/cpu_max_freq`（写成 `4294967295`）与
`cpu_min_freq`（写成 0），并 `chattr +i`。
**这正是历史上"`cpu_max_freq` 显示 4294967295 是假值"的确切出处。**
设备上还留着 `dev_mount` 的产物目录 `/dev/xcdqacew/`（内含 `scene_mode_category`）。

### B2 温控的实现方式：**整套替换**，且自带 4 档（本节是重点）

Scene 自带 `files/miui-thermal/{cool,danger,extreme,pro}/`，**每档 98 个 `.conf` + `files.ini` 清单**，
全部是**加密格式**（与 `/odm/etc/thermal-*.conf` 同一容器）。字节级核对结果：

| 档 | 与 `/odm/etc/` 原厂表比对（98 个文件） | 例：`thermal-4k.conf` |
|---|---|---|
| **cool** | **95 个字节完全相同**（另 3 个是 `*-backup.conf`） | **3520B，md5 与原厂一致** |
| danger | 0 个相同，全部改写 | 16B |
| extreme | 0 个相同，全部改写 | 544B |
| pro | 0 个相同，全部改写 | 1216B |

两个直接结论：

1. **`cool` 档就是原厂表本身**（`thermal-cgame.conf`、`thermal-class0.conf` 等逐一 md5 命中），
   可以当作"不改温控"的基准档。
2. `danger/extreme/pro` 的体积**远小于**原厂同名文件，且越是"激进档"越小
   （4k: 3520 -> 1216 -> 544 -> 16 字节）。另注：**danger 档 98 个文件只有 6 种不同内容**、
   extreme 29 种、pro 96 种 —— 说明这三档是**按档生成的模板化表**，不是逐场景精调。

加密是**确定性**的：四档文件头 16 字节相同，且 `danger/thermal-normal.conf` 与原厂同名文件
**前 16 字节也相同** —— 同一明文块必然得到同一密文块（ECB 类）。
因此**不能**用"密文长度"直接读出明文内容；"体积小 = 限制段少 = 更激进"是**合理推断，但尚未验证**。

> 要坐实每档到底改了什么，唯一可靠办法是**让 mi_thermald 自己解密**：
> 把某档文件放进 `/data/vendor/thermal/config/`，读它解密出来的 `decrypt.txt`。
> 这会**临时改变设备温控表**，属于有状态实验，须单独确认后再做。

### B3 MIUI 温控配置的部署机制

由 `files/kr-script/miui/thermal_conf3/config.sh` 部署（`thermal_dir=/data/vendor/thermal`、
`install_dir=$thermal_dir/config`）：

- `clear_thermal_dir()`：`chattr -R -i` 后**删除并重建** `/data/vendor/thermal` 与 `config`，
  并清掉模式标记 `thermal.current.ini`
- `reset_permissions()`：`chmod/chown/restorecon` 整目录（夺走属主）
- 另有 `kr-script/other/thermal/service.sh`：`rm /data/vendor/thermal/*`

**这是与模块最根本的冲突**：模块是在"原厂热控表"之上工作（豁免 SS 表 + 自持冷却设备曲线），
而 Scene 是**把整套表换掉**，还顺手重建目录、改属主、清标记。表一换，
模块依赖的 SS/MONITOR 结构与取值语境全部失效；反过来模块写的 `cpu_nolimit_temp` 也会被 Scene 覆盖。


`files/miui-thermal/{cool,danger,extreme,pro}/` —— **每档 99 个文件**（含 `files.ini` 清单），
是 Scene 自带的整套 MIUI 温控配置（`thermal-cgame.conf`、`thermal-class0.conf`…）。
由 `files/kr-script/miui/thermal_conf3/config.sh` 部署：

- `thermal_dir=/data/vendor/thermal`、`install_dir=$thermal_dir/config`
- `clear_thermal_dir()`：`chattr -R -i` 后 **删除并重建** `/data/vendor/thermal` 与 `config`，
  并清掉模式标记 `thermal.current.ini`
- `reset_permissions()`：`chmod/chown/restorecon` 整目录（夺走属主）
- 另有 `kr-script/other/thermal/service.sh`：`rm /data/vendor/thermal/*`（清空原厂解密产物）

**这条与模块的冲突比 B1 更根本**：模块是在"原厂热控表"之上工作
（豁免 SS 表 + 自持冷却设备曲线，见 `module-v2.md`），而 Scene 是**把整套表换掉**。
表一换，模块依赖的 SS/MONITOR 结构与取值语境都变了。

### B4 充电控制

`shared_prefs/charge.xml`：`charge_limit_ma=22000`、`sleep_time`、`qc_booster`；
`features/bypass_power.conf`：`enable=1`、`cpu_temp_check=1`（旁路供电）。
模块的充电侧走的是 votable `curr_max` 的 `force_val`，**两者都在限流链上**，不能同时主张。
