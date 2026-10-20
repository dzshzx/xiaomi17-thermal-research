# 模块部署与验收台账

## 当前结论速览

2026-10-20现场复核：现役仍为v2.0.14，运行文件与仓库一致；系统已升级到OS4.0.4.0，`/odm/etc`温控文件未变，配置层有效。两次自然高温保险丝触发与恢复已有日志记录。新发现的工程问题（充电台账依赖外部debugfs挂载、守护开销主要来自子进程、保险丝轮次阻塞20–32秒、曲线无回差、生成工具与新mi_thermald不匹配）登记为第10项，证据见[data/field-review/20261020](../data/field-review/20261020/README.md)。

2026-10-12补充：v2.0.14/2014正式发布，GitHub CI38210434746成功并下载线上资产，以RENAME_EXCHANGE整目录原子部署；436运行文件、配置保留、17个降频点与315个配置哈希通过，122.49秒正常运行观察最大状态间隔3秒。身份与备份见[data/releases/v2.0.14](../data/releases/v2.0.14/README.md)；下方历史版本验收保持原日期。

核对日期：**2026-10-08（UTC+08:00）**。v2.0.13 发布与安装身份见[data/releases/v2.0.13](../data/releases/v2.0.13/README.md)（重启后验收待补）；v2.0.12/v2.0.11 见[data/releases/v2.0.12](../data/releases/v2.0.12/README.md)、[data/releases/v2.0.11](../data/releases/v2.0.11/README.md)，v2.0.10 见[data/knowledge-closeout/20261007-v2.0.10](../data/knowledge-closeout/20261007-v2.0.10/README.md)；各轮整改与验收见下方各节。

- 正式Release与本地未集成状态见项目README；本页统一维护验收结论和开放项。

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

