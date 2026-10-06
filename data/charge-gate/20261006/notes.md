# 48°C 快充温度许可门控：真实跨越记录（2026-10-06 18:52）

采集：gate-samples.csv（1 s 节拍，daemon dm_41a8d42e，脚本 /data/local/tmp/eta/charge_gate_observe.sh）；
环日志 module-observation-20261006-020651/charge-ring-000015.log；dmesg 截取 exit-sequence-dmesg.txt。
模块 v2.0.8 全程 ch_mode=bypass，force_active=0，未干预；REASSERT 周期写 wired_thermal_remove=1 与门控无关联动作。

## 退出序列（观察）
- 18:52:30-38  电池 temp 47.4→48.1 (0.1°C)，stage 2，ibat -10.4~-11.1 A，vbus 18.5-18.7 V，tdie 94.0→91.5
- 18:52:38.147 fuelgauge temperature: 637 (fg 内部)；healthd t=48.1
- 18:52:38.155 business_charger event 21 (battery health change)
- 18:52:38.481 mca_quick_charge_stop_charging:574 stop charge           [dmesg E 级]
- 18:52:38.831 strategy_buckchg_input_suspend 0 / input_limit 1000       [dmesg E 级]
- 18:52:39.3   ibat 翻正 +2.0 A 瞬时；vbat 4.29→3.96 V；vbus 18.6→8.9 V（PPS 退压）
- 18:52:39.593 buckchg input_limit 1600；update_charge_status pmic_sts 3, ibus 494 mA
- 18:52:41.640 mca_quick_charge_start_charging:1718 "temp range invalid"（拒绝分支）
- 18:52:41.661 buckchg max_icl 1600, thm_icl 500, icl_status 500；jeita index 10/10 chg_curr 3390, vterm 4060
- 之后 buck 2.5-2.7 A 维持；tdie 94→51.5；"temp range invalid" 在 18:53:53/18:54:03/18:54:24 重复

## 缺口
- MCA 环日志 18:52:38.157→18:52:40.003 有 1.846 s 空洞（MCA_LOG_FULL_EVENT 缓冲切换），stop 前的 I 级判定行
  （select_stage/tbat 比较）未落盘；stop 时刻只由 dmesg E 级确认。
- votable curr_max 全程 effective=jeita Min 12400，thermal en=0；门控不经该 votable。

## 待观察
- 回落到 45.9°C 的再进入时刻、首个 start_charging 成功行、stage 选择与 vbus 回升。

## 再进入序列（观察，2026-10-06 18:57）
- 退出后 buck 阶段：ibat -2.5~-2.8 A，vbus 8.79 V，tdie 94→50.5；电池 48.1 平台约 1 min 后缓降
- fg HEALTH：18:52:44 变 11（overheat 类）→ 18:53:45 回 1（TEMP 仍 481）；HEALTH 回 1 不是再进入条件
- "temp range invalid" 拒绝 18:52:41 起共 10 次，最后一次 18:56:26（bt 46.3）；18:56:26→18:57:28 之间无拒绝行（环日志有空洞，不能断言）
- 18:57:22 电池 temp 45.9（459）首次出现；18:57:26 fg TEMP:459
- 18:57:28.373 buckchg input_suspend 1 / input_limit 0（切 CP 前先挂起 buck）
- 18:57:28.389 mca_voter input_suspend: wire_qc 投 1 生效
- 18:57:28.703 req adp volt=16268 curr=2000 → PPS PDO 16260/2000
- 18:57:29.0 ibat 瞬时 +0.58 A，vbus 16.1 V；18:57:30 起 CP 恢复，ibat 阶梯 -2.5→-8.9 A（18:57:49），vbus 爬到 18.1 V，tdie 50→70.5
- 再进入门槛：电池 0.1°C 口径 459，即 45.9°C 允许、46.0 拒绝，与 KO 回放结果（46.0 拒绝 / 45.9 允许）一致；延迟约 6 s（459 首次出现→input_suspend）
- 全程 votable curr_max 不变（jeita Min 12400），模块 bypass、force_active=0

