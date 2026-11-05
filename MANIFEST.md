# 归档清单

来源：设备上的 `/data/local/tmp/thermal_work/`（研究期间全部产物），外加 `/data/adb/` 下装机运行的文件（已复制到 `scripts/boot/`）。

## 复核入口

发布与安装身份见`data/releases/<版本>/`；最近一次知识收尾见[data/knowledge-closeout/20261020](data/knowledge-closeout/20261020/README.md)，v2.0.14发布收尾见[data/knowledge-closeout/20261012-v2.0.14](data/knowledge-closeout/20261012-v2.0.14/README.md)，历史收尾保留其原日期。真机验收与LMH研究分别由`docs/safety-audit.md`和`docs/lmh-mechanism.md`维护。
策略原型、有限许可和生命周期证据见`data/strategy-engineering/`、`data/charge-permission-lease/`及`data/charge-lifetime-audit/`；2026-10-07的负载/阈值实验与保持实测见`data/load-thermal/`、`data/trip-guard/`。研究主题由docs/README.md和data/README.md登记；固定公开源码与SHA见各主题sources.json。
固件原始副本保留于设备`/data/local/tmp/thermal_work/lmh-mechanism/firmware/`，仓库保存清单和摘要；它是回放输入，当前不能当作重复构建垃圾删除。
以下文件映射是原始归档来源，带日期的配置/日志均为快照。

## 文件映射

| 仓库路径 | 来源 | 说明 |
|---|---|---|
| `docs/README.md` | 新写 | **文档索引**：状态标注（已结案/部分未解）、建议阅读顺序、专题速查 |
| `data/README.md` | 新写 | 数据目录索引：各子目录内容与对应文档 |
| `experiments/README.md` | 新写 | 三组受控实验索引与安全性提示 |
| `data/boot-verify/` | 开机捕获脚本产出 | 两次重启验证的采样日志与结论 README（含发现的两个重启相关缺陷） |
| `module/v2/` | `ksu_module` 的后续版 | **当前模块源码**（守护 / 调参 / WebUI / 标定表）；`module/` 顶层为 v1.0.0 历史源码 |
| `docs/archive/` | `PLAN.md` `HANDOFF.md` `C1_recon_20261004.md` `daily_thermal_recon.md` `mt_session.md` | 过程文档原文，未改写 |
| `module/*` | `ksu_module/` | 模块v1.0.0历史归档（归档时与装机副本一致） |
| `experiments/expA/` | `expA/` | CSV 采样、日志、votable 快照（每次采样一个 `votable_*.tar.gz`）、实验 A 报告 |
| `experiments/expD/` | `expD_*` + `expA/EXP_D_RESULT.md` | 实验 D 方案、编排器、区域采样、报告 |
| `experiments/expE/` | `expE_*` + `expA/EXP_E_RESULT.md` | 实验 E 同上 |
| `scripts/` | 同名脚本 | 采集、负载、守护、监视、解析脚本 |
| `scripts/boot/` | `/data/adb/post-fs-data.d/95_fqboot_en.sh`、`/data/adb/service.d/96_fqboot_dump.sh`、`/data/adb/xiaomi_charge_thermal/{config.conf,engine.log}` | 开机采集脚本，以及装机模块的实际配置与运行日志快照 |
| `data/` | `charge_trace.csv` `votable_status_idle_*.txt` `fq_watch.log` `hotwatch.log` `hold_study.log` `perf_2221.log` `load_test.out` `lt.out` `dry*.out` `scene_log.txt` | 原始样本与监视日志（含少量空/失败输出，保留以存真） |
| `data/boot/` | `fq_boot.log`、`fq_boot.log.state`、`cdev_map_20261005.txt`、`fq_watch_boot1.log` | 2026-10-05 01:20 重启的启动采集产物：freq_qos 事件、p0/p6 采样、当时冷却设备映射、第一次启动后的监视日志 |
| `data/thermal-config/` | `/data/vendor/thermal/` 的 `decrypt.txt`、`thermal-qos-config`、`thermal-qos-parameters`、`thermal-qos-predict-parameters`，以及 `thermal.dump` 样本 | 当前场景的明文策略表、QoS 模式与规则表、mi_thermald 决策日志样本 |
| `data/cloud-control/` | PowerKeeper 与系统云控相关文件 | `powerkeeper_Thermal.xml`（179 条场景决策表）、`cloud_data_sub_module_md5.xml`（45 个云控子模块清单）、`po_helper.sh` 与 perfobserve init.rc（云控位派生逻辑）、`db/`（cloud_configure / thermal / user_configure 三个 sqlite 副本） |
| `data/cloud-control/thermalservice_dump.txt` | `dumpsys activity service com.miui.powerkeeper/.thermal.ThermalService` | 场景引擎实时状态：当前场景 id、13 个监听器状态向量、各监听器实现类 |
| `data/cloud-control/thermal_group_map.txt` | 同上（`mForegroundMap`） | 397 条「包名→ForegroundGroup 组号」映射 |
| `db/` | `/data/data/com.miui.powerkeeper/databases/` 等目录的原始副本 | PowerKeeper 相关 sqlite：`powerchecker.db`、`customerpowerchecker.db`、`highrefreshrate.db`、`ot_profiler_monitor.db`、`third_party_diagdata.db`，以及 `mqsas.db`（质量分析）、`onetrack_cache`。云控查证期间取回；`cloud_configure` / `thermal` / `user_configure` 三个已在 `data/cloud-control/db/`，此处不再重复 |
| `data/scenario-table/` | 离线复算 | `scenario_table.txt`：179 条场景的 id/名称/define 向量/人类可读约束 |
| `data/charge-votable/` | debugfs 快照 | `votable_full.txt`：48 个 votable 的客户端 (en,v) 与 effective |
| `data/thermal-config/*.decrypted.conf` | MT 转换工作区解出的场景映射表 | `thermal-map.conf`(基础,126条)、`thermal-map-gl.conf`(243条)、`thermal-map-ind.conf`、`thermal-region-map.conf`；均为**已解密**文本，供查阅场景索引体系 |
| `data/thermal-config/scene-sample-*.conf` | 从设备 dump 提取的单场景 | NAVIGATION / CLASS0 场景的温度→频率表样例，用于对比不同场景的天花板差异 |
| `data/thermal-config/scene-sample-NOLIMITS.conf` | 设备实测抓取（写入 sconfig=6 后） | nolimits 场景全文（2324B，12 段）：厂商提供的“放开 CPU 限频”模式，SS 段仅剩单条 trig 51000→537600 |
| `data/thermal-config/scene-sample-VIDEO.conf` | 设备实测抓取（PowerKeeper 自行切至索引 11） | video 场景全文（4473B / 21 段），端到端实时验证的样本 |
| `data/thermal-config/scene-index-map.txt` | 设备实测遍历（126 个 sconfig 索引） | 每个索引的实测结果：场景名/大小/段数/CPU 天花板。其中仅 22 个有效，104 个静默回落 normal |
| `references/kernel-source/` | `refs/pudding-charger-common.dtsi` | 官方设备树源码副本 |
| `references/*.txt` `*.hex` | `refs/SRC_vs_DEVICE*.txt`、`refs/dev_jeita_*.txt`、`refs/dev_wired_thermal.hex` | 源码↔设备逐项核对结果、JEITA 参数、wired_thermal dump |
| `references/disassembly/` | `*.analysis.ko` `micharge_service.analysis.elf` `mi_thermald` | 本机 vendor 内核模块与用户态守护的分析副本 |
| `references/disassembly/mi_thermald.symbols` | 从 `.gnu_debugdata` 解出 | 227 个函数符号（名/地址/大小），mi_thermald 的符号表 |
| `references/disassembly/mi_thermald.debug` | `.gnu_debugdata` XZ 解压产物 | 10448 字节的迷你调试 ELF |
| `references/baa/` | `baa/BAA_config_*.json` | 电池规格表（明文） |
| `references/scene-config/` | `decrypt.txt` `normal_dec.txt` `thermal-*.conf` `t.bin` `tmp_conf` 及 `scenes/ odm_out/ t_*/ enc*/ nk_*/ mk_*/ conv_test*/ outputs/` | 场景配置解密与转换工作区的产物 |

