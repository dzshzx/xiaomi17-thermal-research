# scripts/ 索引

按用途分组。**先查这里再写新脚本**——避免同一用途出现多份实现。

## 检查与测试

| 脚本 | 用途 |
|---|---|
| `check.sh` | **仓库守卫**：拦写死节点路径 / shell 语法 / state.txt 单键 / 断链 / 版本漂移 / 产物入库 / CI 同步。CI 也跑 |
| `test_module.sh` | **守护逻辑隔离测试**（26 项）：曲线、GPU 曲线、ctl 参数校验、保险丝、boost（含外部改动校核）、单实例锁、陈旧锁。设备上执行 |
| `webui_mock_test.py` | WebUI 离线验证：注入模拟 KernelSU 桥接 + 真实命令输出（含 version/gpfreqs） |
| `verify_by_scene.py`、`verify_sic.py`、`analyze_synth.py`、`compare_models.py` | 热控表与实际输出的离线比对 |

## 发布

| 脚本 | 用途 |
|---|---|
| `release.sh` | 一键发布（校验 → 打包 → 推标签 → 建 Release），幂等；`--dry-run` 演练 |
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

> 新增脚本请在此登记。一次性脚本用完删除，**不要留下 `_v1` / `_v2` 变体**。
