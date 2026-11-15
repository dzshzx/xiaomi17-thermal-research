# Scene 档位的动态性实测（HP 20260815）

对应文档：`docs/scene-coexistence.md`（档位随电源状态切换、p6 上限在负载下被收紧到 2668800/2438400 两条结论）。采集时 Scene 动态档位开启，模块两个 CPU 冷却设备 `cur_state` 恒为 0、`cpu_limits` 为空。

| 文件 | 条件 | 说明 |
|---|---|---|
| `load_noscreen-wake.csv` | 不保屏，8 路满载 60s | 测试中途屏幕自动熄灭 |
| `load_screen-awake.csv` | **每 8s 唤醒保屏**，静置 20s + 满载 60s | 屏幕全程 Awake，分离"负载"与"熄屏"两个变量 |

采集：0.5s 间隔，记录 `p0min/p0max/p6min/p6max/p6cur`、体感、电源状态。
