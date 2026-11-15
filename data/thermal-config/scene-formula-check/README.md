# 体感公式定义位置的实测证据

结论（体感公式权重只在 normal 场景定义、全局单例）见 `docs/module-v2.md`。方法：依次向 `/sys/class/thermal/thermal_message/sconfig` 写入场景索引，等 3 秒让 mi_thermald 解密对应 conf 覆盖 `/data/vendor/thermal/decrypt.txt`，保存副本并统计定义块数量；测试结束写回 `sconfig=0`，`decrypt.txt` md5 恢复 `1a43c120`。

| 文件 | sconfig | 大小 | md5(前8) | `[VIRTUAL-SENSOR-FORMULA-` 定义块数 |
|---|---|---|---|---|
| `normal.conf.txt` | 0 | 6762 | 1a43c120 | 5（FRONT/BACK/LEFT/RIGHT/TOP） |
| `nolimits.conf.txt` | 6 | 2324 | 6424f6eb | 0 |
| `video.conf.txt` | 11 | 4473 | 448a12e6 | 0 |
| `class0.conf.txt` | 7 | 4432 | 40416d36 | 0 |
