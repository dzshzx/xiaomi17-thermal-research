# 温控策略工程原型：有限许可、配置归属与Perf资源

核对日期：2026-10-06，UTC+08:00。研究基线为提交0672dc7、模块v2.0.8。用户目标是将快充温度许可纳入自定义策略，并协调CPU/GPU额外软件限制。本文记录该日期的离线工具、配置候选与实验范围；采集期间现场配置和控制节点保持不变。模块当前行为见[module-v2.md](module-v2.md)，验收状态见[safety-audit.md](safety-audit.md)。

## 离线原型与验证

| 方向 | 已完成 | 仍待实际部署验证 |
|---|---|---|
| 充电许可 | 找到BAA运行更新到快充温度段的回调链，执行本机更新器+门控的24项合成回放 | 有限温度边界、并发/故障撤回、真实CP退出/恢复 |
| GPU归属 | 匹配本机编码路径；生成105文件离线候选，移除102个专用GPU段，保留32个混合保护段 | 守护加载、按开关/withdraw切换、异常恢复；混合保护继续具备限制权 |
| CPU性能 | 解码137个平台相关配置、1106个标量与132个变长资源；生成4个UI提示的最小MAX删除候选 | 本机配置选择/缓存、上层客户端和setter闭环；其他Hint/SCMI仍单列 |
| 回归 | 新工具43项正反例通过，原有安全/WebUI回归保持 | 离线通过不替代硬件验收 |

证据：[data/strategy-engineering/20261006](../data/strategy-engineering/20261006/README.md)。完整输入、解码配置和候选文件保留设备`/data/local/tmp/thermal_work/strategy-engineering-20261006/`。

## 1. 充电：已找到能修改许可的运行更新链，但缺有限截止

### 两套接口不能混用

快充probe在0x1358设置strategy type=1，在0x135c将注册参数x3置0，0x1364调用mca_strategy_ops_register。通用注册器把x3保存到set_config槽；通用mca_strategy_func_set_config在该槽为空时返回-1。因此不能仅凭导出函数存在就把它当快充温度表设置入口。此处是初始化实现证据，不是运行全局表指针抓取。

另一条实际存在的链：

```text
mca_smart_charge的用户缓冲/文件关闭处理
  -> 已注册smartchg接口的update_baa_para回调
  -> strategy_quickchg_smartchg_update_baa_para (.text+0xacec)
  -> 选定温度段的普通/FFC电压-电流数组
  -> FFC分支还可改同一温度段的max_current
  -> can_tbat_do_charge读取该字段决定温度许可
```

quickchg `.data+0x3e0`重定位到`.text+0xacec`；quickchg probe在0x1384注册smartchg接口。mca_smart_charge的smart_charge_file_close通过ops+72间接调用对应更新器。smart_charge_ioctl仅复制用户缓冲，随后文件关闭路径含校验和与回调处理；不能把“ioctl返回成功”当作配置或许可已经成功。

未打开或写入`/dev/smart_charge_cdev`，没有发送ioctl/mmap，也没有执行任何BAA更新到真机。

### 本机真实指令的组合回放

`scripts/replay_quickcharge_baa.py`检查KO SHA-256后执行真实更新器的0xad1c–0xb0dc核心和已有温度门控；使用合成驱动结构/表/输入、显式内存分配/复制/释放/日志替身。普通表和global ATL表各12项通过，测试电流/电压只用于算法夹具。

| 合成修改 | 48°C温度门控结果 | 原因 |
|---|---|---|
| 只填普通电压/电流数组 | 拒绝 | 热端max_current仍为0 |
| 只填FFC数组并设置max_current | 拒绝 | 门控后续需要的普通电压路径仍缺失 |
| 普通数组+FFC电流字段同时补齐 | 门控允许 | 同一个热端温度段已有电流许可和电压数组 |
| 保留上述修改，输入55°C、80°C | 此门控仍允许 | 热端区间上界仍为65535；并未新增有限温度边界 |
| 将FFC许可电流再设0 | 再次拒绝，但内存未精确恢复 | 新电压数组/指针仍存在 |

更新前后所有温度上下界和迟滞字段逐字节一致。上述“允许”只指这一个温度门控，不代表充电状态机、JEITA、CP硬件及其他保护也允许。

**工程结论**：BAA回调是确实能触及许可的入口，但直接给原有开放热端填电流会形成开口许可；没有有限截止、自动失效和精确恢复，不能作为独立目标B控制器。现有Shell守护定时归零也不足以证明其异常退出后仍可靠撤回。

后续做过有限许可规范与故障回放、影子表生命周期审查和接入覆盖矩阵三个研究原型（结论见[safety-audit.md](safety-audit.md)第8项；脚本、数据与文档已删，只在Git历史中）。当前工程门槛为原厂读写者覆盖、可协作内核接口与真实撤回/恢复验证；新的快充许可边界单独确认。

## 2. GPU：从已证实冲突推进到最小配置候选

### 本机编码路径现已打通

社区常见固定材料（legacy字面量`thermalopenssl.h`）的AES-CBC解密对本机thermal-normal.conf校验失败。本机`persist.vendor.aes_whitebox.encrypt=true`；mi_thermald的decrypt_plain先使用其内置white-box表解包配置材料，再以结果进入AES-CBC配置路径。

`scripts/xiaomi_thermal_codec.py`读取固定SHA-256原厂ELF作为数据，重建9轮双查表、逆行置换、尾轮和零IV包裹解码。实际源ELF及符号/调用窗口都已归档。它不执行原厂程序，不改系统属性，也不创建thermal-decrypt标记；派生材料不打印或写到文件。

