# scripts/ 索引

按用途分组。**先查这里再写新脚本**——避免同一用途出现多份实现。

## 检查与测试

| 脚本 | 用途 |
|---|---|
| `check.sh` | **仓库守卫**：拦写死节点路径 / shell 语法 / state.txt 单键 / 断链 / 版本漂移 / 产物入库 / CI 同步。CI 也跑 |
| `test_module.sh` | **设备实验**：隔离配置目录，仍会停止真机守护并写sysfs；执行前重新审查并取得授权 |
| `webui_mock_test.py` | WebUI 离线验证：注入模拟 KernelSU 桥接 + 真实命令输出（含 version/gpfreqs） |
| `verify_by_scene.py`、`verify_sic.py`、`analyze_synth.py`、`compare_models.py` | 热控表与实际输出的离线比对 |

## 发布

| 脚本 | 用途 |
|---|---|
| `release.sh` | 发布流程入口；标签须不存在，失败按阶段核对。`--dry-run`仍fetch/构建，见docs/release-flow.md |
| `build_module_zip.py` | 打包模块 zip，读 `module.prop` 定版本命名 |
| `release_notes.py` | 从 CHANGELOG 抽取版本章节生成发布说明 |

## 采集（设备端）

| 脚本 | 用途 |
|---|---|
| `capture_scenes.sh`、`scan_scenes*.sh` | 遍历 `sconfig` 索引抓取场景策略 |
| `fq_watch.sh` | freq_qos 事件监视 |
| `hotwatch.sh`、`hold_study.sh` | 温度/限流保持行为观察 |
| `chargelog.sh`、`load_cpu.sh` | 充电过程记录、CPU 负载施加 |
| `gpu_load.sh` | GPU 负载施加与采样（原生 screencap\/screenrecord），含上限对照与 `gpu_clock_stats` 档位证据 |

## 标定

| 脚本 | 用途 |
|---|---|
| `cdef_map.sh` | 冷却设备 state ↔ 实际频率 的权威标定 |
| `calib_forceval.sh` | votable `force_val` 语义标定（**需低 SOC 才有区分度**） |

## 反汇编与分析

`elf_analysis.py`、`dump_symbols.py`、`extract_debugdata.py`、`mca_events.py`、
`mca_blocks.py`、`scan_dex.py`、`dex_*.py`、`db_*.py`、`read_*.py`、`find_*.py`、
`fn_of.py`、`seq.py`、`cipher_probe.py`、`parse_thermalxml.py`、`scenario_*.py`、
`*.awk`

## 实验（历史）

`expA_guardian*.sh`、`expD_orchestrator.sh`、`expE_orchestrator.sh` —— A/D/E 三组受控实验的
编排脚本。结果见 `experiments/`。

## 开机（设备端）

`boot/` —— 开机采集脚本，以及装机模块的配置与运行日志快照。

---

> 新工具先登记用途与副作用。一次性产物先列清理候选，完成汇报并获确认后处理；保留承担复现用途的历史实验。

## 安全状态机回归

`test_safety.py`：提取真实守护分支，在临时文件中运行 18 个用例并验证 GPU 标定表入包；不写 sysfs，不停止守护。`EXPORT_SHELL` 可导出 Android Shell 用例。

`test_webui_units.js`：使用 Node 内置模块执行页面 JS 语法、GPU 标签和充电状态标签断言；不模拟完整 DOM，也不替代桥接真机验收。

`lmh_monitor.sh`：Android 只读 LMH 采集，按 type 区分两簇热点/GPU/阈值，LMH 前后采样与分项功耗。用法 `sh lmh_monitor.sh 输出目录 样本数 间隔秒`，不生成负载。

`pdp_evidence.py`：对固定SHA-256的PDP固件副本生成有界Thumb反汇编，并检查通知头/回调指针；不读取或写入运行时MMIO。参数：固件副本、输出目录。

`map_tsens.py`：只读解析保存的live DTB，输出TSENS控制器、thermal-sensors引用与传感器编号映射。用法：`python3 scripts/map_tsens.py live.dtb 输出.json`。

`trace_lmh_limits.sh`：Android短时独立trace实例，同时观察SCMI PERF普通/快速通道的LIMITS_SET和LEVEL_SET及LMH事件；20秒后保存并清理。不修改温控配置，不制造负载。

`pdp_window_trace.py`：固定PDP镜像的DVFS窗口、LLM来源6/20有界指令回放；使用合成内存，生成21个用例的路径与请求记录。用法 `python3 scripts/pdp_window_trace.py 固件副本 输出目录`。

`pdp_plm_trace.py`：固定PDP镜像的PLM请求、两路汇总、通知门控和普通LEVEL_GET有界回放；含140项定向/固定种子组合检查，依赖`pdp_window_trace.py`解释器。用法 `python3 scripts/pdp_plm_trace.py 固件副本 输出目录`。

`check_docs.py`：全仓Markdown本地链接、表格分行检查；`--self-test`用临时夹具验证断链和折叠表格会失败。由check.sh第4项调用。
