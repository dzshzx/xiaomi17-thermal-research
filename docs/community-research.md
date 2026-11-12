# Xiaomi温控、性能调度与充电社区研究对照

## 目标与检索范围

研究日期：2026-10-06，Asia/Shanghai（UTC+08:00）。用户已明确选择充电目标B：把快充温度许可门控纳入自定义温度/电流策略，目标包括跨原有48°C边界的可控运行、退出和恢复。CPU/GPU同时需要查清并协调模块目标之外的软件约束。研究不等同于立即修改驱动、DT、分区或安装第三方模块；温度许可的具体新边界尚未批准。

本轮已审阅材料以GitHub作者原始仓库、选读源码及明确机型的作者记录为主；另检查了XDA公开页面，但相关旧帖正文已删除。研究覆盖Xiaomi/HyperOS/MIUI温控配置、Perf/UNIPERF/MSM、帧感知调度、充电控制及MCA持久化风险。实际证据以来源登记及选读文件为准，不将未取得内容的搜索方向计入已审阅范围。

重点核对10个原始项目；其中5个取得仅供阅读的源码Git快照，未checkout/运行其脚本，不执行下载的二进制。来源/HEAD固定记录见[data/community-research/20261006/sources.json](../data/community-research/20261006/sources.json)，阅读证据见该目录README；完整源码与原始记录保留设备`/data/local/tmp/thermal_work/community-research-20261006/`。

2026-10-07补充S11：用户提供的第三方模块包，先做静态分析；同日用户安装后补充只读实测（danger模式、Scene共存、真实负载）。

社区作者的“全版本适配”“无限制”“解除温控”是项目声称，不能代替SM8850/Android16/MCA/SCMI本机验证。以下按实现层次和证据范围比较，不按星数或宣传语排序。

## 一、最接近充电目标的实现与风险线索

### S01：HankAviator/ChargeSpeedAdjuster

来源：`https://github.com/HankAviator/ChargeSpeedAdjuster`。

本轮核对README和service.sh/edit.sh源码。读取到的HEAD为`0bcb05e682f9d48d3aa74325ee0e0ce67a1704a1`，提交日期2026-08-07。项目从当前ROM原始thermal配置生成充电段覆盖，校验加解密回环，并记录源文件与生成结果哈希。覆盖层用于回退；失败状态不会被后续阶段成功掩盖。服务监听供电路径事件，对充电热投票撤销控制进行读回/必要恢复。[S01]

**可复用**：仅修改目标段的schema校验、加解密回环、真实源与overlay分离、事件恢复和分阶段失败标记。

**本机边界**：已描述的测试为小米14 houji，路径是qcom-battery/StepChgJeit，不能映射成小米17的MCA温度许可已被接管。该项目明确报告remove_temp_limit在houji会让报告温度变成50°C，而不是绕过其电池曲线，因此保留该开关默认值。这是需要本机检查的风险线索，不是目标B的直接完成方案。

### S02：hyq18T/mi15p-unlimited-thermal

来源：`https://github.com/hyq18T/mi15p-unlimited-thermal`。

读取HEAD `51d9ce32f79fba9b5a28f8280fb0cfe8acc5a5ad`（2026-08-23），检查service.sh和作者故障报告。目标设备为小米15 Pro haotian；采用MCA充电热投票撤销、ROM温控配置替换和其它节点调整。作者报告旧版remove_temp_limit命令会持久化并出现55%电量/50°C假值残留，修正版不再置位该开关。[S02]

**价值**：最接近我们的xm_power/MCA代际，故障路径有具体开关、持久化位置和恢复观察。

**本机补查**：小米17的mca_business_charger_comp原始KO在`bussiness_charger_sysfs_store`相关分支0xa6c调用`charger_partition_write_remove_temp_limit`；静态证据确认此类命令会进入持久化路径。上游附近另有block9/val76事件，不能把社区所述事件号、分区编号或偏移直接移植。我们未执行该命令，也未据此声称本机必然产生同样55/50假值。

### S03：VR-25/acc

来源：`https://github.com/VR-25/acc`。

ACC实现用户态充电电流/温度/电压与暂停/恢复管理，文档强调节点存在不等于支持、不同设备开关需验证及退出恢复。作者对部分小米/POCO型号记录了充电开关异常、PMIC/恢复行为风险。[S03]

**可复用**：开关能力探测、失败降级、迟滞、读回校验、默认值恢复和控制器退出约束。

**边界**：通用用户态充电管理不证明能改变我们的快充状态机温度许可；ACC的暂停供电、battery-idle与本模块bypass名称/语义也不能合并。

