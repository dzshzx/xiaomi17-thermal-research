# 模块部署与验收台账

## 当前结论速览

2026-11-08：v3.0.2/3002（充电曲线每档温度改为上界，首档以下另按JEITA/过流投票钳位）与v3.0.3/3003（CPU/GPU曲线同一规则）先后发布并原地部署，未重启手机；两次WebUI改动由用户在SukiSU真实页面验收，充电与CPU曲线保存后守护重载、conf_sha一致、新首档生效。真机温度跨档切换与首档以下钳位只有离线用例。身份与读回见[data/releases/v3.0.3](../data/releases/v3.0.3/README.md)、[v3.0.2](../data/releases/v3.0.2/README.md)。

2026-11-06：v3.0.0/3000正式发布（守护改Go静态二进制xtcd，票#17），GitHub CI 42191781147成功，线上资产SHA256 `67d235c6…`；同日以`deploy_inplace.sh`原地部署到手机，440运行文件一致、配置字节不变、未重启手机。真机验收结果见下节「v3.0.0发布验收」；发布与部署身份见[data/releases/v3.0.0](../data/releases/v3.0.0/README.md)。芯片过热保护的真机触发未复现、无线充电未验，登记在下节与开放项。

2026-10-20现场复核：现役仍为v2.0.14，运行文件与仓库一致；系统已升级到OS4.0.4.0，`/odm/etc`温控文件未变，配置层有效。两次自然高温保险丝触发与恢复已有日志记录。新发现的工程问题（充电台账依赖外部debugfs挂载、守护开销主要来自子进程、保险丝轮次阻塞20–32秒、曲线无回差、生成工具与新mi_thermald不匹配）登记为第10项，证据见[data/field-review/20261020](../data/field-review/20261020/README.md)。

2026-10-12补充：v2.0.14/2014正式发布，GitHub CI38210434746成功并下载线上资产，以RENAME_EXCHANGE整目录原子部署；436运行文件、配置保留、17个降频点与315个配置哈希通过，122.49秒正常运行观察最大状态间隔3秒。身份与备份见[data/releases/v2.0.14](../data/releases/v2.0.14/README.md)；下方历史版本验收保持原日期。

核对日期：**2026-10-08（UTC+08:00）**。v2.0.13 发布与安装身份见[data/releases/v2.0.13](../data/releases/v2.0.13/README.md)（重启后验收待补）；v2.0.12/v2.0.11 见[data/releases/v2.0.12](../data/releases/v2.0.12/README.md)、[data/releases/v2.0.11](../data/releases/v2.0.11/README.md)，v2.0.10 见[data/knowledge-closeout/20261007-v2.0.10](../data/knowledge-closeout/20261007-v2.0.10/README.md)；各轮整改与验收见下方各节。

- 正式Release与本地未集成状态见项目README；本页统一维护验收结论和开放项。

## v3.0.0发布验收（2026-10-30至11-06）

清单编号对应[daemon-v3.md](daemon-v3.md)「真机验收清单」。10-30由Eta在候选v3-ae37b9b与v3-dirty-acb689bb上执行（票#17评论）；11-06由本机经反向中转adb在v3-dirty-acb689bb上执行，再部署正式包。正式包与acb689bb候选只差xtcd的构建信息（逐字节复现见[data/releases/v3.0.0](../data/releases/v3.0.0/README.md)）。

