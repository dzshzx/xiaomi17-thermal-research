# 功耗与温控模块现场复核（2026-10-20）

2026-10-20 11:27–12:20，Asia/Shanghai。对象为现役v2.0.14/2014：设备11个运行文件与仓库`module/v2`哈希一致，run.sh `f6562e70…`；用户配置SHA256 `51151da6cc2db95e8250846796eab878713d8a6e6352302ba5d57312c363ea5a`（10-19 17:49修改）。本次开机10-17 15:17:45，采集时约68.3小时。

只读采集：batterystats、dumpsys power/notification、/proc快照、内核唤醒源、suspend_stats、dmesg与logcat样本、模块engine.log/state.txt，以及Scene数据库的只读副本（复制前后SHA一致、quick_check ok）。主动观测只有一次：新建临时tracefs实例记录30秒fork/exec/exit，结束后删除，系统自带实例保持btspi/hsuart/km。另有只读sysfs的shell微基准。没有改配置、重启守护、写温控节点或中断VPN。

原始输入在设备`/data/local/tmp/eta/power-analysis-20261020-1127/`（SHA256SUMS 40项），含个人数据（batterystats、logcat、应用数据库副本），不入库。用户副本：`/sdcard/Download/本机功耗分析-20261020.md`、`温控模块分析-20261020.md`。

## 观察到的事实

### 整机待机

- 本次开机后系统挂起一次都没成功：`/sys/power/suspend_stats` success=0、fail=906（freeze阶段361、设备挂起阶段456）。batterystats电池段realtime与uptime相同，历史段只有`+running`。挂起中止原因主要是移动数据通道（IPA/rmnet唤醒源），少量为充电泵5-006e。亮屏轻流量时IPA/rmnet唤醒源约每秒1.5–1.7次。
- 电量计分摊（10-17至10-20未插电，按`charge=`读数差按时长分到各状态，见`hist-states-output.txt`）：亮屏21.8小时平均855mA，约占放电81%；熄屏18.1小时平均211mA，约17%；AOD约1小时。
- Scene亮屏积分口径：10-12 14:03以后2.82W，之前3.01W（`scene-power-excerpt.txt`）；Scene积分历来比电量计低约20–26%，原因未定。两段情境不同，不能当作模块优化的节电量。亮屏功耗随电池温度明显上升（27°C档1.8W，45–48°C档6.3–6.8W），这是相关性，负载与温度互为因果。
- 读`/sys/power/wakeup_count`会阻塞到下一次唤醒事件，采集时不要读。

### 温控守护

| 项目 | 结果 |
|---|---|
| 开机以来CPU | 46157 CPU秒 / 68.3小时 = 单核18.8%，占全机CPU工作量19.4%，全机第一 |
| 30秒trace | 515 tick（单核17.2%）；11个完整轮，每轮工作实际用时中位0.425秒 |
| 每轮子进程 | 约62次fork、14次exec；全机同期794次fork中749次来自守护进程树 |
| CPU构成 | 子进程445 tick（87%），本体内核态61（12%），本体用户态4（0.8%） |
| 读取本身 | 35个芯片温度节点读20遍共1 tick |
| mksh微基准 | 命令替换调用函数0.5–1.2ms/次；函数直接写变量约0.07ms/次；exec一次date 3.5–7.4ms |

exec分布见`fork-tree-output.txt`（date、tr、cut、cat、mv、stat、wc、sed、head、grep、sleep，及配置层复核的sha256sum）。fork主要来自`$(read_temp …)`、`$(read_value …)`、`$(state_of_freq …)`等命令替换，状态文件段约30处，并重读7个机身温度。

30秒窗口内`wired_thermal_remove`写入12/12次、`cp_sysfs_show dev_driverdata is 0`内核报错36/36条来自守护进程树：未接电时每轮仍放行写WTR并清force_active，每轮读cp_master三节点。连同其他驱动，dmesg约只保留6分钟。

### 充电台账可用性