## 二、性能策略、Hint与调度的现成研究

### S04：ArianK16a/qcom-perf-parser

来源：`https://github.com/ArianK16a/qcom-perf-parser`。

固定HEAD `54439226410f4ca609382faa8aa4ca80399bc838`（2026-02-28）。实际阅读main.py、models.py、boostsconfig.py和msm_perf.py。工具解析平台、boost配置与resource配置，把opcode/cluster/原始参数转成sysfs路径和值。其MSM resolver明确对旧式原始频率乘1000，再调用频率helper生成各CPU请求值；后续源码复核确认该helper按差值最近取档，与本机已分析的向上取档不同。[S04]

**直接价值**：可借其数据模型扩展我们本机Hint→资源→MSM请求的离线审计，和已有0x11a0配置预测交叉检查。

**实现限制**：当前parse_resources把资源串按opcode/value两两配对；本机存在0x63C5等带长度/列表的扩展资源，不能不加适配就整份解析。取档依赖设备频率表和平台上下文，输出不是运行setter调用证据。此次只读源文件，未运行解析器。

### S05：yc9559/perfd-opt

来源：`https://github.com/yc9559/perfd-opt`。

作者针对QTI Boost Framework研究按交互Hint动态改性能参数；页面和平台配置为2020年前后的骁龙代际，提供有限频与不同模式实例。[S05]

**价值**：证明性能框架的“boost”可以设定上下限区间，帮助解释系统UI提示也可能给MAX请求，而不只是拉高当前频率。

**边界**：旧平台opcode、资源节点和频表不能直接用于SM8850。可复用研究方法，不把旧模块作为可安装候选。

### S06：yc9559/uperf

来源：`https://github.com/yc9559/uperf`。

用户态性能控制器基于触摸、应用、负载、渲染等事件，支持sysfs与Scene模式接口；README明确列出Android6–12范围，并说明温控与自身性能控制的关系。[S06]

**价值**：场景识别、控制方退出/接管、避免多个性能控制器并行写相同节点。

**边界**：用户态调度逻辑不等于撤销硬件/SCMI约束，Android16兼容也不能由旧说明推出。

### S07：shadow3aaa/fas-rs

来源：`https://github.com/shadow3aaa/fas-rs`。

用户态帧感知调度，目标是满足渲染时限并控制开销；具有Scene模式接口、插件和自身核心温度阈值配置。[S07]

**价值**：把“给定温度许可下的性能预算”和“是否每时每刻最高频”分开，实现需求驱动而非静态锁频。

**边界**：其内置core_temp_thresh控制自己的行为，不能据开关名推断关闭LMH/MCA。引入前还须检查它写哪些MIN/MAX请求、和现模块协调。

## 三、原厂温控配置的可读工具与动态配置方案

### S08：adithya2306/mi-thermal-crypt

来源：`https://github.com/adithya2306/mi-thermal-crypt`。

固定HEAD `d4f518f76166d0a0c7d25d7a43fb50548065f056`（2026-03-24），实际读取C源码。实现Xiaomi thermal文件的AES-128-CBC加解密，工具定位是配置容器，不是温控决策器。[S08]

**价值**：可复核的解密基础；与本机已经取得的ROM温控明文交叉核验。

**边界**：原实现未把全部EVP返回值、schema和round-trip作为严格发布门禁；我们应保留自身严格校验，不直接运行社区预编译程序。加密格式相同不意味着温控段结构和阈值通用。

### S09：Inventor365/mi-thermal-tools

来源：`https://github.com/Inventor365/mi-thermal-tools`。

项目整理thermal解密、编辑、diff和注入方法；明确其详细sconfig/配置分析基于Peridot（POCO F6/Redmi Turbo3，SM8635）。[S09]

**价值**：thermal-map、区域策略与配置来源的分析工作流，便于寻找原厂GPU场景输出上游。

**边界**：其场景名称/阈值/设备路径不能代替本机映射；plaintext bypass等行为要比对小米17自己的mi_thermald字节码，不采用全小米泛化结论。

### S10：L-aros/HyperThermal

来源：`https://github.com/L-aros/HyperThermal`。

读取README和service.sh，HEAD `68b824c133206baab7bd7e125e398d1746e663cc`（2026-05-20）。采用场景温控配置切换和WebUI，另探测普通power_supply电流节点。[S10]

**价值**：UI、不同情景和配置切换结构。