| 项目 | 结论与范围 |
|---|---|
| 1 身份、2 开销 | 符合：argv[0]为模块目录下xtcd、7线程；v2对照3.98%单核、178次fork/2分钟，v3 0.23%–0.93%、fork/exec 0；正式包部署后60秒约0.67%、子进程0 |
| 3 启动日志、13 时间戳 | 符合；退出行无时间戳与v2相同 |
| 4 配置层放置/撤下、5 GPU场景切换 | 符合（1秒轮询读回，载荷逐文件cmp一致） |
| 6 电池保险丝 | 符合：注入触发到阈值回95000约1.9秒（v2实测23–32秒）；11-05两次自然触发（50.1°C、50.3°C）同一秒先回阈值再换载荷，120秒re-arm |
| 6 芯片过热保护 | 真机未触发：10-30两次被Scene压频（最高69.8°C/91.9°C）；11-06门槛临时106°C、Scene性能档8线程满载60秒，最高102.0°C，固件把芯片稳在约101°C。判定逻辑有离线单测与v2对拍，动作路径同电池保险丝 |
| 7 ROM哈希不符 | 符合（隔离目录，真实守护与节点不受影响） |
| 8 未接电去重 | 有线符合（放行、回原厂、限流三条路径；CP保险丝跳闸后拔线仍按CP温度恢复）；无线未验（用户不使用，wireless节点存在） |
| 9 回差 | GPU（10-30）与CPU（11-06）真机符合：回差2°C时低于阈值0.1°C不出档，回差0时与v2相同 |
| 10 WebUI | 符合（11-06用户在真实页面按八步验收；保存只追加两键、权限600、守护conf_sha一致） |
| 11 ctl restart、12 退出清理 | 符合；kill -9后restart不撤销放宽、由新守护重新持有（清单已按实现改写） |
| 14 载荷选择与日志 | 符合：开机台账自然缺失4次均先保留原厂充电段再移除；限流失败每次开机1条；未接电限流档无WTR写入；boost只读时记「改回1失败」 |
| 15 对拍隔离 | 符合（修正后对拍18场景全等，Android隔离回放不再重启真实mi_thermald） |
| 未覆盖 | 芯片过热保护真机触发；无线充电；运行中台账失效、强制限流中退出 |

## v2.0.9 发布验收（2026-10-07）

候选在真机原地部署（覆盖文件后重启守护，未重启手机），证据见 [data/releases/v2.0.9](../data/releases/v2.0.9/README.md)。

| 项目 | 结论与范围 |
|---|---|
| 离线回归 | test_tj_layer 29项、test_safety 22项、test_webui_units 8组、check.sh 9项通过 |
| 配置层放置/撤下 | tj-off 撤下105文件、dynamic_tj/CPU/GPU trip回95000、mi_thermald重启、layer=off；tj-on恢复active与105000 |
| GPU场景限频 | nogpu载荷下解密配置无MONITOR-GPU/dynamic_ttj；冷启与GPU负载603样本中cdev只有0/1；gpu-stock-on/off双向切换 |
| 芯片过热保护 | 开机107.4°C及冷启负载107°C两次真实触发退回95000，冷却后恢复105000 |
| WebUI | 用户在真实SukiSU页面验收新版；完整编辑/异常输入以离线模拟覆盖 |
| 后续补验（tripfix候选） | ROM哈希不符模拟：撤下105文件、mi_thermald重启、阈值回95000，恢复后重新接管；降频点注入旧值6秒内被改正；-13定位为CPUCP经SCMI拒绝。见data/tj-layer-acceptance与data/tj-eacces |
| 电池保险丝换载荷 | 临时降低FUSE_TEMP真实触发：撤CPU/GPU曲线、充电回原厂，约15秒后换base载荷、阈值回95000、原厂GPU段生效；临时放宽re-arm后换回nogpu与105000；配置逐字节恢复 |
| 未覆盖 | 直写失败退避只有离线覆盖；-13在固件内的拒绝条件；自然高温下的保险丝触发 |

## Issue #1 复核整改（2026-10-07，v2.0.11，F1–F8与T1）

