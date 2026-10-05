# 充电侧投票聚合（mca_voter）—— 第 3 项，2026-10-05

此项收口 `HANDOFF.md` §7 遗留的两个问题：
"`mca_voter` 投票算法未闭合" 与 "`wired_thermal` 取列与电压条件的精确对应"。

## 当前结论速览

- 投票台账在**混淆路径**下，**不在** `/sys/kernel/debug`：
  `/dev/<随机>/<随机>/business-votable/<名>/{status,force_active,force_val}`
  ⚠️ **两段目录名每次开机都随机化**（实测 `ksm_wnuw/ngn_fsjb` → `kziymrmw/nujxhwkc` → `xcdqacew/wdlbracn`），
  必须 glob 动态发现 `/dev/*/*/business-votable/curr_max`，写死会导致**限流静默失效**。
- **四种选举类型**（反汇编 + 实测双证，全设备 48 个 votable）：
  `Min`×36（初值 INT_MAX，取启用者最小）、`Max`×3（初值 INT_MIN）、`Set_Or`×6、`Set_And`×3；
  **`en=0` 客户端被完全跳过**；另有 `force_active` / `force_val` 覆盖。
- **`wired_thermal` 的 10 列 = 10 个同名 votable**（10/10 对应），
  10 路同时投票，由充电拓扑决定哪个 binding——**不需要"选列"**（这曾是遗留问题）。
- `force_active=1` 后选举层被完全接管：`effective=DEBUG_FORCE_CLIENT`，channel/adapter/jeita 全被忽略。

**未结案**：`force_val=0` 的"停充 vs 无限制"语义未钉死（高 SOC 恒压段无法区分），需低 SOC 复测。

---

## 1. 活的投票台账：debugfs 挂在混淆路径上

`mca_voter` 把每个 votable 导出到 debugfs：

```
/dev/<随机>/<随机>/business-votable/<votable名>/{status,force_active,force_val}
```

debugfs 挂在 `/dev/<随机>/<随机>` 这个**两段都随机化**的路径下（**不在** `/sys/kernel/debug`）。
实测三次开机分别是 `ksm_wnuw/ngn_fsjb`、`kziymrmw/nujxhwkc`、`xcdqacew/wdlbracn`，
因此**必须 glob 动态发现**，写死路径会让充电限流静默失效（见顶部速览）
—— 这也是此前找不到它的原因。`business-votable` 这个目录名来自 `mca_voter.ko` 字符串表。

`status` 直接给出全部客户端与选举结果：

```
curr_max: anti_disconn:      en=0 v=0
curr_max: thermal:           en=0 v=0
curr_max: channel:           en=1 v=18400
curr_max: adapter:           en=1 v=8400
curr_max: jeita:             en=1 v=10170
curr_max: effective=adapter type=Min v=8400
```

格式即 `mca_voter.ko` 的日志串 `"voting %s of val=%d, effective vote is %d voted by %s,%d"`。

## 2. 四种选举类型（实测确认）

`mca_vote`（0x5c8，1568 字节）按 `votable->type`（结构偏移 +340）分四路：

| type | 名称 | 初值 | 语义 |
|---|---|---|---|
| 0 | **Min** | `INT_MAX` | 取启用客户端的**最小值**（最严）|
| 1 | **Max** | `INT_MIN` | 取启用客户端的**最大值** |
| 2 | **Set_Or** | — | 启用值的**逻辑或** |
| 3 | **Set_And** | — | 启用值的**逻辑与** |

反汇编依据：

```asm
; type 0 (Min)
8c0: mov w2, #0x7fffffff      ; best = INT_MAX
; type 1 (Max)
7d8: mov w2, #0x80000000      ; best = INT_MIN
```

**共同点：`en == 0` 的客户端被完全跳过**（`cmp w12, #0x1; b.ne <next>`）。

实测验证（四类各一例）：