**边界**：其“全版本”兼容性是作者声明，不能推出MCA温度门控已可控；旁路和电流方向/单位必须依设备验证。本机负电流为充电方向，不能套用其它模块通用解释。该模块只作为设计对照，未安装。

### S11：定制温控v6.2（用户提供，2026-10-07）

来源：用户提供的模块包，module.prop为`id=Eclipse`、`name=定制温控`、`version=v6.2`、`versionCode=261005`，作者署名“苏疫杆菌”；ZIP的SHA-256为`c50bc533f293cec8702f8eb0d4da3292e2cb1cecbb56053544c097fe5d476747`。本轮只做静态分析：阅读脚本与WebUI源码，解析ELF符号和字符串，未执行其程序、未安装。证据见[data/community-research/20261007-peer-module](../data/community-research/20261007-peer-module/README.md)。

**机制**：mi_thermald会读取`/data/vendor/thermal/config/`下的同名配置（本机ELF含该目录字符串，本机当前为空）。模块安装时由内置程序解密`/odm/etc`原厂配置，按cool/pro/extreme/danger四个模式改写后重新加密，并保存在模块目录；应用时复制到上述目录，写`files.ini`，再`setprop ctl.restart mi_thermald`。WebUI可切换模式、恢复官方（清空该目录）、编辑解密后的配置，提供只降不升的SS-CPU频率钳位，并可选`chattr +i`锁定。未发现联网代码。

**与本机解码的关系**：两个ELF内置两个16字节常量。其一与本机解码器从mi_thermald white-box解包得到的材料相等，其二是仓库已有的legacy字面量`thermalopenssl.h`。用openssl校验，前者能解开本机thermal-normal、thermal-camera和thermal-demo-ind-normal，后者能解开thermal-backup。因此该模块的配置替换在本机可以生效。比较只记录是否相等，派生材料不写入仓库。

**作用层次**：ELF字符串涉及SS-CPU、SS-FAST、MONITOR-BAT、SPECIAL-CPU-LIMIT、CPUSET、hotplug、MODEM-LEVEL等段，不含DYNAMIC-TTJ或cpu-hw-trip字符串。它通过改写mi_thermald配置作用于体感/电池温度限频层；但配置中是否保留MONITOR-DYNAMIC-TTJ会决定dynTj是否被压回95°C，danger模式见下文安装后实测。

**与本项目模块的边界**：两者都作用于体感温度限频层，同时安装会叠加；它每次应用都会重启mi_thermald，而重启会按配置重新下发cpu-hw-trip（见LMH专题“cpu-hw-trip保持方案实测”）；`chattr +i`锁定期间其他写入者无法更新该目录。

**安装后实测（2026-10-07，用户安装同一ZIP）**：证据见[data/peer-module-live/20261007](../data/peer-module-live/20261007/README.md)，全部只读采集。

- danger模式：88个场景文件为空，normal类只剩传感器定义，删除了CPU/GPU/NPU限频、MONITOR-BAT、SIC-BAT、BCL及MONITOR-DYNAMIC-TTJ。cool/pro/extreme仍保留MONITOR-DYNAMIC-TTJ。danger下`dynamic_tj=0`，cpu-hw-trip-0/1读回105000。
- 短负载：单核稳态101.9–102.3°C、双核sha 100.8°C，与LMH专题h105同一量级，即CPU按105°C闸门运行；该路径没有本项目方案要求的独立Tj保险。
- WebUI编辑器：按段拆卡片，可编辑已有键值和增删多值档位，重建无损，可选写系统目录或模块备份。限制：不能新增段或配置项（danger空文件无法通过它填充）；无数值校验；编辑保存不重启mi_thermald；`cp`失败仍报“已保存”且无读回；性能限制页仅支持cool/pro且保存时会重启mi_thermald；`thermal.sh`中的`freq_limits.conf`重放WebUI从不生成。
- 与Scene共存：见[scene-coexistence.md](scene-coexistence.md)“定制温控danger与Scene HP/EP共存”。“卓越性能”会把`dynamic_tj`写成1105105，关闭后留下1095095，CPU下发失败而15个GPU/NPU trip被一同推高。
- 真实负载（cpuburn-gpugflops，8.4分钟）：GPU 1200MHz持续，108–112.1°C，全程无冷却设备动作；电池37.2→52.7°C。GPU无降频发生在“卓越性能”遗留`dynamic_tj=1095095`之后；danger单独时gpuss trip2读回95000（11:5x），内核GPU降频点仍在。danger删除的是mi_thermald按电池温度限制CPU/GPU的段。

## 对我们目标的具体影响

