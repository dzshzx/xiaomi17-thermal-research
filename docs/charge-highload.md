# 充电时跑高负载的 CPU 上限

## 当前结论速览

tdie来源只交还充电，CPU/GPU按体感曲线继续；电池来源默认同样保留曲线，FUSE_CPU_KEEP=0时撤回运行侧（实现与理由见 `module/v3/daemon/internal/engine/loop.go` 的 fuseStep 与 TRIPPED 分支注释）。验收状态见[safety-audit.md](safety-audit.md)。
控制解耦不等于各部件热状态彼此独立。证据：`data/charge-highload/`。

## 实测结论

- 只插电、不加负载时不触发限频（`charge_load.csv` 的 IDLE 段 30/30 样本全程 `p0max=3628800`、`p6max=4608000`）。触发条件是充电加持续高负载的叠加。
- 充电加 8 线程满载、撤销全部充电热控后，CP die 约 54 秒到 3 分钟冲到 tdie 保险丝阈值；tdie 保险丝曾连带撤 CPU 曲线时，trip↔re-arm 约 1.5–6 分钟一个周期（`trip_cycle.log`）。
- CPU 被压在 1.3–1.5GHz 时 `lmh0/lmh6` 显示不限：限频来自交还后的工厂 SS 表（45°C 就给 1324800），不是 LMH。LMH 只在不充电的纯满载下成为约束（Tj 93–94°C）。

## 设计取舍

- CP 过热时让 CPU 也退让，若要做，作为独立可选开关，不默认绑在 tdie 保险丝上。
- re-arm 后 `charge_bypass` 撤销全部充电热控，会让 CP 很快再过热。「放行时保留温和充电上限」这一改法未采用；`chargeBypass` 仍撤销全部热控投票（`module/v3/daemon/internal/engine/charge.go`），限流由充电曲线的 force_val 路径负责。
