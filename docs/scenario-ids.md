# 场景 id 空间、监听器状态值与 processors（2026-10-05）

本文收口此前清单上最后两项：
① `processors` 里的 969 / 1602 等编号是什么；② `define` 具体状态值（如 `SpecialForeground_4=2`）的语义。

## 当前结论速览

- `processors` 里的编号 **= 场景 id**（如 `CallSwitch.game[19,69,919,969]` 是同一场景在
  normal/tgame/demo 等族的变体）。
- 唯一**完备**的族规律是 **+900 = demo 变体**（57 个 demo id 全部 = base + 900，0 反例）；
  其余区间划分（0-29 基础 / 50-61 per / 200-220 iec / 500-501 hp / 700-705 cgame…）是描述性的，非完备映射。
- 监听器哨兵值：**97 = 未解析出已知值**、98 = 激活、99 = 空闲。
  运行时 `TopActivity` 会取到 97，而它不在任何 `define` 中 → 只走通配分支。
- `define` 向量与运行时状态的逐项吻合已交叉验证（两个独立监听器互相印证）。

**未解**：`TopActivity` 等监听器的完整取值域未穷尽（见文末"剩余未解"）。

---

## 1. `processors` 里的编号 = 场景 id

`setting_dto.processors[].groups` 的键是**前台组名**，值是该组对应的**场景 id 列表**：

```
CallSwitch → game[19,69,919,969]  unperfromance[64,960,65,…,77,977,51,55,…]
             yuanshen[19,69,919,969]  camera[914,14]  need_map[…28 项…]  callGame[1602,702]
Game       → tgame[19,69,919,969]
```

把每个编号回查 `scenarios` 表（实测）：

| 编号 | 场景名 |
|---|---|
| 19 | game / pubg / game2 / optiGame / yuanshen |
| 69 | tgame / tgame~per-pubg / … |
| 919 | demo-game / demo-pubg / … |
| 969 | demo-tgame / demo-tgame~per-… |
| 64 / 960 | videochatOrCamera / demo-navigation（注：960 是 demo-navigation） |
| 702 / 1602 | mgame~phone+tmgp / demo-mgame~phone+tmgp |
| 77 / 977 | LowTempCharge / LowTempCharge |

**所以这些数字全部是场景 id，不是什么内部代号。** 同一组内的多个编号是**同一场景在不同"族"下的变体**：

- 一个处理器负责把一个前台组映射到场合适用的场景 id；
- 组内并列多个 id，是为了覆盖 normal / tgame / demo 等不同族。

`need_map` = 28 个 id 的并集，即"需要查前台映射表"的场景集合。

**`callGame` 的特殊处理**（`CallSwitchProcessor`）：

```java
KEY_CALL_GAME = "callGame"
init(Map groups) {
    mCallScenarios.addAll(groups.get("callGame"));
    groups.remove("callGame");        // 取走后从表中删除，避免其他 processor 再次消费
    super.init(groups);
}
```

`callGame = [702, 1602]`，对应 `mgame~phone+tmgp`／`demo-mgame~phone+tmgp`
—— **"边玩手游边通话"** 这一组合场景（名字即 `phone + tmgp`）。

## 2. 场景 id 的族结构

对全部 117 个 id 做偏移验证：

| 偏移 | 含义 | 命中 | 反例 | 结论 |
|---|---|---|---|---|
| **+900** | demo | **57** | **0** | **完备规律**：每个 demo id 都有对应基础 id |
| +50 | per | 42 | 有 | 区间规律，非完备 |
| +100 | unfold | 0（本机无） | 有 | 折叠屏变体，pudding 不适用 |
| +200 | iec | 41 | 有 | 区间规律，非完备 |
| +250 | iec + per | 13 | 有 | 同上 |
| +700 | cgame 家族 | 24 | 有 | 同上 |

**唯一完备的是 `+900`（demo 变体）**：57 个 demo id 全部满足 `demo_id = base_id + 900`，且无一例外
（命名上 `77 LowTempCharge → 977` 未加 `demo-` 前缀，是命名不一致，id 偏移仍成立）。

其余偏移是**区间划分**而非完备映射：

```
0–29        基础场景
50–61       per（性能模式）变体
100–120     unfold（折叠屏展开）变体
200–220     iec 变体
250–261     iec + per
300–320     iec + unfold
500–501     hp（高性能）
700–705     cgame 家族（cgame/cclassvideo/mgame~phone+tmgp/recharge/winplay/speedometer）
900+        demo（= 上述各 id + 900）
```

但不是每个基础场景在每个族里都有条目——基础表只收录 Xiaomi 实际发布的组合。

## 3. `SpecialForeground_4` 的完整语义（实测解出）

`SpecialForeground_4` 监听器（index 6）的取值来自一条**继承链上的包名→数值映射表**。
三个类的构造器各自往同一张 `mSpecialForegroundMap` 里 put，最终合并成一张表：

### `SpecialForegroundListener`（基类）

| 值 | 应用 |
|---|---|
| 1 | com.tencent.tmgp.sgame（王者荣耀） |
| 2 | com.tencent.mm（微信）、com.sina.weibo（微博）、com.ss.android.article.news（今日头条） |
| 3 | air.tv.douyu.android（斗鱼） |

### `SpecialForegroundListener2`

| 值 | 应用 |
|---|---|
| 2 | com.tencent.mobileqq（QQ） |
| 4 | 和平精英、三角洲行动、原神（`com.miHoYo.Yuanshen` / `GenshinImpact` / `ys.mi` / `ys.bilibili` / `cloudgames.ys`）、QQ飞车 |
| 5 | 美团、抖音、京东、拼多多、淘宝 |

