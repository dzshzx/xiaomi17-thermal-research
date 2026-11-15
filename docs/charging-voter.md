# 充电侧投票聚合（mca_voter）

本文记录`mca_voter`投票算法、`wired_thermal`十路投票与充电拓扑的对应关系。

## 当前结论速览

- 投票台账在混淆路径下，**不在** `/sys/kernel/debug`：
  `/dev/<随机>/<随机>/business-votable/<名>/{status,force_active,force_val}`
  **两段目录名每次开机都随机化**（实测 `ksm_wnuw/ngn_fsjb` → `kziymrmw/nujxhwkc` → `xcdqacew/wdlbracn`），
  必须 glob 动态发现 `/dev/*/*/business-votable/curr_max`；写死路径会让充电限流**静默失效**。
- **四种选举类型**（反汇编 + 实测双证，全设备 48 个 votable）：
  `Min`×36（初值 INT_MAX，取启用者最小）、`Max`×3（初值 INT_MIN）、`Set_Or`×6、`Set_And`×3；
  **`en=0` 客户端被完全跳过**；另有 `force_active` / `force_val` 覆盖。
- **`wired_thermal` 的 10 列 = 10 个同名 votable**（10/10 对应），10 路同时投票，
  由充电拓扑决定哪个 binding——**不需要"选列"**。
- `force_active=1` 后选举层被完全接管：`effective=DEBUG_FORCE_CLIENT`，channel/adapter/jeita 全被忽略。

**待验证**：`force_val=0` 的"停充 vs 无限制"语义未确定（高 SOC 恒压段无法区分），需低 SOC 复测。


## 1. 活的投票台账：debugfs 挂在混淆路径上

`mca_voter` 把每个 votable 导出到 debugfs，挂在两段都随机化的 `/dev/<随机>/<随机>` 下（见速览）。`business-votable` 这个目录名来自 `mca_voter.ko` 字符串表。`status` 列出全部客户端（`en=`、`v=`）与选举结果行 `effective=<客户端> type=<类型> v=<值>`，格式即 `mca_voter.ko` 的日志串 `"voting %s of val=%d, effective vote is %d voted by %s,%d"`。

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

四类各有一例实测通过（`buck_charge_curr` Min、`smartchg_delta_fv` Max、`quick_chg_disable` Set_Or、`chg_enable` Set_And）。`chg_enable` 里 `soc_limit` 是 `en=0 v=1`，被排除，否则 AND 结果不同——这条同时验证了 en=0 排除。

**全设备分布**：Min ×36、Set_Or ×6、Set_And ×3、Max ×3（共 48 个 votable）。

## 3. 覆盖机制（override）

每个 votable 另有 `force_active` / `force_val`：`force_active` 非 0 时强制生效 `force_val`，绕过选举。
对应代码 `mca_vote_override`（0xbec）与日志串 `ovrried vote %d` / `cleared ovrried vote %d`。

另有去重逻辑（`Ignoring similar vote %s of val=%d`、`same vote %s of val=%d`）：相同投票不重复触发回调。

## 4. 关键收获：`wired_thermal` 的 10 列 = 10 个 votable

10 列同时各自成为一个 votable，由当前充电拓扑决定哪个 binding，不需要选列。

| 表列（设备树注释） | votable |
|---|---|
| 5v_in | `buck_5v_in` |
| 9v_in | `buck_9v_in` |
| 5v_ichg | `buck_5v_ich` |
| 9v_ichg | `buck_9v_ich` |
| div1_single | `div1_single` |
| div1_multi | `div1_multi` |
| div2_single | `div2_single` |
| div2_multi | `div2_multi` |
| div4_single | `div4_single` |
| div4_multi | `div4_multi` |

即：`mca_charger_thermal` 按 `wired_ctrl_limit` 选出行，把该行 10 个值**分别投进 10 个 votable**；
实际走 buck-5V / buck-9V / div1 / div2 / div4 且 single 或 multi —— 由拓扑决定哪个 votable 起作用。

这解释了两个实测现象：
**只写某个冷却设备状态无效**（那只改了 vote 值，不改拓扑）；
**remove=1 后 10 路同时 en=0**（`v=22000` 保留但被排除）。

## 5. wired_thermal_remove=1 时的直接观测

remove=1 只撤 `mca_charger_thermal` 的 10 路投票；`mca_strategy_buckchg` 的 `volt_thermal_limit`（实测把 `buck_charge_curr` 压到 3000）、`jeita` 等投票者仍在工作，`curr_max` 由 channel/adapter/jeita 中最小者决定。

## 6. 复现

```
ls /dev/*/*/business-votable/        # 路径两段都随机，用 glob
cat /dev/*/*/business-votable/curr_max/status
```

全量快照：`data/charge-votable/votable_full.txt`（48 个 votable / 208 行）。
