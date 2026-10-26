# 模块验收台账：Issue #1 复审整改记录（2026-10-07–08）

> 本页从[验收台账](safety-audit.md)同名各节原样移出，收录 [issue #1](https://github.com/dzshzx/xiaomi17-thermal-research/issues/1) 七轮复审的修复与回归（v2.0.11–v2.0.12）。验收矩阵与工程开放项仍以台账为准。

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