- 本次开机守护启动时`vote=MISSING`；10-17 15:18至10-19 17:45约50.5小时没有任何bypass/limit成功记录，电池≥43°C时每轮记“limit failed”，共309行。
- 当前debugfs挂载点`/dev/isqpbwbw/aqqaznza`的外层目录时间为10-19 17:45:53.62，与scene-daemon进程启动同一秒；守护17:45:55第一次限流成功。scene-daemon二进制中没有可读的debugfs字符串（推测经压缩），**挂载方未确认**；能确认的是本次开机前50.5小时没有可匹配的台账。
- 配置层选择nogpu-nochg（删除原厂按温度压充电的段）只看配置和保险丝状态，不看台账是否可用。台账缺失期间充电只剩内核JEITA与模块电池保险丝。
- 实际暴露：10-19 17:44:56–17:45:53快充中电池43.1→44.5°C，约1分钟无曲线，当时约7.2A，低于当时曲线上限12A；其余插电时段电池最高41.5°C。WebUI此时只显示“交给系统/模块未参与”。

### 保险丝路径的检查间隔

| 事件 | 触发 | 配置层切换完成且dynamic_tj到95000 | 恢复 | 切回完成 |
|---|---|---|---|---|
| 10-16充电中 | 21:37:51 电池49.4°C | 21:38:23（32秒） | 21:48:58 | 21:49:26（28秒） |
| 10-20未接电 | 11:09:27 电池48.7°C | 11:09:50（23秒） | 11:22:58 | 11:23:18（20秒） |

充电交还在触发当轮完成。同一轮`layer_tick`（复制105文件、核对、重启mi_thermald）排在`tj_step`前，期间不评估曲线、芯片过热保险和状态文件。nogpu与nogpu-nochg两套载荷105个文件中102个不同。10-16那次重启后1个降频点被拒，trip_check 6秒后补写成功。这是两次自然高温的保险丝触发与恢复记录。

### 曲线切换

日志窗口10-16 00:40至10-20 11:53（约107小时）：CPU上限变化669次，245次很快回到原档（133次在10秒内）；GPU 456次，419次回到原档（190次在10秒内）。相邻变化间机身温度常只差0.1–0.3°C。这些行约占日志80%；日志超过128KB时只留最后400行。

### ROM与生成工具

- 系统已为OS4.0.4.0.XPCCNXM（构建2026-10-15，vendor增量OS4.0.2.1）。`/odm/etc`105个原厂温控文件与载荷manifest全部一致，配置层有效；mi_thermald 11:23重启后dynamic_tj与17个降频点均为105000。
- `/vendor/bin/mi_thermald`已变为`df25b03dfb7081c6b85e130a457f48b049c0f2056979ee407208d5fdf86b057e`，`scripts/xiaomi_thermal_codec.py`固定的是`adb34dae…`。离线运行`dyntj_strip_candidate.py`四种组合都报“mi_thermald identity mismatch”。按strategy-engineering的边界，不能只改固定值绕过身份审查。

### 其他

- NekoBox：configuration.db的acquireWakeLock现为00（false），文件修改时间10-18 13:22；batterystats与当前PowerManager锁列表中没有sagernet:vpn。谁在何时关闭未记录。
- 单实例锁在10-18 13:21:18拒绝了第二个实例；同一分钟有一次SYSTEM_RESTART（原因未记录）。

## 推断与未知

- 熄屏211mA是醒着待机的水平；能降多少、Termius长连接是否为主要原因，需熄屏对照确认。
- 守护18.8%核心对应多少电量未测；子进程占比说明主要开销在进程创建，改写命令替换后的实际倍数需候选实测。
- debugfs由谁挂载、此前各次开机是否也依赖同一来源未确认。

## 文件

| 文件 | 内容 |
|---|---|
| `fork_trace.sh` | 30秒fork/exec/exit临时tracefs实例，结束删除实例；需Root |
| `fork_tree.py` | 按守护PID归属fork/exec并统计每轮工作时长 |
| `fork_bench.sh` | 只读sysfs的命令替换/写变量/exec开销对比 |
| `hist_states.py` | batterystats历史`charge=`读数按亮屏/AOD/熄屏分摊 |
| `scene_power.py` | Scene power8只读副本的亮屏积分统计 |
| `*-output.txt`、`*-excerpt.txt`、`fork_trace_meta.txt` | 上述脚本对原始输入的输出 |

后续工程项统一登记在[safety-audit.md](../../../docs/safety-audit.md)第10项。