### 充电B：必须把原厂用户态表和快充内核许可分开

社区已经有“改用户态温控表+撤热投票+自定义电流”的可读实现；但在本轮可复核公开材料中，**尚未找到直接适配小米17 pudding/SM8850、可重现地接管MCA48°C许可并保留真实测温/退出恢复的成熟实现**。

本机已经确认48°C是快充驱动读温度段max_current=0的许可拒绝。后续实现仍需明确：驱动已解析表的可控方式、真实温度来源、热端回差状态、CP退出/重新进入及投票范围。只替换thermal*.conf、把curr_max设大或更快重写WTR，不能作为目标B已完成的证据。

优先复用S01/S03的可回退、事件、失败与测试设计，吸收S02的MCA风险记录；研发保持真实测温与独立故障保护，不把伪造温度/电量当作门控策略。

### CPU：优先解析现有Perf，避免再叠一套调度

S04支持我们先构建基于本机XML/opcode/cluster/频表的可复算映射，继续把UNIPERF客户端、handle和setter串起来。S05/S06/S07用作调度设计研究；只有节点/请求归属明确后才考虑协作，不直接同时启动多个调度模块。

### GPU：优先处理原厂输出，避免纯加速抢写

S08/S09/S10提供的是mi_thermald配置上游工具链。结合本机36个同state日志与共享type=gpu请求，值得优先评估针对原厂GPU输出段的隔离可回退协调，再单独保持kgsl/GMU等其他请求边界。不能把修改全场景所有限制作为精确控制的替代。

## 下一轮研究顺序与验收边界

1. 对本机Perf配置做可审计资源解码，补扩展opcode处理、校验频率表、保存请求证据。
2. 针对原厂GPU段研究最小作用域的协调方案，逐场景验证实际输出与模块曲线，不修改无关保护。
3. 对充电驱动已解析温度表、运行配置入口与温度许可/状态路径继续只读与离线复核；选出可撤销方案后再隔离候选测试。真实跨48°C和保护链路需单独验收。

该顺序是研究建议，未把用户选定目标转换成未经确认的刷入/内核干预授权。当前CPU/GPU曲线、门控参数、安装目录、分区和全局trace未修改。

## 检索不足与证据等级

- 本轮覆盖已登记的10个公开项目与选读文件，未穷尽GitHub issue、论坛和中文社区；不涵盖需要登录的完整酷安/Telegram内容。检查的XDA旧帖已删除，未计为完整实现证据。
- “源码可读”与“作者提供同设备运行证明”分开；旧平台实测只能作移植线索。
- 源码快照固定5个项目的HEAD；其余项目只记录本轮读取的README和远端HEAD，不宣称已完整审计。
- 未运行社区模块、第三方解析器、下载二进制或其安装脚本。四项原只读监控保持；研究克隆只写新的证据目录。

## 来源登记

| 编号 | 原始项目 | 本轮审阅范围 |
|---|---|---|
| S01 | HankAviator/ChargeSpeedAdjuster | README、service.sh、edit.sh、文件清单；源码快照 |
| S02 | hyq18T/mi15p-unlimited-thermal | README、service.sh、故障报告；源码快照 |
| S03 | VR-25/acc | README的开关、温度、电流、恢复和风险部分 |
| S04 | ArianK16a/qcom-perf-parser | main/model/boost资源解析、MSM resolver；源码快照 |
| S05 | yc9559/perfd-opt | 作者README、框架和旧平台范围 |
| S06 | yc9559/uperf | 作者README、场景/节点/兼容范围 |
| S07 | shadow3aaa/fas-rs | 作者README、帧感知/配置/温度和Scene接口 |
| S08 | adithya2306/mi-thermal-crypt | README、C加解密实现；源码快照 |
| S09 | Inventor365/mi-thermal-tools | README、Peridot范围与配置分析方法 |
| S10 | L-aros/HyperThermal | README、service.sh的路径探测；源码快照 |
| S11 | 定制温控v6.2（用户提供） | 脚本与WebUI源码、两个ELF的符号/字符串、常量等值比较；同日用户安装后只读实测 |

## 研究向工程的转化

社区方法已用于本机离线原型，具体路径与兼容差异见[strategy-engineering.md](strategy-engineering.md)：本机多数配置的材料需由mi_thermald的white-box解包得到，legacy字面量只解开少数备用配置（S11模块已内置与解包结果相同的常量）；Perf还需变长资源和logical/physical cluster审计；BAA更新到许可字段不等于已提供有限、安全可恢复的新门控。
