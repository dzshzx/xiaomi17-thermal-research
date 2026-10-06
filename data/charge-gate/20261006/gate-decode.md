# 48°C 快充温度门控：驱动逆向定位（2026-10-06）

对象 mca_strategy_quickchg.ko（strategy-engineering-20261006/drivers），objdump -dr .text。
真机 1718 "temp range invalid" 对应源判定已定位，离线静态，未改任何字节。

## 判定核心：mca_quick_charge_can_tbat_do_charge（.text 833c，矩阵 admission_gate）
- 入参 x0=dev，w1=flag。被两处调用：
  - start_charging 9868：w1=#1；返回!=0 → 9870 打印 #1718 "temp range invalid" → 走拒绝（b 9830 退出）。
  - monitor_work 2158：w1=D+2816（上次档索引）；返回!=0 → info #3022 跳过本轮。
- 流程：
  1. 83a8 strategy_class_fg_ops_get_temperature → [sp+4]（0.1°C，如 480）；失败 83ac → err #1031 返回错误码。
  2. 83dc-83f8 温度换算 w3 = temp * 0x66666667 >> 34 = temp/10，整数截断为 °C（480→48，459→45）。
  3. 83f4 D+2328（温度表项数）<1 → 84a0 err #1045 返回 -1。
  4. 8438 遍历 D+2336 表，每项 0x48=72 字节：命中条件 row[+0] <= w3 < row[+4]（min<=T<max）。
  5. 命中 row[+16]==0 → 84f0 info #1050，set_fastcharge(0)，D+2840=0，返回 0（允许但禁快充）。
  6. 命中 row[+16]!=0 → 回差/升降档（D+2580 hys 状态、D+2716、D+2816 档索引），over-voltage → err #1112 返回 0（关闭）。
  7. 遍历完未命中任何行 → 84a0 err #1045 返回 -1。

## 结论
- 门控边界 = 温度表最高档的 row[+4]（max，开区间上界），非 votable、非 ATL max_current。
- 48.0°C 截断为 48，超出最高允许档 max → 返回 -1 → start_charging 打印 1718 拒绝。
- 45.9°C 截断为 45，落在档内 → 允许。真机"45.9 允许/46.0 拒绝"的整数口径由此解释。
- 温度表指针 D+2336、项数 D+2328，由 probe/DT 解析填充；判定在固定内核驱动内，shell/votable 层无法触及。
- 回差状态在 D+2580/D+2716/D+2816，绑定运行实例；USB 断开重置是上层会话清理（非本函数）。

## 接管候选（未实现，待定方向）
- A 移动表上界：运行时定位驱动实例 + D+2336 最高档 row[+4]，把 max 提到自定义温界；保留真实温度读数，仅移门限，配合自定义电流曲线限流 + 双保险丝兜底。最贴合目标 B，需内核内存写能力（真 KernelSU 内核模块或等价）。
- B hook get_temperature 下压读数：等价社区 remove_temp_limit，破坏所有依赖该读数的保护，风险最高，不采。
- C 不碰门控，48°C 退出后 buck 阶段维持可控慢充：不越界、安全，但达不到"跨 48°C 快充"。
