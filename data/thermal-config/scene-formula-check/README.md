# 体感公式定义位置的实测证据

用于确认 `[VIRTUAL-SENSOR-FORMULA-*]` 是否随场景变化（结论：**不随场景变化，全局单例**）。

## 方法
依次向 `/sys/class/thermal/thermal_message/sconfig` 写入场景索引，等 3 秒让 mi_thermald
解密对应 conf 覆盖 `/data/vendor/thermal/decrypt.txt`，保存副本并统计定义块数量。

| 文件 | sconfig | 大小 | md5(前8) | `[VIRTUAL-SENSOR-FORMULA-` 定义块数 |
|---|---|---|---|---|
| `normal.conf.txt` | 0 | 6762 | 1a43c120 | **5**（FRONT/BACK/LEFT/RIGHT/TOP） |
| `nolimits.conf.txt` | 6 | 2324 | 6424f6eb | **0** |
| `video.conf.txt` | 11 | 4473 | 448a12e6 | **0** |
| `class0.conf.txt` | 7 | 4432 | 40416d36 | **0** |

切换前 `decrypt.txt` md5 = `1a43c120`，测试结束后写回 `sconfig=0`，md5 恢复 `1a43c120`。

## 结论
非 normal 场景中只有 `sensor VIRTUAL-SENSOR-FORMULA` 的**引用**（用于 SS 段做查表输入），
没有权重**定义**。因此权重与场景无关，v2.0 可以硬编码，也无需在运行时解析 decrypt.txt。

（另注：`nolimits.conf.txt` 的 SS 段仅有 `trig 51000 / clr 49000 → target 537600` 单条，
其余监视器保留 —— 即官方 nolimits 只放开 CPU 频率。）
