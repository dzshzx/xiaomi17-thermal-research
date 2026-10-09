# 场景决策空间全表（第 4 项，2026-10-05）

把 179 条场景定义离线复算成完整对照表，并回答"哪些场景真的会出现"。

## 1. 匹配算法的一条等价描述

用反编译得到的树遍历（`ScenarioTree.traverse`）与下式对比，
**200000 个随机状态向量，零不一致**：

> **结果 = 所有与当前状态"兼容"的 define 中，id 最大的那个**
> 兼容 = 该 define 的每一维要么是 `0`（通配），要么等于状态的对应维。

树结构只是这个语义的高效实现。这条描述让整个场景系统可以离线精确复算
（脚本 `scripts/scenario_matrix.py`、`scripts/scenario_space.py`）。

校验（对照 dumpsys 实测）：

| 状态 | 复算 | 实测 |
|---|---|---|
| FG=15, TopAct=97, Screen=98, SF=2, LowTemp=0, 其余 99 | 7 | 7 通过 |
| FG=15, TopAct=97, Screen=99, SF=2, LowTemp=0, 其余 99 | 0 | 0 通过 |

## 2. 完整对照表

`data/scenario-table/scenario_table.txt`（179 行）——每条给出
`id | 场景名 | define[13] | 人类可读的约束`。

节选：

```
id   场景名                          define                                约束
0    normal                         0,0,0,0,0,0,0,0,0,99,0,0,0            DemoPhoneMishow=99
1    huanji                         1,0,98,99,0,0,0,0,99,99,0,99,0       FG=1 Screen=98 Sat=99 IEC=99 …
6    nolimits                       4,0,98,99,0,0,0,0,99,99,0,99,0       FG=4 Screen=98 …
7    class0                         5,0,98,99,0,0,0,99,99,99,0,99,0      FG=5 Screen=98 PowerMode=99 …
10   navigation                     11,0,98,99,0,0,0,99,99,99,0,99,0     FG=11 Screen=98 …
```

## 3. 各监听器的取值域（出现在 define 中的值）

| # | 监听器 | 取值域 |
|---|---|---|
| 0 | ForegroundGroup | 0–16（组号） |
| 1 | TopActivity | 0, 1 |
| 2 | Screen | 0, 98, 99 |
| 3 | SatelliteCall | 0, 1, 98, 99 |
| 4 | Camera | 0, 1, 2, 3, 98, 99 |
| 5 | FloatWindow_2 | 0, 1, 2, 4, 5, 99 |
| 6 | SpecialForeground_4 | 0, 1, 2, 6 |
| 7 | PowerMode | 0, 98, 99 |
| 8 | IEC | 0, 1, 98, 99 |
| 9 | DemoPhoneMishow | 0, 98, 99 |
| 10 | LowTempCharge | 0, 1 |
| 11 | SPTM_2 | 0, 98, 99 |
| 12 | ReverseChargeState | 0, 98, 99 |

注意 `TopActivity` 的**取值域只有 0 和 1** —— 而运行时它会取到 **97**（未解析出已知活动）。
97 不在任何 define 里 → 该维只能命中 `0` 通配分支。这解释了观测中
"`TopActivity : 97`" 总是伴随回落场景的行为。

`SpecialForeground_4` 的 define 只用 `{0,1,2,6}`，虽然监听器自身会产出 3/4/5
（斗鱼/重载游戏/重载电商，见 `scenario-ids.md`）—— 3/4/5 在场景表中**没有对应分支**，
同样只能走通配。

## 4. 关键发现：31 个场景永远不可能生效

117 个不同 id 中：

| | 数量 |
|---|---|
| **可胜出（可达）** | **86** |
| **从未胜出（被遮蔽）** | **31** |

遮蔽不是随机的，而是两族**整族失效**：

### 4.1 IEC 族（201–219，15 个）

全部被 **`250 iec-per-normal`** 覆盖。覆盖判定：
对每一维，`250` 的 define 要么是 `0`、要么与该 id 相同 → `250` 更宽松但 id 更大 → 恒胜。

```
201 iec-huanji    [1,0,98,99,0,0,0,0,1,99,0,99,0]   → 被 250 覆盖
250 iec-per-normal[0,0, 0, 0,0,0,0,0,1,99,0,99,0]   ← 每维要么 0 要么相同
```

逐条验证：201、202、205–211、214–219 **全部为 True**。

### 4.2 demo-IEC 族（1100–1119，16 个）

其中 `1100 demo-iec-normal` 与 `1150 demo-iec-per-normal` 的 **define 完全相同**：

```
1100 [0,0,0,0,0,0,0,0,1,98,0,99,0]
1150 [0,0,0,0,0,0,0,0,1,98,0,99,0]     ← 一字不差，id 更大者恒胜
```

即：这 16 条是**重复定义**，低 id 的那一半永远轮不到。

**结论**：场景表的**有效条目是 86 个 id**，不是 117 个（更不是 179 条）。
IEC 相关的那一族在当前固件里是**死配置**。

## 5. 复现

```bash
uv run --locked --script scripts/scenario_matrix.py Thermal.xml    # 导出完整对照表 + 校验
uv run --locked --script scripts/scenario_space.py                 # 等价性验证（20 万样本）
uv run --locked --script scripts/scenario_reachable.py             # 可达集与遮蔽归因
```

输入：`data/cloud-control/powerkeeper_Thermal.xml`（即 `setting_dto` 所在文件）。