## 排除项（有意未纳入）

| 对象 | 原因 |
|---|---|
| `mt`（1.5 MB） | MT 管理器的 Android 二进制，属工具而非研究产物 |
| `mod/`（2.3 MB） | 第三方 MIUI 温控模块（含其混淆二进制与 `pkg.zip`），非本项目产物，仅在 `docs/archive/` 的清单中被提及 |
| `container_fingerdraw.apk` | 与温控研究无关的测试 APK |
| `fq_boot_capture.enable` | 0 字节的一次性触发文件，属运行时状态而非资料 |
| `module/release/`（模块 zip） | **构建产物，以 [GitHub Releases](../../releases) 为唯一分发源**；本地仅作临时输出，已 gitignore |
| `module/dist/`、`module/build/` | 已删除：前者是同类的构建产物，后者是被 `scripts/build_module_zip.py` 取代的旧打包脚本 |

## 环境记录

- 原始归档时设备：Xiaomi 17（pudding），Android 16 / build `pudding:16/OS4.0.0.32.XPCCN:user`，内核 `6.12.69-android16-6-4k`，KernelSU（LKM）。当前系统属性与部署身份以根README及最近知识收尾凭证为准。
- 关键哈希（vendor 模块，供版本核对）：`mca_charger_thermal.ko 5db97c23…`、`mca_business_charger_comp.ko 83a2877f…`、`mca_strategy_buckchg.ko 7ce1fd7d…`、`charger_partition.ko 3e363ece…`。
- 设备树源码：`MiCode/kernel_devicetree` @ `popsicle-w-oss` commit `667482462e15458b602a2688a94efd47a5010141`；`pudding-charger-common.dtsi` sha256 `baf1954363fa1ada…`。
- 时间戳均为设备本地时间（Asia/Shanghai）。

## 说明

`references/` 与 `data/` 保留的是分析产物与原始日志，用于支撑 `docs/` 中的结论；其中 vendor 二进制仅作分析留档，不参与构建。
