# 归档来源

仓库里的原始样本与参考副本来自设备上的 `/data/local/tmp/thermal_work/`（研究期间全部产物），外加 `/data/adb/` 下装机运行的文件。下表记它们在设备上的来源；带日期的配置与日志都是快照，时间戳均为设备本地时间（Asia/Shanghai）。

## 来源映射

| 仓库路径 | 来源 | 说明 |
|---|---|---|
| `experiments/expA/`、`expD/`、`expE/` | `expA/`、`expD_*`、`expE_*` | A/D/E 三组实验的 CSV 采样、日志、votable 快照（每次采样一个 `votable_*.tar.gz`）、编排器与报告；D、E 的主 CSV 与日志也在 `expA/` 下 |
| `scripts/frozen/boot/` | `/data/adb/post-fs-data.d/95_fqboot_en.sh`、`/data/adb/service.d/96_fqboot_dump.sh`、`/data/adb/xiaomi_charge_thermal/{config.conf,engine.log}` | 开机采集脚本，以及装机模块的实际配置与运行日志快照（入库改名为 `module_config.installed.conf`、`module_engine.log`） |
| `data/` | `charge_trace.csv` `votable_status_idle_*.txt` `hotwatch.log` `hold_study.log` `perf_2221.log` `load_test.out` `lt.out` `dry*.out` `scene_log.txt` | 原始样本与监视日志（含少量空/失败输出，保留以存真） |
| `data/boot-verify/` | 开机捕获脚本产出 | 两次重启验证的采样日志与结论 README |
| `data/boot/` | `fq_boot.log`、`fq_boot.log.state`、`cdev_map_20261005.txt`、`fq_watch_boot1.log` | 2026-10-05 01:20 重启的启动采集产物：freq_qos 事件、p0/p6 采样、当时冷却设备映射、第一次启动后的监视日志 |
| `data/thermal-config/` | `/data/vendor/thermal/` 的 `decrypt.txt`、`thermal-qos-config`、`thermal-qos-parameters`、`thermal-qos-predict-parameters`，以及 `thermal.dump` 样本 | 当前场景的明文策略表、QoS 模式与规则表、mi_thermald 决策日志样本 |
| `data/cloud-control/` | PowerKeeper 与系统云控相关文件 | `powerkeeper_Thermal.xml`、`cloud_data_sub_module_md5.xml`、`po_helper.sh` 与 perfobserve init.rc、`db/`（cloud_configure / thermal / user_configure 三个 sqlite 副本） |
| `data/cloud-control/thermalservice_dump.txt` | `dumpsys activity service com.miui.powerkeeper/.thermal.ThermalService` | 场景引擎实时状态 |
| `data/cloud-control/thermal_group_map.txt` | 同上（`mForegroundMap`） | 「包名→ForegroundGroup 组号」映射 |
| `db/` | `/data/data/com.miui.powerkeeper/databases/` 等目录的原始副本 | PowerKeeper 相关 sqlite，以及 `mqsas.db`（质量分析）、`onetrack_cache`；云控三库在 `data/cloud-control/db/`，此处不重复 |
| `data/scenario-table/` | 离线复算 | 179 条场景的 id/名称/define 向量/约束 |
| `data/charge-votable/` | debugfs 快照 | 48 个 votable 的客户端 (en,v) 与 effective |
| `data/thermal-config/*.decrypted.conf` | MT 转换工作区解出的场景映射表 | 已解密的场景索引映射 |
| `data/thermal-config/scene-sample-*.conf` | 从设备 dump 提取的单场景；NOLIMITS 是写入 sconfig=6 后抓取，VIDEO 是 PowerKeeper 自行切到索引 11 时抓取 | 单场景全文样例 |
| `data/thermal-config/scene-index-map.txt` | 设备实测遍历 126 个 sconfig 索引 | 每个索引的场景名/大小/段数/CPU 天花板 |
| `references/kernel-source/` | `refs/pudding-charger-common.dtsi` | 官方设备树源码副本 |
| `references/*.txt` `*.hex` | `refs/SRC_vs_DEVICE*.txt`、`refs/dev_jeita_*.txt`、`refs/dev_wired_thermal.hex` | 源码↔设备逐项核对结果、JEITA 参数、wired_thermal dump |
| `references/disassembly/` | `*.analysis.ko` `micharge_service.analysis.elf` `mi_thermald` | 本机 vendor 内核模块与用户态守护的原样副本，仅作分析留档，不参与构建 |
| `references/disassembly/mi_thermald.symbols`、`mi_thermald.debug` | 从 `.gnu_debugdata` 解出 | mi_thermald 的符号表与 XZ 解压出的迷你调试 ELF |
| `references/baa/` | `baa/BAA_config_*.json` | 电池规格表（明文） |
| `references/scene-config/` | `decrypt.txt` `normal_dec.txt` `thermal-*.conf` `t.bin` `tmp_conf` 及 `scenes/ odm_out/ t_*/ enc*/ nk_*/ mk_*/ conv_test*/ outputs/` | 场景配置解密与转换工作区的产物 |

## 不入库

| 对象 | 原因 |
|---|---|
| `mt`（1.5 MB） | MT 管理器的 Android 二进制，属工具而非研究产物 |
| `mod/`（2.3 MB） | 第三方 MIUI 温控模块（含其混淆二进制与 `pkg.zip`），非本项目产物 |
| `container_fingerdraw.apk` | 与温控研究无关的测试 APK |
| `fq_boot_capture.enable` | 0 字节的一次性触发文件，属运行时状态而非资料 |
| `module/release/`（模块 zip） | 构建产物，以 [GitHub Releases](../../releases) 为唯一分发源；本地仅作临时输出，已 gitignore |

## 原始归档时的环境

- 设备：Xiaomi 17（pudding），Android 16 / build `pudding:16/OS4.0.0.32.XPCCN:user`，内核 `6.12.69-android16-6-4k`，KernelSU（LKM）。当前系统见根 README。
- vendor 模块哈希：`references/disassembly/*.analysis.ko` 是该 build 的原样副本，版本核对直接对它们算 `sha256sum`。
- 设备树源码：`MiCode/kernel_devicetree` @ `popsicle-w-oss` commit `667482462e15458b602a2688a94efd47a5010141`；`pudding-charger-common.dtsi` sha256 `baf1954363fa1ada…`。