### `SpecialForegroundListener4`

| 值 | 应用 |
|---|---|
| 6 | com.android.chrome |

未在表中的包名由 `elementChanged` 兜底为 **97**（实测 smali：`const/16 p3, 0x61` → `getOrDefault(pkg, 97)`）。

> ⚠️ **一处自我更正**：初稿此处写作"兜底 99"。那是被自写解码器的 bug 误导的——
> 该脚本把 `const/16` 的**寄存器字节**当成了字面量（dexutil 的 `insn['raw']` 是**字节列表**，
> 而 `const/16 AA vvvv` 的字面量在 `raw[2] | raw[3]<<8`，不在 `raw[1]`）。
> 由此得出的"98/99 不是代码常量"也是**错的**——它们确实是代码字面量。
> 修正后重扫，结果与运行时 dump 一致。

**语义解读**：这不是"是否在前台"的二值判断，而是按**负载特征给前台应用分级**——
1 王者 / 2 主流社交 / 3 直播 / 4 重载游戏 / 5 重载电商短视频 / 6 浏览器。
数值越大并不代表越"重"，只表示归类不同；SS 表可据此为不同类别选不同档位。

## 4. 运行时交叉验证（两个独立监听器互相印证）

同一时刻的 `dumpsys` 观测：

```
ForegroundGroup : 15          ← videochat 组（该组包含 com.tencent.mm）
SpecialForeground_4 : 2       ← 2 = com.tencent.mm（微信）
```

两个**互相独立**的监听器同时指向同一个前台应用（微信），互相印证：

- `ForegroundGroupListener` 用 `thermal_group` 的包名单 → 微信属 videochat，组号 15；
- `SpecialForegroundListener4` 用自身的 map → 微信的值是 2。

且该状态精确命中了场景 **id=7**（`class0~videochatOrCamera`），其 define 为
`[15,0,98,99,0,0,0,0,99,99,0,99,0]` —— 第 0 位 15 与第 2 位 98 依次匹配，
第 6 位（SpecialForeground_4）为 0，即**通配**、不参与该场景的判定。

复现命令：

```
dumpsys activity service com.miui.powerkeeper/.thermal.ThermalService
```

## 5. 剩余未解

1. **`define` 中其余数值的逐一枚举**：目前确认 `0`=通配、`98`=要求激活、`99`=空闲/不适用，
   以及 `ForegroundGroup` 用组号（1–16）、`SpecialForeground_4` 用 1–6。
   其余监听器（`TopActivity`=97、`PowerMode`、`SPTM_2` 等）的取值域未逐一枚举。
2. **`-sm` dump 参数**：`ThermalService.dump` 支持 `-sm`，本机调用未返回场景树细节
   （可能需配合其他参数或权限）。
3. `ScenarioCollectorUtils` / `CollectorManager.isCompoundScenarioCollector`（复合场景采集）
   仅在 `CallSwitchProcessor.mapToThermalId` 中被引用，未深入。

## 6. 监听器状态值的哨兵约定（修正后重扫）

用**修正过的**字面量扫描器（`scripts/find_const3.py`）遍历 `thermal/listener/` 全部方法，
三个哨兵值的归属如下：

| 值 | 含义 | 使用的监听器（节选） |
|---|---|---|
| **97** | **无 / 未知**（如无前台包名） | `ForegroundGroupListener`、`TopActivityListener`、`SpecialForegroundListener`(1/3/4)、`SubScreenListener`、`ElementListener.<init>` |
| **98** | **成立 / 激活** | `ScreenListener`(亮屏)、`VideoChatListener`(通话中)、`PowerModeListener`、`FoldListener`、`SPTMListener2`、`ReverseChargeStateListener`、`SplitScreenListener` |
| **99** | **不成立 / 空闲** | `ScreenListener`(灭屏)、`VideoChatListener`(非通话)、`SatelliteCallListener`、`SPTMListener`、`SplitScreenListener`、`XringIPADeadLockListener`、`SpecialEffectListener` |

命中方法数：97 → 17 个；98 → 24 个；99 → 65 个。

**与运行时 dump 完全一致**：

```
ForegroundGroup : 15      ← 已知（微信属 videochat 组）
TopActivity : 97          ← 未知/未解析
Screen : 99               ← 灭屏
Camera : 99               ← 无相机
IEC : 99                  ← 无外部电源
SpecialForeground_4 : 2   ← 已知（微信 = 2）
```

这解释了一个此前看不懂的现象：`TopActivity : 97` 不是"某个活动的编号 97"，
而是**"未解析出已知 TopActivity"**这一哨兵值。

### 6.1 两个无关的"97"

注意区分：`ElementListener.<init>` 里也有 97，那是**初始状态**（尚未收到任何事件时的占位），
与"未知"同源。

## 7. 工具更正记录

本轮修正了一个自写工具的 bug，留档以免重蹈：

| 项 | 错误 | 正确 |
|---|---|---|
| `insn['raw']` 语义 | 当成 16-bit code units | 是**字节列表**（dexutil 实现） |
| `const/16` 字面量位置 | `raw[1]`（实为寄存器 AA） | `raw[2] \| raw[3]<<8` |
| `const/4` 字面量位置 | `raw[1] >> 4` | `raw[1] & 0xF` |

后果：早期扫描得出"98/99 不是代码常量"的错误结论。
**正确做法**（见 SKILL 的 O1）：用 MT 的 `dex_strings` / smali 读取作为权威，
自写解析只用于交叉验证，且必须用已知样本自检。

修正后的扫描器：`scripts/find_const3.py`。