来源：[issue #1](https://github.com/dzshzx/xiaomi17-thermal-research/issues/1)，基线cd3b6c6（与v2.0.10模块源码相同）。每项先加入修复前失败的回归，再修复。候选issue1-991bead4已原地部署并完成真机与WebUI验收，证据见[data/releases/v2.0.11](../data/releases/v2.0.11/README.md)；故障注入类项（F3–F6）只在离线与手机临时目录覆盖。

| 项 | 状态 | 修复与回归 |
|---|---|---|
| F1 首装空充电曲线 | 已修（候选） | load_conf把空值与缺键同等处理为内置默认；test_safety以真实customize.sh首装后验证40/45/48°C边界、升级保留原配置字节、显式值（含RUNTIME_WITHDRAW=0）保留 |
| F2 空CP保护字段被保存为110°C | 已修（候选） | WebUI默认值表与load_conf逐键一致（测试解析run.sh核对），0/非数字按守护同样回落；过热保护面板与曲线草稿按生效值显示 |
| F3 芯片温度全失读被当作降温 | 已修（候选） | tj_max无有效读数时输出空；保护中保持保护且不计冷却，未在保护中标记fault并回95000，读数恢复后按正常逻辑计时；state增加tj_sensor；test_tj_layer新增7项 |
| F4 CPU上限写失败仍放宽原厂表 | 已修（候选） | set_cpu_state要求两簇节点存在、写入成功且读回一致；先写上限再写cpu_nolimit_temp，失败时撤豁免并报rt_desc=error，下一轮重试；test_safety新增7项 |
| T1 夹具漏抽tj_conf_check | 已修 | 补抽真实函数并检查load_conf返回值；未声明的stderr一律判失败，故障注入用例显式声明允许的诊断 |
| F5 配置层撤不净仍报关闭 | 已修（候选） | layer_revert只要本模块文件在场就先把dynamic_tj写回95000；删不净返回失败，调用方报layer=error:revert（不报off/skip），30秒重试；期望清单缺失时先撤下再skip；退出清理在error状态也回95000；uninstall删不净时保留清单。test_tj_layer新增6项 |
| F6 载荷升级后旧文件不被认领 | 已修（候选） | 所有权依据改为模块清单与数据目录记录的并集；数据目录记录保留目标目录中仍存在的旧条目，被覆盖或撤下后才去掉；按文件去重计数。test_tj_layer新增6项（部分/全部哈希变化、关闭撤下、新守护接管、记录清理、他人文件仍保护） |
| F7 保存等待期间的新草稿被清空 | 已修（候选） | 只清掉确实写出的那一版草稿，等待期间的新改动保留并提示；保存中重复点击忽略；中途失败时保存栏照实刷新。test_webui_units截取页面真实函数、可控桥接Promise测4个场景 |
| F8 部署cmp失败仍重启 | 已修 | 备份先核对；任一复制或cmp失败不重启，按备份逐文件回滚并核对（退出码1），回滚未确认退出码2。新增test_deploy_inplace.py 6项 |

离线：check.sh 9项、test_safety 34项+打包1项、test_tj_layer 51项+卸载1项、test_webui_units全部、test_deploy_inplace 6项通过。每项回归先在修复前确认失败。手机端（只读写/data/local/tmp/eta临时目录，未碰温控节点和模块目录）：test_safety导出34项与test_tj_layer 51项在mksh与busybox ash下通过；deploy_inplace.sh以真实busybox unzip/cp/cmp跑正常、复制后不一致、复制失败、回滚也失败4例通过。WebUI保存竞态测试使用最小DOM替身，真实页面仍需用户验收。原厂共享节点的读回竞争（其他控制方在写入与读回之间改写cur_state）会被判为写失败并撤豁免，属于保守方向，真机频度待观察。

## Issue #1 复查追加 R1–R4（2026-10-07，v2.0.12发布）

来源：issue #1 中对v2.0.11的独立复查（基线1f5edcf）。四项均先在临时目录用当前真实函数复现、加入修复前失败的回归，再修复；未部署到手机，等待远端复审后再定候选与发版。

| 项 | 修复与回归 |
|---|---|
| R1 保存成功后基准未更新 | 保存确认后立即把写入值记为新基准（CONF），不等页面刷新；正在保存的曲线期间的编辑一律保留为草稿（包括改回原值），结束后与新基准相同的草稿才清除；失败项不更新基准。test_webui_units新增4个场景（保存中选回原值、刷新前只改缓冲、保存中放弃、失败不更新） |
| R2 只含空白的值 | load_conf对键与值去掉首尾空格、制表符与CR，只剩空白等同缺键，与页面trim一致；顺带修正行尾空格让数值项回落默认、CRLF配置行的问题。test_safety新增3项 |
| R3 所有权清单写入失败仍接管 | layer_record写临时文件失败或替换失败即返回失败；应用前记录失败不放文件（已有文件按清单撤下），报layer=skip:record_failed并30秒重试；复制后更新记录失败则撤回刚放的文件；原先已接管时，撤下/跳过前先回95000，即使所有权记录已丢失也不残留放宽。test_tj_layer新增5项 |
| R4 交还原厂限频失败后不再重试 | nolimit_off以读回0为准，交还未确认时rt_desc=release_error并保留待重试，下一轮继续撤（过热交还、关闭CPU曲线、电池保险丝路径均覆盖）；冷却设备归零只尽力一次，不与原厂争写。WebUI提示“CPU没能交还系统”。test_safety新增5项 |
| 部署脚本补充 | chmod失败纳入回滚；文件已更新但守护重启未确认时退出码3（不再与“未部署”共用1）；头注释改为如实说明覆盖期间守护会读取载荷。test_deploy_inplace新增2项 |

离线：check.sh 9项、test_safety 42项+打包、test_tj_layer 56项+卸载、test_webui_units全部、test_deploy_inplace 8项通过。手机临时目录（不碰温控节点和模块目录）：test_safety导出42项与test_tj_layer 56项在mksh与busybox ash下通过。部署脚本新增两例只在离线临时目录覆盖。

## Issue #1 第三轮复审 N1–N9（2026-10-08，v2.0.12发布）

来源：issue #1 中对c729dd7的独立复审。N1、N4–N9先在临时目录用当前真实函数复现，N2、N3由代码确认；每项先加修复前失败的回归，再修复。未部署到手机。

| 项 | 修复与回归 |
|---|---|
| N1 交还重试反复清零冷却设备（c729dd7引入） | 首次交还撤豁免并把两簇冷却设备归零一次；交还未确认后的重试只重写cpu_nolimit_temp，原厂在两轮之间写入的限频保留。test_safety新增5项（过热交还、关闭CPU曲线、电池保险丝三条路径，首次仍归零，恢复后重新接管） |
| N2 旧配置快照覆盖新基准 | 所有改配置的命令经confRun，成功后把写入值并进基准；loadConf记录写入序号与进行中写入数，读配置期间有任何写入（含失败）就丢弃该快照 |
| N3 芯片面板保存后基准未更新 | 芯片面板、过热保护面板与开关都经confRun，成功即更新基准，失败不更新。test_webui_units新增4个场景 |
| N4 ctl fuse吞掉写入失败 | set_kv任何一步失败返回1并读回确认；fuse校验数字、逐项检查，失败从stderr报具体哪一项没写入并返回非零。test_safety新增3项（调用真实ctl.sh） |
| N5 零值末档丢失回差 | 曲线零值档进入原厂时保留档位记录；关闭充电温控、保险丝或出错仍清空。test_safety新增3项 |
| N6 清单路径被目录占住误判成功 | layer_record拒绝非普通文件或符号链接的目标，替换后核对落盘内容哈希。test_tj_layer新增1项 |
| N7 复制中途失败留半文件 | 每个载荷先写同目录隐藏临时名、核对哈希后改名；同步前清理本模块残留临时文件，他人隐藏文件不动。test_tj_layer新增4项 |
| N8 撤下后服务重启失败不再重试 / N9 阈值回写失败不再补偿 | 撤下后的dynamic_tj读回95000与mi_thermald重启确认分别记待恢复；未确认时报layer=error:restore（不报off/skip），30秒重试；重新接管时清除。WebUI提示“系统温控还没确认恢复”。test_tj_layer新增5项 |

离线：check.sh 9项、test_safety 53项+打包、test_tj_layer 67项+卸载、test_webui_units全部、test_deploy_inplace 8项通过。手机临时目录（不碰温控节点和模块目录）：test_safety导出53项与test_tj_layer 67项在mksh与busybox ash下通过（ctl.sh读回用toybox grep）。

## Issue #1 第四轮复审 M1–M4（2026-10-08，v2.0.12发布）

来源：issue #1 中对c19f11e的复审，均为P3。M1、M2、M4与ctl.sh文字项先在临时目录用当前真实函数复现，M3由代码确认；回归先确认修复前失败（“退避期间阈值仍每次重试”为新退避的保护用例，修复前即通过）。未部署到手机。

| 项 | 修复与回归 |
|---|---|
| M1 恢复确认持续失败时主循环周期阻塞 | 服务重启连续失败后按重试机会退避，第n次失败后跳过0/1/3/7/9次（约30/60/120/240/300秒封顶）；阈值回写不受退避影响，每次重试都做；新删文件或重新接管成功时计数清零。主循环同步逻辑抽为layer_tick供测试。test_tj_layer新增3项（300秒内重启4次、等待80次，此前10次/200次） |
| M2 部分撤下时推迟重启 | 选择“有文件被删就立即重启”：error:revert期间已删文件即重启服务回到原厂规则，未确认的并入待恢复按退避重试；之后没有新删除的重试不再重复重启。test_tj_layer新增2项 |
| M3 error:restore徽标显示“撤回失败” | 单独显示“待恢复”（警告色），error:revert仍为“撤回失败”。test_webui_units补断言 |
| M4 临时文件只在接管路径清理 | layer_drop、layer_revert与uninstall.sh同样清理本模块.xtc.*.tmp。test_tj_layer新增2项，卸载用例加残留临时文件 |
| 文字项 ctl.sh set_kv | `:`为特殊内建，dash下重定向失败直接退出；复审建议的`{ :; }`写法实测仍会退出，改用普通内建`true`。test_safety新增1项（文件名超长使临时文件建不出，dash下返回1、配置不变） |

离线（sh与dash各一遍）：check.sh 9项、test_safety 54项+打包、test_tj_layer 74项+卸载、test_webui_units全部、test_deploy_inplace 8项通过。手机临时目录（不碰温控节点和模块目录）：test_safety导出54项与test_tj_layer 74项+卸载在mksh与busybox ash下通过。

## Issue #1 第五轮复审（2026-10-08，v2.0.12发布）

来源：issue #1 中对7db2f6e的第五轮复审与扩大排查。均已处理（C1按用户决定维持设计并修正钳位）；M-1、M-2、M-3、L1、L2、L3、W1、W2、W4（守护侧）、P3读数/换行/前导零/rt_desc、ctl键名与换行、部署脚本两项均先用修复前代码跑新回归确认失败（与复审给出的复现一致，如L3修复前300秒内重启服务10次）；D1–D4、L4、C2、W3、W5由代码确认。未部署到手机。

| 项 | 修复与回归 |
|---|---|
| D1 手动触发CI构建分支HEAD并覆盖资产 | 手动触发必须填已存在标签，按refs/tags检出并断言HEAD=标签提交；Release已存在时远端资产哈希不同默认失败，需勾选overwrite；CI增加test_deploy_inplace，标签经环境变量传入并校验 |
| D2–D4 发布流程 | 只有版本最高的标签设为最新；release.sh要求在main分支、查远端标签、打标签前跑五项离线检查，CI已建好Release时只更新说明 |
| C1 强制限流盖过JEITA等原厂投票 | 用户选择维持“曲线优先于JEITA等原厂温控投票”并写入合同；修正adapter钳位：此前不看en（en=0的旧值也会钳）且把v=0当作读不到，现按en判断，en=1且v=0不强制、交给系统并保留档位。test_safety新增6项（修复前2项失败） |
| L1 接管后服务重启未确认不再重试 | 记为待重启（state layer_reload=1，WebUI“待生效”），30秒复核按同一退避重试。test_tj_layer新增2项 |
| L2 待恢复只在内存 | 写入$DATA/layer.pending，新守护启动读回按error:restore补做，确认后删除；卸载也补做。test_tj_layer新增3项+卸载1项 |
| L3 撤不掉的旧文件引发每30秒重启服务 | 待重启时新删文件不清零退避；本轮新放、目标原本不存在的文件被撤下不算需要重启。test_tj_layer新增2项 |
| L4 FATAL退出在trap之前 | 退出前撤豁免、撤下配置层并删锁 |
| M-1 陈旧锁PID恰为自己 | 存活判定排除$$。test_safety新增1项（以$SELFDIR/run.sh脚本身份运行） |
| M-2 多条路径无条件清零共享cdev | 电池保险丝、cleanup、模块目录消失只在RT_ACTIVE/GPU_ACTIVE=1时清零对应冷却设备，交还未确认时只撤豁免；GPU进入交还区同样只在持有时归零。test_safety新增5项 |
| M-3/C2 强杀后残留放宽 | 新守护以RT_REL=1起步，首轮只撤豁免；ctl restart强杀后撤force_active/WTR/豁免、boost复位，并按state.txt的layer回写95000；run.sh不存在返回1。test_safety新增6项 |
| W1 不限制+跟随存成T:0 | 序列化为T:0/0；新增serRt→ctl字符集→curve_lookup_rt往返测试 |
| W2 页面回落不完整 | cv补0/1开关、TJ_*（与tj_conf_check逐组对照7组）、CHARGE_HYST、交还温度非数字回落 |
| W3 保护行不看ENABLE/ALIVE | 后台未运行、总开关关闭或state超过15秒未更新（新增ts_epoch）时保护行与芯片页状态不显示“监视中/生效” |
| W4 上限不高于恢复温度时反复跳闸 | 守护解除条件加T<FUSE_TEMP、CP<TDIE_FUSE；面板要求上限高于恢复温度。test_safety新增3项 |
| W5 待恢复文案写死30秒 | 改为“稍后自动重试” |
| P3（已处理） | 配置最后一行无换行（load_conf与set_kv）、带空格同名键（ctl get/set按守护规则，同名取最后）、ctl set拒绝换行与非法键名、enable只认0/1、read_temp只接受可选负号加数字、数值前导零按十进制、rt_desc=error不残留、boost节点缺失不刷日志、CONF_MT在读配置前取、ctl无参数显示用法、ctl MODDIR可由XTC_MODDIR覆盖、芯片表盘在fuse/fault时按95°C、面板保存完成只关闭自己、deploy_inplace拒绝根目录不是本模块的ZIP且备份缺失时不删光模块目录（test_deploy_inplace新增2项）、check.sh第8项任一workflow缺失判失败、卸载用例随TEST_SHELL |

未处理的P3：保险丝或配置层非active期间Tj保护状态清零、文件被外部删掉后关闭不重启服务、force_active写失败仍写force_val=0、充电曲线图在首个零值档截断、check.sh其余假阴性、actions未锁SHA、build_module_zip文件清单守卫。

离线（sh与dash各一遍）：check.sh 9项、test_safety 83项+打包+陈旧锁、test_tj_layer 81项+卸载2项、test_webui_units全部、test_deploy_inplace 10项通过；test_safety与test_tj_layer另以手机的mksh与busybox ash解释器（Debian工具集）各跑一遍通过。手机临时目录（toybox工具集，不碰温控节点和模块目录）：test_safety导出83项在mksh与busybox ash下通过。

## Issue #1 第六轮复核 R6-1–R6-10（2026-10-08，v2.0.12发布）

来源：issue #1 中对a2e0245的第六轮复核。第五轮各项除下列缺口外复核成立；本机在任务分支修复，新增用例均先在修复前代码上确认失败；合入前经非作者审查（含CI改动），其三条建议已一并修复。未部署到手机。

| 项 | 修复与回归 |
|---|---|
| R6-1 CI下载失败被当作“没有资产”而覆盖 | 先列远端资产名；资产存在但下载失败直接失败，内容不同未勾选overwrite失败，资产不存在才补传。workflow片段以替身gh对照12个场景 |
| R6-2 WebUI忽略layer_reload | 待重载且涉及GPU段（切到nogpu或GPU_STOCK_OFF=1）时GPU行“待生效”，总状态不宣称已切换（电池过热时为“正在交给系统”并保留恢复条件）；GPU_STOCK_OFF=0下首次接管仍显示系统默认。test_webui_units新增2段 |
| R6-3 撤下/接管途中被结束丢失待重启 | 动服务已加载文件前先写盘“需重启服务”（只撤本轮新放文件时还原），cleanup保存待恢复。test_tj_layer新增7项（截取真实cleanup，TERM注入） |
| R6-4 连续restart出现两个守护 | 强杀后不删锁；以锁内PID认定另一次重启起的守护（不持锁的同名进程不算），有则不恢复不另起；否则先撤销放宽，被杀守护仍未结束时不启动新实例并返回1。restore_stock节点可由XTC_SYSROOT覆盖供测试。test_safety新增4项 |
| R6-5 set_kv的echo解释反斜杠 | 改printf，set拒绝反斜杠。test_safety新增2项 |
| R6-6 空值同名键取值不一致 | ctl get与WebUI parseKv跳过空值、取最后一个非空值。test_safety新增4项、test_webui_units新增1段 |
| R6-7 只比对zip | zip与.sha256分别核对，只缺.sha256时补传 |
| R6-8 rc标签抢走“最新” | 最高标签只取vX.Y.Z |
| R6-9 部署测试未单独覆盖id=other | test_deploy_inplace新增1项 |
| R6-10 芯片卡不判过期、阈值偏紧、预览不刷新ts_epoch | 芯片卡经存活/过期判断；阈值30秒；webui_mock_test回放刷新ts_epoch。test_webui_units新增2段 |

离线（sh与dash各一遍）：check.sh 9项、test_safety 95项、test_tj_layer 90项、test_webui_units全部、test_deploy_inplace 11项通过。未在手机mksh、busybox ash与toybox下运行；restart并发用例依赖Python与setsid，只能在本机运行。workflow改动未在GitHub实跑。

## Issue #1 手机端复核 R7-1–R7-3（2026-10-08，v2.0.12发布）

来源：手机端对8f2aeb9的复核（issue #1评论）。第六轮各项在手机mksh、busybox ash与toybox导出版下成立，WebUI“待生效”、过期/未运行、空键覆盖值保存在模拟页面通过。

| 项 | 修复与回归 |
|---|---|
| R7-1 总览CPU/GPU卡不判存活与过期 | 新增pure函数cpuCard/gpuCard，gl非空时显示原因、数值为“—”；芯片卡副标题同样改为原因。test_webui_units新增1段（修复前代码缺函数失败） |
| R7-2 daemon_pids每次3–7秒 | 改为一次`grep -l`扫/proc/*/cmdline，模式里的点按BRE转义，grep不匹配自身；手机实测约0.04秒，mksh、toybox、busybox ash结果与逐个扫描一致 |
| R7-3 测试可能结束真实守护 | test_safety的CTL前缀默认设置XTC_MODDIR为测试副本；AGENTS.md/CLAUDE.md同步。restart并发用例：测试副本用sleep函数转到替身（busybox ash的sleep是内建、不查PATH），超时放宽到170秒 |

真机：10-08 09:18守护停止（cleanup已回95000、撤nolimit/force/WTR，配置层文件保留），推断为整改期间在共用/proc的Debian里运行restart用例；11:11以已部署v2.0.11的`ctl.sh restart`恢复并读回ARMED/active/nogpu/105000。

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

1. **验收补齐**：WebUI完整编辑/异常输入、运行中台账失效、强制限流中退出、长时间稳定性。电池保险丝的自然高温触发与re-arm已有两次日志记录（2026-10-16充电中、2026-10-20未接电，见第10项），触发后的检查间隔另列。
2. **传感器故障策略**：合成温度有35°C兜底；芯片温度全失读与CPU上限写失败已在issue #1候选中处理（见上节），其余节点写失败读回与异常恢复仍需系统审查。
3. **状态与并发**：充电曲线已有回差（CHARGE_HYST），CPU/GPU曲线仍无迟滞；配置并发写入、秒级mtime漏重载、陈旧锁并发接管。
4. **参数合同**：CPU旧单值零档与独立withdraw的兼容；配置严格格式、阈值关系及字段范围的统一校验。正式config.default.conf与现场配置中的CPU曲线注释仍写Hz，实际值及解析使用kHz；保险丝注释未区分电池/CP来源，实际CP分支仅撤充电。当前解释以module-v2.md为准，注释修订待纳入下一模块候选，现场配置保持原字节。
5. **充电语义**：5000mA强制限流与实际电流响应已验证；force_val=0和全过程单位/边界标定仍开放。issue #1 第五轮C1：force_active=1后channel/adapter/jeita等投票被忽略，曲线值高于JEITA等投票时以曲线为准；2026-10-08用户决定维持此设计（见module-v2.md第2节），只修正adapter钳位（按en判断，en=1且v=0交给系统）。
6. **可观测性建议**：可分别显示模块上限、最终策略上限和固件上报限值；尚未实现，也不把频率读回自动当硬件测量。
7. **发布过程**：本地release.sh的失败重试与CI并发仍应按实际阶段检查；手动触发CI已改为按标签构建、同版本覆盖需显式勾选（issue #1 第五轮D1），未在GitHub上实际运行验证；详见release-flow.md。
8. **扩展快充有限许可**：隔离规范模型及真实指令组合通过；真实内核期限/独立撤回、表读写与缓冲生命周期、CP停机确认/恢复和最大响应延迟仍未实现或验证；用户已选定目标温界52°C，尚无实现候选。BAA不能以返回0或旧指针写回作为完整提交/恢复。详见[有限许可合同](charge-permission-lease.md)及[影子表生命周期](charge-shadow-lifetime.md)。新增真实指令证据显示切根/拒绝后status仍可达旧子表，同index换表也可能保留旧别名；停止只同步取消VFC，不当作全读者排空，实际接入必须覆盖持久引用与读写者。[接入覆盖矩阵](charge-integration-matrix.md)已把20个别名访问点、5工作项、BAA写者和remove逐行绑定模型义务并通过15项绑定测试，但每一行的适配均未实现。2026-10-06真机三次跨越确认48°C退出、同会话45.9°C再进入及重插清零回差；运行时内核模块改表因MODVERSIONS且无Module.symvers、无内核内存通道而不可行，dtbo改表技术可行但属持久分区修改，未生成候选，研究暂停，见[模块运行观察](module-runtime-observation.md)。

9. **守护开销与检查间隔（2026-10-12）**：overhead-f6562e70候选于13:29部署，同逻辑已随v2.0.14正式发布并于14:03以线上资产原子切换，436运行文件一致、配置字节不变、未重启手机。部署前后短窗真实守护CPU单核31.89%→12.52%，频率/活动不完全匹配，不作为严格同条件能量收益；两短窗状态间隔最大3秒，同值mtime热重载及17个降频点读回通过。周期观察和证据见[守护开销](daemon-overhead.md)及[部署验收](../data/daemon-overhead/20261012/deployed/README.md)。既有隔离回归/双Shell通过；原版本15分钟观察的14/23秒状态间隔为历史，非保险丝直接测量。待验：情境匹配电量A/B、自然高温与异常恢复/换载荷最长检查间隔；异常路径仍可能阻塞。NekoBox唤醒随后核查，不把CPU占用当功耗比例。
10. **2026-10-20现场复核发现（只读，均未实施）**：证据与边界见[data/field-review/20261020](../data/field-review/20261020/README.md)。
    - 充电台账：本次开机前50.5小时`/dev/*/*/business-votable`无匹配，模块无法控充电，配置层仍删除原厂充电段，期间只剩JEITA与电池保险丝；debugfs挂载点与scene-daemon启动同秒出现，挂载方未确认。待做：查明台账来源与自备挂载方案、台账不可用时不选nochg载荷、WebUI显示“控制不了充电”、失败日志去重。
    - 开销：守护开机以来单核18.8%，每轮约62次fork、14次exec，87%CPU在子进程。2026-10-20已构建候选`overhead2-633cb7cf`：命令替换改为直接写变量、去掉每轮固定外部命令、状态文件复用本轮读数，两秒周期与安全读回不变；隔离回放每轮fork 69→约2、CPU中位数0.441→0.043秒，输出一致；当晚以`overhead2-64a2a97`包原地部署，真实守护单核12.37%→2.88–2.98%（情境未固定），见[第二轮记录](../data/daemon-overhead/20261020/README.md)。待做：长时间运行观察。
    - 保险丝轮次：配置层切换排在`tj_step`前，两次实测芯片阈值晚23–32秒到95000，期间曲线与Tj保险不评估。待做：调整顺序并复测最长间隔。
    - CPU/GPU曲线无回差：107小时日志669/456次切换，多数很快折返，挤占日志。待做：回差与日志合并，重要事件单独保留。
    - 未接电时每轮写WTR/force_active并读cp_master三节点，内核每轮报错。待做：读回不同才写、只在接电时读CP节点，需插拔实测等价。
    - 生成工具：现役mi_thermald `df25b03d…`与codec固定的`adb34dae…`不同，四种载荷组合均拒绝生成；当前载荷因`/odm/etc`未变仍有效。待做：对新ELF重新审查编解码后再更新固定值。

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

`uv run --locked --script scripts/test_safety.py` 从真实 run.sh 提取函数和分支，在临时普通文件上执行。
覆盖 18 个状态/失败场景，加上真实打包器的 GPU 表入包断言，共 19 项。
修复前最初的 9 项中 7 项失败、2 项对照通过；修复后全部通过。
通过 EXPORT_SHELL 可导出相同 shell 用例到 Android 执行；仍仅使用临时普通文件。

```sh
uv run --locked --script scripts/test_safety.py
EXPORT_SHELL=/指定的共享路径/xtc_safety_test.sh uv run --locked --script scripts/test_safety.py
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