| votable | 类型 | 启用客户端 | effective |
|---|---|---|---|
| `buck_charge_curr` | Min | volt_thermal_limit=3000, jeita=4000 | **3000** ✓ |
| `smartchg_delta_fv` | Max | smart_chg=20 | 20 ✓ |
| `quick_chg_disable` | Set_Or | soc_limit=0 | **0** ✓ |
| `chg_enable` | Set_And | jeita-hot=1, jeita=1, online=1 | **1** ✓ |

`chg_enable` 里 `soc_limit` 是 `en=0 v=1` —— 被排除，否则 AND 结果不同。这条同时验证了 en=0 排除。

**全设备分布**：Min ×36、Set_Or ×6、Set_And ×3、Max ×3（共 48 个 votable）。

## 3. 覆盖机制（override）

每个 votable 另有 `force_active` / `force_val`：`force_active` 非 0 时强制生效 `force_val`，绕过选举。
**当前全部 votable 的 force_active 均为 0**（无覆盖）。
对应代码 `mca_vote_override`（0xbec）与日志串 `ovrried vote %d` / `cleared ovrried vote %d`。

另有去重逻辑（`Ignoring similar vote %s of val=%d`、`same vote %s of val=%d`）：相同投票不重复触发回调。

## 4. 关键收获：`wired_thermal` 的 10 列 = 10 个 votable

`HANDOFF.md` 曾把"wired_thermal 取哪一列、与电压条件如何对应"列为未解。
**答案：不需要选列 —— 10 列同时各自成为一个 votable，由当前充电拓扑决定哪个 binding。**

设备树中 `wired_thermal` 的 10 个列注释：

```
5v_in  9v_in  5v_ichg  9v_ichg  div1_single  div1_multi  div2_single  div2_multi  div4_single  div4_multi
```

debugfs 中实际存在的 10 个 votable（**10/10 完全对应**）：

| 表列 | votable | 当前 mca_thermal 投票 |
|---|---|---|
| 5v_in | `buck_5v_in` | en=0 v=0 |
| 9v_in | `buck_9v_in` | en=0 v=0 |
| 5v_ichg | `buck_5v_ich` | en=0 v=22000 |
| 9v_ichg | `buck_9v_ich` | en=0 v=22000 |
| div1_single | `div1_single` | en=0 v=22000 |
| div1_multi | `div1_multi` | en=0 v=22000 |
| div2_single | `div2_single` | en=0 v=22000 |
| div2_multi | `div2_multi` | en=0 v=22000 |
| div4_single | `div4_single` | en=0 v=22000 |
| div4_multi | `div4_multi` | en=0 v=22000 |

即：`mca_charger_thermal` 按 `wired_ctrl_limit` 选出行，把该行 10 个值**分别投进 10 个 votable**；
实际走 buck-5V / buck-9V / div1 / div2 / div4 且 single 或 multi —— 由拓扑决定哪个 votable 起作用。

这解释了此前实测到的两个现象：
**只写某个冷却设备状态无效**（那只改了 vote 值，不改拓扑）；
**remove=1 后 10 路同时 en=0**（`v=22000` 保留但被排除）。

## 5. 当前实测状态（充电中，模块生效）

```
wired_ctrl_limit = 15        wired_thermal_remove = 1
```

- 上表 10 个 votable 的 `mca_thermal` **全部 en=0** ← 模块置位 remove 的直接效果
- `curr_max`（总充电电流上限，Min 型）：`thermal` en=0、`channel` 18400、`adapter` 8400、`jeita` 10170
  → **effective=adapter 8400**
- `buck_charge_curr`：`volt_thermal_limit` en=1 v=3000（来自 `mca_strategy_buckchg`）→ effective=3000

**注意**：模块移除的是 `mca_charger_thermal` 的 10 路投票；
`mca_strategy_buckchg` 的 `volt_thermal_limit`、`jeita` 等投票者**仍在工作** ——
与 `HANDOFF.md` "remove 只撤销本驱动的投票，残余保护不变"的结论一致，现在有了直接观测。

## 6. 复现

```
ls /dev/*/*/business-votable/        # 路径两段都随机，用 glob
cat /dev/*/*/business-votable/curr_max/status
```

本次全量快照：`data/charge-votable/votable_full.txt`（48 个 votable / 208 行）。
