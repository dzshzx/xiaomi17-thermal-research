# Scene 档位的动态性实测（HP 20260815）

> 本目录是早期实验留档。后续已完成Scene关闭/重启取证；CPU固件限制的现役解释见[LMH专题](../../../docs/lmh-mechanism.md)。文末“未做”的描述对应本组采集阶段，当前行动清单不由本文件维护。


对应文档：`docs/scene-coexistence.md`。两组实验对照，回答"档位/上下限是否随负载动态变化"。

| 文件 | 条件 | 说明 |
|---|---|---|
| `load_noscreen-wake.csv` | 不保屏，8 路满载 60s | 测试中途屏幕自动熄灭 |
| `load_screen-awake.csv` | **每 8s 唤醒保屏**，静置 20s + 满载 60s | 屏幕全程 Awake，分离"负载"与"熄屏"两个变量 |

采集：0.5s 间隔，记录 `p0min/p0max/p6min/p6max/p6cur`、体感、电源状态。

## 结论

1. **档位随电源状态切换，不随负载切换。**
   无保屏那组，屏幕 `Dozing` 后档位从 `balance`（2496000/2880000）切到 `powersave`
   （2112000/2112000，`p0min` 一路降到 `537600` = `_Games.json` powersave 的 min）。
   保屏那组全程 `Awake`，**满载 60s 里档位始终是 balance**（p0max 162/164 样本 = 2496000）。
2. **但 Prime 核上限会被额外收紧，且只在负载下出现。**
   `p6max` 在保屏组：静置稳定在 2880000（100%），满载时在
   **2880000（95）↔ 2668800（65）** 之间来回，偶发 2438400（4）—— 70s 内变化 37 次（约每 2s 一次）。
3. **`p0min` 的松紧与负载无关**：静置与满载都在 `883200 ↔ 384000` 之间跳。
4. **模块全程未参与**：两个 CPU 冷却设备 `cur_state` 恒为 0，`cpu_limits` 为空。

## 未解（如实记录）

收紧 `p6max` 的 `2668800` / `2438400` **不在 Scene 任何配置文件里**
（已对 `profile.json`/`_Games.json`/`_Apps.json`/`features/*.conf` 逐一 grep）。
其中 `2668800` 恰等于**原厂 SS-CPU6 表最凉档的天花板**。
两个候选写入者尚未区分：

- mi_thermald 重新施加 SS-CPU6 —— 旁证：mi_thermald 的 `thermal.dump` 里读到的是
  **`cpu_nolimit_temp 49500`**（Scene `powercfg.sh` 的值），不是模块写的 51000，
  说明该节点被两家争用；若豁免在某瞬间失效，SS 表就会回压。
- Scene 的 FAS（`manifest.json` 声明 `"fas": true`；`fas_freq_offset.conf` 有按游戏的帧率偏移）
  按帧计算并写目标频率。

区分办法需要一个**改变状态**的实验：临时停掉 Scene 的 `scene-daemon`，或临时停掉模块，
看 `2668800` 是否消失。未做（需用户同意）。
