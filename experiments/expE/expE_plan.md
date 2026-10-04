# 实验 E 计划：加压版（8 进程负载 + die 红线 90°C）

## 目的
- 在上轮（D：6 进程、die 红线 85、32 秒触发）基础上加压：
  - 负载 6 → **8 进程**（全核压满）
  - die 红线 85.0 → **90.0°C**（比系统自身响应点 ~84.5 高 5.5°C，测安全余量）
- 检验：加压后 die 爬升速率、90°C 触发与还原是否干净、系统是否有新响应
- 为模块 die 保险丝定值提供上限侧证据

## 启动清单（条件就绪后执行）
```
# 1) 清场
rm -f /data/local/tmp/thermal_work/arm_trigger /data/local/tmp/thermal_work/load.stop \
      /data/local/tmp/thermal_work/zones.stop /data/local/tmp/thermal_work/load.pids
# 2) 守护（die 红线 900 = 90.0°C）
daemon: /system/bin/sh /data/local/tmp/thermal_work/expA_guardian_v05.sh \
        --go --arm-delay -1 --arm-file /data/local/tmp/thermal_work/arm_trigger \
        --max-min 10 --tdie-max 900 --snap 90
# 3) zone 采样
daemon: /system/bin/sh /data/local/tmp/thermal_work/expD_zones.sh /data/local/tmp/thermal_work/expE_zones.csv
# 4) 编排器（8 负载）
daemon: /system/bin/sh /data/local/tmp/thermal_work/expE_orchestrator.sh
```

## 条件
- 电池 ≤34°C 起步；原装充电器；灭屏；用户在场
- 插线由用户在编排器启动后完成（编排器等 USB 上线）

## 红线（三层）
1. 软件自动还原：电池 45.0 / conn 48.0 / **die 90.0**
2. 系统残余保护（JEITA 等；remove 只撤 mca_thermal 投票）
3. 硬件：CP 芯片 TSHUT 兜底

## 预期
- arm 后 die ~63→90：约 40s（按 0.65°C/s）；若环境更热或电池先到 45 则以先触发者为准
- 若 90 干净通过 → 余量证据齐 → 可议 95 或收口定模块 die 线

## 写入清单
- 仅 wired_thermal_remove 1→0（与 A/D 相同；重启归零）