## 第二周期（18:58-19:01）
- 18:58:50→53 第二次退出：bt 478→480(48.0) 即 stop，vbus 18.86→8.93，tdie 86.5→74.5；dmesg 该窗口的 quick_charge 行缺失，退出本身由 1 s 采样电气量确认。首轮 481 才停，差 0.1°C 在采样节拍内。
- 18:59:57 USB 1->0，19:00:27 0->1（线缆重插，持续 30 s）。重插后 bt 仍 47.9，19:00:28.9 立即 stop_charging（旧会话收尾）后 19:00:29 input_suspend，19:00:32 vbus 16.5 V 进入 CP，爬到 -10.8 A / 18.76 V。
- 19:00:53.578 stop_charging，bt 482。即重插在 47.9°C 直接获得快充许可，不受 45.9°C 回差约束；回差状态随 USB 会话重置，再次只由 48.0 上限触发退出。24 s 后再退出。
- 结论：回差保存状态的生命周期绑定 USB online 会话，不是电池温度单调条件；这与接入矿阵/生命周期文档里"恢复依赖保存状态"的描述一致，并给出真实边界：重插=清零。

## 第三周期与收尾（19:08-19:12）
- 19:07:5x 用户拔线；19:08:31.958 usb online 0->1，电池 46.8。19:08:33.29 buck suspend 1/limit 0 -> 0.34 s 后 suspend 0/limit 2500；
  19:08:33.70 `start_charging:1773 open path fail` + 旧会话 stop_charging；19:08:34.31 suspend 1/limit 0 切 CP；19:08:35 vbus 16.4 V；19:09:03 -9.6 A / 18.7 V。
- 全程无 "temp range invalid"：46.8 重插直接进 CP，与 47.9 样本互证"回差状态绑定 USB 会话，断开即清零；新会话只检查 48.0 上限"。
- 19:10:16.517 第三次退出 stop_charging，电池 48.0；0.32 s 后 buck suspend 0/limit 1000，0.8 s 后 1600。
- 三次退出触发点 48.1/48.0/48.0，动作链一致：stop_charging:574 -> buck input_suspend 0 + input_limit 1000 -> 1600 -> PPS 退压 18.7->8.9 V -> start_charging:1718 周期拒绝。
- dmesg 只含 E 级（stop_charging:574、buckchg、usb online）；1718/select_stage 判定行为 I 级仅进 MCA 环日志，环日志在事件瞬间有 1-2 s 缓冲空洞。
  判定字段需走静态分析（quickchg .text 1718/574 读者）或 trace，不能靠日志。
- 采集 daemon dm_41a8d42e（1 s 门控）、dm_2c9f3b47（0.5 s CPU 钳位）、dm_1745a63a（dmesg 跟随）19:12 已停。dmesg-key-events-full.txt 仅 4 行：内核缓冲已滚动，早期事件以 exit-sequence-dmesg.txt 与 dmesg-follow.log 为准。

## CPU 钳位小结（18:44-19:12，samples-000014.csv 460 样本 + clamp-samples.csv 0.5 s）
- 模块运行侧 cap 全程 s0（body 46-51 < 540），cluster cdev 0，GPU cap s0；MSM 请求除 18:45:14 一个样本外全 free。
- LMH dcvsh 钳位仅在簇内核心 Tj >= ~90 C 出现，持续数秒：Prime 3974400/4185600/4262400/3763200；大簇 18:52:22-30 降到 3302400-3398400（tj0 93.4，首退出前 body 峰值）。
- p6 cur 191/196 样本 883200（空闲），p0 1.5-2.5 GHz：没有持续的软件频率上限。充电使 cpu_therm 49->56、核心空闲 55-60 C，负载时更易触 LMH。
- 用户感知的"降频"未定位到具体时刻；候选为 LMH 瞬态或调度侧（uclamp/场景策略，本轮未采）。