105个源文件分类：

- 97个匹配本机包裹材料后的AES-CBC路径。
- 3个备用profile匹配legacy AES-CBC。
- 2个为原有明文。
- 3个映射/区域控制文件按原始字节直接保留，不猜测编码。

100个密文均通过严格解密、UTF-8/控制字符检查和精确回加密；17份解码内容与仓库先前独立取得的运行明文逐字节一致。这比同一解码器自身回环更强，但不代表已在运行守护里加载新候选。

### 离线候选只处理专用GPU输出

`scripts/gpu_profile_candidate.py`只移除经schema校验的`algo_type monitor`、`device gpu`、`sensor VIRTUAL-SENSOR-FORMULA`专用段，随后以每个原文件已验证的编码重建候选。105文件中102文件变化、102个专用段移除；所有剩余明文段的原始字节保持一致，未变化/控制文件直接保留原字节。候选再次解码与预期明文一致。

**32个混合保护段保持完整**，包括BAT_SOC/TEMP_AWARE下gpu+cpu等多设备限制。候选协调日常GPU专用输出，混合保护段与独立GPU请求继续保留限制权。schema重复、未知字段、错误档位/阈值长度等会拒绝生成，准备阶段失败时不发布输出目录。

### 仍需实现的运行合同

静态候选不能直接常驻安装：

1. GPU_ENABLE关闭、模块关闭、withdraw、故障时先恢复原厂profile和可验证加载，再撤销模块持有。
2. 启用时确认原厂专用GPU段已停止输出，再建立模块cap；保留混合保护/独立kgsl/GMU约束。
3. 源ROM/ELF身份变化时拒绝沿用旧候选，配置生成/加载失败交还原厂。
4. 守护异常退出、两个控制器并发、重启等需独立恢复与验收，不能只信trap或挂载成功。

本轮候选只有配置文件和manifest，没有安装器、热重载或异常恢复胶水，没有放入手机模块目录，也没有生成可刷ZIP。

## 3. CPU：变长资源解析及最小UI配置候选

### 可审计解码工具

`scripts/perf_config_audit.py`以明确的XML/平台/频表为输入：

- 区分标量opcode/value和带长度的扩展payload；132个变长资源保留为不猜语义的opaque数组。
- 从common+target资源配置解析本机节点，按Target过滤；每项保存token范围和原始值。
- raw logical cluster和物理性能域分开。Canoe的0→0、2→1绑定是显式审计输入，并以本机布局和请求比较作预测依据；不是从Perf缓存读出的绑定。
- 对67个旧式CPU频率资源按本机已分析的乘1000/向上取档路径预测；不把普通频表末档或legacy sentinel处理当成完整运行证明。

137个配置解码成功，共1106个标量和132个变长资源。实际解析出的0x11a0 Type1/2/11预测MAX2745600/4396800、MIN2112000/1862400，与现场组合吻合；Type10的MIN预测不同，单独保留。

源码核对还发现社区解析器的频率helper是按差值最近取档，而本机已分析路径为向上取档；直接搬它会把2035MHz/1766MHz预测到不同档位。因此复用模型而不直接运行社区脚本作为真机判据。

### 最小UI MAX删除候选

`scripts/perf_ui_cap_candidate.py`只针对`Target=canoe`、Hint0x11a0、Type1/2/10/11，删去每个提示的两条CPU MAX资源，总共8条；CPU MIN、GPU、调度资源和其他Hint结构/属性不变。XML序列化可能改变排版，验证按元素、属性和完整资源语义进行，序列化排版属于字节格式差异。

这是隔离的性能配置候选，不是解除所有Perf上限。Prime单独4.1856GHz、其它Hint和SCMI限值仍需要分别归因；配置选择/优先级、实际daemon缓存、重新加载及调用链未实机验收。没有替换vendor配置、重启Perf服务或写MSM节点。

## 复现与交付检查

```sh
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/test_strategy_engineering.py
uv run --locked --script scripts/replay_quickcharge_baa.py 原厂quickchg_KO副本 ATL表副本 新输出.json
uv run --locked --script scripts/xiaomi_thermal_codec.py 原厂mi_thermald_ELF 原始配置目录 新解码目录
uv run --locked --script scripts/gpu_profile_candidate.py 已确认明文目录 新候选目录 --encoded-sources 原始配置目录 --codec-elf 原厂ELF
uv run --locked --script scripts/perf_config_audit.py XML快照目录 --logical-clusters 0:0,2:1 --freq0 p0普通频表 --freq6 p6普通频表 --output 新输出.json
uv run --locked --script scripts/perf_ui_cap_candidate.py perfboostselection.xml副本 新候选目录
```

命令输入均为副本或只读源，输出目录必须新建并与输入分离。本机原厂ELF已按SHA-256固定，OTA后不能靠修改PIN绕过身份审查。BAA回放还依赖已安装的AArch64 objdump；编解码依赖已安装的OpenSSL。

策略工程原型已提交并推送为524e250，有限许可隔离工程为5f8efd7；影子表生命周期工程随表述审查及知识收尾按用户授权归档，提交身份以Git记录为准。研究产物均为离线阶段，实际内核适配与停机/恢复验证继续按[safety-audit.md](safety-audit.md)推进。现役模块及配置保持正式部署身份，四项监控的时间点核验见data/knowledge-closeout/20261006/。
