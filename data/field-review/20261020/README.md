# 功耗与温控模块现场复核（2026-10-20）

2026-10-20 11:27–12:20，Asia/Shanghai。对象为当时的 v2.0.14（shell 守护，run.sh `f6562e70…`），系统 OS4.0.4.0.XPCCNXM（构建 2026-10-15，vendor 增量 OS4.0.2.1）；本次开机 10-17 15:17:45，采集时约 68.3 小时。后续工程项登记在 [safety-audit.md](../../../docs/safety-audit.md) 第 10 项。

只读采集：batterystats、dumpsys power/notification、/proc 快照、内核唤醒源、suspend_stats、dmesg 与 logcat 样本、模块 engine.log/state.txt，以及 Scene 数据库的只读副本。主动观测只有一次：新建临时 tracefs 实例记录 30 秒 fork/exec/exit，结束后删除。另有只读 sysfs 的 shell 微基准。没有改配置、重启守护、写温控节点或中断 VPN。原始输入在设备 `/data/local/tmp/eta/power-analysis-20261020-1127/`，含个人数据，不入库。

## 整机待机

- 本次开机后系统挂起一次都没成功：`/sys/power/suspend_stats` success=0、fail=906（freeze 阶段 361、设备挂起阶段 456）。挂起中止主要来自移动数据通道（IPA/rmnet 唤醒源），少量为充电泵 5-006e；亮屏轻流量时 IPA/rmnet 唤醒源约每秒 1.5–1.7 次。
- 电量计分摊（10-17 至 10-20 未插电，`hist-states-output.txt`）：亮屏 21.8 小时平均 855mA，约占放电 81%；熄屏 18.1 小时平均 211mA，约 17%；AOD 约 1 小时。熄屏 211mA 是醒着待机的水平，能降多少、是否主要来自长连接应用，要熄屏对照才能确认。
- Scene 亮屏积分：10-12 14:03 以后 2.82W，之前 3.01W（`scene-power-excerpt.txt`）；Scene 积分历来比电量计低约 20–26%，原因未定，两种口径不能互相相减。亮屏功耗随电池温度上升（27°C 档 1.8W，45–48°C 档 6.3–6.8W），是相关性，负载与温度互为因果。

## v2 shell 守护的开销构成

| 项目 | 结果 |
|---|---|
| 开机以来 CPU | 46157 CPU 秒 / 68.3 小时 = 单核 18.8%，占全机 CPU 工作量 19.4% |
| 30 秒 trace | 515 tick（单核 17.2%）；11 个完整轮，每轮工作用时中位 0.425 秒 |
| 每轮子进程 | 约 62 次 fork、14 次 exec；全机同期 794 次 fork 中 749 次来自守护进程树 |
| CPU 构成 | 子进程 87%，本体内核态 12%，本体用户态 0.8%；35 个芯片温度节点读 20 遍共 1 tick |
| mksh 微基准 | 命令替换调用函数 0.5–1.2ms/次；函数直接写变量约 0.07ms/次；exec 一次 date 3.5–7.4ms |

30 秒窗口内未接电时每轮仍写 WTR、读 cp_master 三节点，引发 `cp_sysfs_show dev_driverdata is 0` 内核报错 36 条，dmesg 约只保留 6 分钟。

## 充电台账可用性

- 本次开机守护启动时 `vote=MISSING`；10-17 15:18 至 10-19 17:45 约 50.5 小时没有任何 bypass/limit 成功记录，电池 ≥43°C 时每轮记 “limit failed”，共 309 行。
- 当前 debugfs 挂载点外层目录时间为 10-19 17:45:53.62，与 scene-daemon 进程启动同一秒；守护 17:45:55 第一次限流成功。scene-daemon 二进制中没有可读的 debugfs 字符串，挂载方未确认。
- 实际暴露：10-19 17:44:56–17:45:53 快充中电池 43.1→44.5°C，约 1 分钟无曲线，当时约 7.2A；其余插电时段电池最高 41.5°C。

## 保险丝与曲线切换（v2 行为）

| 事件 | 触发 | 配置层切换完成且 dynamic_tj 到 95000 | 恢复 | 切回完成 |
|---|---|---|---|---|
| 10-16 充电中 | 21:37:51 电池 49.4°C | 21:38:23（32 秒） | 21:48:58 | 21:49:26（28 秒） |
| 10-20 未接电 | 11:09:27 电池 48.7°C | 11:09:50（23 秒） | 11:22:58 | 11:23:18（20 秒） |

v2 的换载荷（复制 105 文件、核对、重启 mi_thermald）排在芯片保险检查之前，期间不评估曲线、芯片保险和状态文件。10-16 至 10-20 约 107 小时内 CPU 上限变化 669 次（245 次很快回到原档）、GPU 456 次（419 次回到原档），相邻变化间机身温度常只差 0.1–0.3°C。

## ROM 与生成工具

`/odm/etc` 的 105 个原厂温控文件与载荷 manifest 全部一致，配置层有效。`/vendor/bin/mi_thermald` 已变为 `df25b03dfb7081c6b85e130a457f48b049c0f2056979ee407208d5fdf86b057e`，`scripts/xiaomi_thermal_codec.py` 固定的是 `adb34dae…`，离线运行 `dyntj_strip_candidate.py` 四种组合都报 “mi_thermald identity mismatch”。

## 文件

| 文件 | 内容 |
|---|---|
| `fork_trace.sh` | 30 秒 fork/exec/exit 临时 tracefs 实例，结束删除实例；需 Root |
| `fork_tree.py` | 按守护 PID 归属 fork/exec 并统计每轮工作时长 |
| `fork_bench.sh` | 只读 sysfs 的命令替换/写变量/exec 开销对比 |
| `hist_states.py` | batterystats 历史 `charge=` 读数按亮屏/AOD/熄屏分摊 |
| `scene_power.py` | Scene power8 只读副本的亮屏积分统计 |
| `*-output.txt`、`*-excerpt.txt`、`fork_trace_meta.txt` | 上述脚本对原始输入的输出 |