本节全文移至[Issue #1 复审整改记录](safety-audit-issue1.md)同名一节。

## Issue #1 复查追加 R1–R4（2026-10-07，v2.0.12发布）

本节全文移至[Issue #1 复审整改记录](safety-audit-issue1.md)同名一节。

## Issue #1 第三轮复审 N1–N9（2026-10-08，v2.0.12发布）

本节全文移至[Issue #1 复审整改记录](safety-audit-issue1.md)同名一节。

## Issue #1 第四轮复审 M1–M4（2026-10-08，v2.0.12发布）

本节全文移至[Issue #1 复审整改记录](safety-audit-issue1.md)同名一节。

## Issue #1 第五轮复审（2026-10-08，v2.0.12发布）

本节全文移至[Issue #1 复审整改记录](safety-audit-issue1.md)同名一节。

## Issue #1 第六轮复核 R6-1–R6-10（2026-10-08，v2.0.12发布）

本节全文移至[Issue #1 复审整改记录](safety-audit-issue1.md)同名一节。

## Issue #1 手机端复核 R7-1–R7-3（2026-10-08，v2.0.12发布）

本节全文移至[Issue #1 复审整改记录](safety-audit-issue1.md)同名一节。

## v2.0.13 真机验证（2026-10-08，候选阶段）

发布前以候选 `cand-chg-ed64066`（15:14 部署）与 `cand-tjc-ed64066`（15:44 部署，内容为正式 v2.0.13 去掉 system.prop）在真机验证，证据见 [data/webui-rewrite/20261008](../data/webui-rewrite/20261008/README.md) 与手机 thermal_work/load-observe-20261008-{1525,1548-tjc}。

| 项 | 结果 |
|---|---|
| 配置层四套载荷 | 部署后 layer active/nogpu-nochg，mi_thermald 当前场景 29 段，dynamic_ttj/专用 GPU/battery/thermal_fcc_override 段均为 0；`wired_ctrl_limit=0`、`wired_chg_curr=22000000` |
| CHG_STOCK_OFF 效果 | 16:22 充电：机身 48.8°C、电池 47.0°C 时快充芯片工作中（19.0V/1.83A），电池 6.9A 约 31W；同日下午同温度系统规则在场时 0.3–0.9A 约 5.7W。新出现投票者 `mca_thermal_fail` 把各快充通路限在 3771mA（合计约 7.5A），来源未查 |
| FUSE_CPU_KEEP=1 | 两次电池保险丝（15:28:03 485、16:05:45 487）均记 `charge only (cpu/gpu curve kept, FUSE_CPU_KEEP=1)`，CPU 冷却设备不动、RT_ALLOW 保持；载荷换回 nogpu，re-arm 后换回 nogpu-nochg |
| TJ_CURVE | 真机按芯片温度写 cdev 3/11 并持有；满负载两轮对照无改善（见 module-v2.md 3c 节与 lmh-mechanism.md），功能保留默认空 |
| WebUI snapshot/apply | `ctl.sh apply` 经 KernelSU 桥接与 /system/bin/sh -c 均写入成功；`conf_sha` 两边一致判定「已生效」；SukiSU 页面打开正常，逐项交互验收未做 |
| system.prop 刷新率阈值 | 发布后安装重启验证（见 data/releases/v2.0.13） |

## 验收矩阵

| 项目 | 证据 | 结论与范围 |
|---|---|---|
| 隔离回归 | scripts/test_safety.py、test_webui_units.js；audit-fix/android-tests.txt | shell18场景+打包1项、WebUI3组；Android模拟节点18项通过 |
| 部署身份 | data/knowledge-closeout/20261006/deployment.json | 重新下载正式ZIP、12个源码文件及11个运行文件一致；customize.sh仅安装阶段存在 |
| WebUI数字 | 用户确认GPU频率正确 | 显示通过；2026-10-06真实WebUI原值保存落盘/重载通过，完整编辑场景仍待补验 |
| 充电限流与关闭 | data/charge-acceptance/results.txt | 5000mA请求4次命中；关闭后14样本跨40秒保持原厂，配置精确恢复 |
| 总开关/GPU | data/charge-acceptance/switch-gpu-results.txt | 关闭跨39秒持续恢复；GPU 578MHz和零档分别6/6命中 |
| TERM退出/重启 | data/charge-acceptance/exit-results.txt | 4次节点检查通过，锁释放并重启；覆盖未接电、force_active原本为0的场景 |
| 用户负载观察 | data/charge-acceptance/load-20261005/ | 135样本，体感最高44.1°C；停载后上限恢复；未覆盖50/54°C曲线跨档 |
| 台账晚挂载 | 启动日志先MISSING，随后bypass | 重试路径有实机证据；运行中失效故障处理pending |
| 保险丝/re-arm | 隔离分支测试 | 真实触发、来源升级、恢复时序仍pending |

2026-10-06用户授权发布v2.0.8（历史）。连续运行观察见[module-runtime-observation.md](module-runtime-observation.md)，不把观察到节点正常读数替代完整硬件验收。工程开放项由本页统一维护，LMH研究问题由机制专题维护。

## 工程开放项

1. **验收补齐**：运行中台账失效、强制限流中退出、长时间稳定性、芯片过热保护真机触发（v3.0.0满载被固件稳在约101°C，见上节）、无线充电。WebUI完整编辑与越界输入已于2026-11-06在v3真实页面验收。电池保险丝的自然高温触发与re-arm已有两次日志记录（2026-10-16充电中、2026-10-20未接电，见第10项），触发后的检查间隔另列。
2. **传感器故障策略**：合成温度有35°C兜底；芯片温度全失读与CPU上限写失败已在issue #1候选中处理（见上节），其余节点写失败读回与异常恢复仍需系统审查。
3. **状态与并发**：充电曲线有回差（CHARGE_HYST），v3.0.0起CPU/GPU曲线也有降温回差（RUNTIME_HYST、GPU_HYST），配置变化按完整精度mtime检测；配置并发写入、陈旧锁并发接管仍开放。
4. **参数合同**：CPU旧单值零档与独立withdraw的兼容；配置严格格式、阈值关系及字段范围的统一校验。正式config.default.conf与现场配置中的CPU曲线注释仍写Hz，实际值及解析使用kHz；保险丝注释未区分电池/CP来源，实际CP分支仅撤充电。当前解释以module-v2.md为准，注释修订待纳入下一模块候选，现场配置保持原字节。
5. **充电语义**：5000mA强制限流与实际电流响应已验证；force_val=0和全过程单位/边界标定仍开放。issue #1 第五轮C1：force_active=1后channel/adapter/jeita等投票被忽略，曲线值高于JEITA等投票时以曲线为准；2026-10-08用户决定维持此设计（见module-v2.md第2节），只修正adapter钳位（按en判断，en=1且v=0交给系统）。
6. **可观测性建议**：可分别显示模块上限、最终策略上限和固件上报限值；尚未实现，也不把频率读回自动当硬件测量。
7. **发布过程**：本地release.sh的失败重试与CI并发仍应按实际阶段检查；手动触发CI已改为按标签构建、同版本覆盖需显式勾选（issue #1 第五轮D1），未在GitHub上实际运行验证；详见release-flow.md。
8. **扩展快充有限许可**：隔离规范模型及真实指令组合通过；真实内核期限/独立撤回、表读写与缓冲生命周期、CP停机确认/恢复和最大响应延迟仍未实现或验证；用户已选定目标温界52°C，尚无实现候选。BAA不能以返回0或旧指针写回作为完整提交/恢复。有限许可合同、影子表生命周期与接入覆盖矩阵三个研究原型的脚本、数据与文档已删，只在Git历史中。新增真实指令证据显示切根/拒绝后status仍可达旧子表，同index换表也可能保留旧别名；停止只同步取消VFC，不当作全读者排空，实际接入必须覆盖持久引用与读写者。接入覆盖矩阵已把20个别名访问点、5工作项、BAA写者和remove逐行绑定模型义务并通过15项绑定测试，但每一行的适配均未实现。2026-10-06真机三次跨越确认48°C退出、同会话45.9°C再进入及重插清零回差；运行时内核模块改表因MODVERSIONS且无Module.symvers、无内核内存通道而不可行，dtbo改表技术可行但属持久分区修改，未生成候选，研究暂停，见[模块运行观察](module-runtime-observation.md)。

9. **守护开销与检查间隔（2026-10-12）**：overhead-f6562e70候选于13:29部署，同逻辑已随v2.0.14正式发布并于14:03以线上资产原子切换，436运行文件一致、配置字节不变、未重启手机。部署前后短窗真实守护CPU单核31.89%→12.52%，频率/活动不完全匹配，不作为严格同条件能量收益；两短窗状态间隔最大3秒，同值mtime热重载及17个降频点读回通过。周期观察和证据见[守护开销](daemon-overhead.md)及[部署验收](../data/daemon-overhead/20261012/deployed/README.md)。既有隔离回归/双Shell通过；原版本15分钟观察的14/23秒状态间隔为历史，非保险丝直接测量。待验：情境匹配电量A/B、自然高温与异常恢复/换载荷最长检查间隔；异常路径仍可能阻塞。NekoBox唤醒随后核查，不把CPU占用当功耗比例。
10. **2026-10-20现场复核发现（只读，均未实施）**：证据与边界见[data/field-review/20261020](../data/field-review/20261020/README.md)。
    - 充电台账：本次开机前50.5小时`/dev/*/*/business-votable`无匹配，模块无法控充电，配置层仍删除原厂充电段，期间只剩JEITA与电池保险丝；debugfs挂载点与scene-daemon启动同秒出现，挂载方未确认。待做：查明台账来源与自备挂载方案、台账不可用时不选nochg载荷、WebUI显示“控制不了充电”、失败日志去重。
    - 开销：守护开机以来单核18.8%，每轮约62次fork、14次exec，87%CPU在子进程。2026-10-20已构建候选`overhead2-633cb7cf`：命令替换改为直接写变量、去掉每轮固定外部命令、状态文件复用本轮读数，两秒周期与安全读回不变；隔离回放输出一致，当晚以`overhead2-64a2a97`包原地部署，每轮子进程与守护CPU占用大幅下降，数字见[守护开销](daemon-overhead.md)「2026-10-20第二轮」一节。待做：长时间运行观察。
    - 保险丝轮次：配置层切换排在`tj_step`前，两次实测芯片阈值晚23–32秒到95000，期间曲线与Tj保险不评估。待做：调整顺序并复测最长间隔。
    - CPU/GPU曲线无回差：107小时日志669/456次切换，多数很快折返，挤占日志。待做：回差与日志合并，重要事件单独保留。
    - 未接电时每轮写WTR/force_active并读cp_master三节点，内核每轮报错。待做：读回不同才写、只在接电时读CP节点，需插拔实测等价。
    - 生成工具：现役mi_thermald `df25b03d…`与codec固定的`adb34dae…`不同，四种载荷组合均拒绝生成；当前载荷因`/odm/etc`未变仍有效。待做：对新ELF重新审查编解码后再更新固定值。
    - v3进展（2026-10-30，票#17）：保险丝轮次顺序、未接电去重、CPU/GPU回差已在首个候选v3-ae37b9b实现；真机测得电池保险丝触发到阈值回95000约1.9秒，拔线后放行与回原厂路径不再写WTR，GPU回差真机对照见票。用户重启后实测台账晚约3分钟出现，期间电池到48.1°C；第二个候选据此实现：台账不可用、充电温控关闭或电池温度读不到时不选nochg载荷，限流失败日志连续只记一条，未接电时限流路径也读回不同才写，boost写后读回（docs/daemon-v3.md第4–7项），并修正测试隔离（第8项，Eta上跑测试曾两次重启真实mi_thermald）；第二个候选v3-dirty-acb689bb已原地部署并读回（票#17 issuecomment-6519119475）：真机台账可用时选nogpu-nochg，隔离回放中台账缺失选nogpu且保留日志与限流失败日志各1条，未接电限流档60秒无守护WTR写入，boost只读时记“改回1失败”，守护单核0.23%、fork/exec 0。真机台账自然缺失（开机）与接电时每轮写待下次开机/插线观察。仍未做：台账挂载方与自备挂载、WebUI明确提示“控制不了充电”、开机到守护启动前约45秒仍沿用上次载荷。2026-11-06：v3.0.0正式发布并部署（见上节）；保险丝轮次顺序、未接电去重、CPU/GPU回差三处随v3实现并真机验收，开机台账自然缺失4次读回均先保留原厂充电段。本项仍开放的只剩上句所列三处与生成工具。

## 修复范围与验证留档

以下为2026-10-05各阶段记录，保留当时的实验范围；当前状态统一以以上矩阵为准。

### 修复范围


- 总开关、充电曲线关闭、无电池读数、限流失败：恢复原厂，不再退化为放行。
- 充电动作每轮按模式执行，移除状态机中无条件 REASSERT 写 1；旧配置键继续解析但不再控制独立重写路径。
- 启动 IDLE -> ARMED 只改状态，不提前调用 bypass。
- 退出 cleanup 恢复 wired_thermal_remove=0，并清除 force。
- 台账未就绪时每轮重新发现；限流写入失败或读回不符时不再显示 limit 成功。
- CP die 跳闸保留 CPU/GPU 曲线；电池跳闸仍撤回两者。GPU 与 CPU 共用 RT_ALLOW 判定。
- GPU 曲线使用单值解析器，零值档明确映射 state 0，不再跳过；不等于交还原厂，交还仍使用 GPU_WITHDRAW。
- GPU 编辑器 Hz -> MHz 除以 1000000，修复普通档和自定义当前值的标签。
- 构建包加入 gpu_freq_table.conf；配置重载时同时重置 GPU 默认值，避免删键后沿用旧值。

## v2.0.8 安装候选身份（历史）

验收结论由上方“验收矩阵”引用。

- 候选：`xiaomi17_charge_thermal_v2.0.7_audit-test_10bec37e.zip`，12文件、32199字节。
- SHA-256：`10bec37eb03cf7d18f452c3b0935c5b1c338a486cf2af2ebc7825f8ef12c4a93`。
- 版本标记：v2.0.7 / versionCode 2007；身份核验使用ZIP哈希与文件内容，而非版本字符串。
- 逐文件核验见`data/knowledge-closeout/20261005/deployment.json`。包内12文件均与源码一致；安装目录中11个对应文件一致，customize.sh为安装阶段文件，其安装后缺失单列记录。
- 默认保险丝为电池48°C、CP die85°C；本次用户配置快照为55°C/110°C。现场配置属于用户实验选择，不当作默认建议。

## 首次隔离验证

`uv run --script scripts/test_safety.py` 从真实 run.sh 提取函数和分支，在临时普通文件上执行。
覆盖 18 个状态/失败场景，加上真实打包器的 GPU 表入包断言，共 19 项。
修复前最初的 9 项中 7 项失败、2 项对照通过；修复后全部通过。
通过 EXPORT_SHELL 可导出相同 shell 用例到 Android 执行；仍仅使用临时普通文件。

```sh
uv run --script scripts/test_safety.py
EXPORT_SHELL=/指定的共享路径/xtc_safety_test.sh uv run --script scripts/test_safety.py
# 在 Android 中执行导出的脚本，不读写实际温控节点
sh /对应的设备路径/xtc_safety_test.sh
```

Android Shell 的 18 项用例通过；限流写失败用例故意将 force_val 建为目录，预期出现写失败诊断。
`node scripts/test_webui_units.js` 另有 3 组检查：页面 JS 语法、GPU 1200MHz/578MHz 标签、充电状态含恢复失败的显示；已接入 CI。
仓库 9 项守卫通过；CI 和模板均接入隔离测试。

这些测试不证明内核设备写入一定生效，不代替硬件负载测试，也不证明 KernelSU 桥接端到端正常。
没有执行会停止真实守护并写 sysfs 的 scripts/test_module.sh。

## 首次隔离验证时的开放项

研究中的低 SOC force_val 语义、曲线迟滞、传感器异常整体降级策略、陈旧锁并发接管、
配置并发写入/秒级 mtime 漏重载、旧 CPU 单值零档兼容等仍需独立审查与回归。


## 安装后的受控充电验收

用户已刷入候选包，并确认 GPU 频率数字显示正确（未据此推定保存按钮已验收）。
安装后的 run.sh、WebUI、标定表与候选 ZIP 字节一致。
经用户明确授权执行短时 5000mA 曲线及充电关闭测试，不改保险丝、不加负载。
证据：`data/charge-acceptance/results.txt`。

- 限流 4 次采样全部 force_active=1、force_val=5000、WTR=0；effective 为 DEBUG_FORCE_CLIENT v=5000。
- 电池侧实际电流从约 8.45A 降到 2.88–3.51A；限流值不等于电池端精确定流。
- 关闭后 14 次采样跨 40 秒，全部 force_active=0、WTR=0、ch_mode=original，thermal 投票接管（300–500mA）。
- 全程 CPU/GPU active=1，未误撤运行曲线。
- 已恢复原配置，config.before/config.after 字节完全一致；恢复后按原曲线进入 bypass。
- 节点断言失败数为 0；未进行高温保险丝触发、真实台账丢失故障注入或退出清理的硬件测试。

本节记录2026-10-05候选安装后的充电验收。后续部署和发布状态见本页顶部矩阵。

## 总开关与 GPU 真机追加验收

证据 `data/charge-acceptance/switch-gpu-results.txt`。用户授权继续验收，仅临时调整开关和 GPU 曲线，不改保险丝、不加负载。

- 总开关关闭后 14 次采样跨 39 秒，持续 WTR=0、force_active=0、cpu_nolimit_temp=0，mode=IDLE，CPU/GPU active=0。
- GPU 曲线设为 578MHz：6/6 样本 cur_state=8，max_gpuclk=578000000。
- GPU 曲线设置后续零值档：6/6 样本 cur_state=0，max_gpuclk=1200000000，证明不再沿用上一限频档。
- GPU 测试期间充电保持原厂保护；结束原配置逐字节恢复，模块恢复 ARMED 与原曲线。
- 节点断言失败为 0。这里验证的是上限，不是负载下实际时钟。
- 总开关关闭期间 GPU state=0 不表示原厂必然立即施加温度限制；这里只确认模块撤回持有，不能从该读数推断原厂策略刷新时序。

本组开关/GPU实验未覆盖TERM退出、保险丝触发/恢复、台账运行时失效和WebUI保存。后续TERM及WebUI原值保存的验收见下文和顶部矩阵。

## 守护退出与重新启动真机验收

证据 `data/charge-acceptance/exit-results.txt`。本次未接电、不改配置；精确验证 PID 对应模块 run.sh 后发送 TERM。
- 退出前 WTR=1、nolimit=51000；退出后四次采样均 WTR=0、nolimit=0、force_active=0、boost=1，锁目录消失。
- 使用 ctl.sh restart 恢复，PID 4778 -> 11260，状态 ARMED、CPU/GPU active=1，按原曲线重新工作。
- 配置前后逐字节一致，断言失败为 0。
- 本次 force_active 原本为 0，因此未覆盖“强制电流生效中退出”的硬件场景。
- 重启守护后的单点 p0_max/p6_max 未达请求上限；不能仅据此归因，也不把曲线请求值等同最终聚合值。
- 本轮没有执行保险丝触发、台账失效注入或 WebUI 保存测试。

## CPU/GPU 用户负载观测（2026-10-05）

原始采样存 data/charge-acceptance/load-20261005/。用户运行负载，助手只读监控，未改曲线或保险丝。
共 135 个采样；电池最高 40.4°C，合成体感最高 44.1°C，cpu_therm 最高 66.297°C。
体感未达到 GPU 50°C 或 CPU 54°C 降档点，因此本轮不构成高温跨档/保险丝验收。
负载期间模块仍请求满频，LMH 上限曾收紧；GPU 实际上限波动来源未单独隔离。
结束后 CPU 上限与 LMH 恢复 3628800/4608000，GPU 上限恢复 1200000000，模块 ARMED，未见保险丝触发。
用户告知结束后已停止监控后台任务 dm_e810231a。各节点顺序采样，不能假定同一行原子一致。

## v2.0.8发布前WebUI验证

真实SukiSU模块页面执行原值保存后，配置mtime从1791205916更新为1791217537，守护记录重载。前后内容SHA-256一致。证据：data/releases/v2.0.8/webui-save.json。验证范围为该原值保存操作，完整编辑与异常输入仍分开记录。

### 2026-10-06 00:30发布阶段设备快照（历史）

v2.0.8已发布，设备仍运行v2.0.7标记候选。WebUI原值保存验证之后，00:29:53又出现配置重载，GPU_CURVE变为`200:1200000000 550:1100000000`；此次发布过程保留该运行时新值，不回写旧快照。它不属于安装包默认值变更。
