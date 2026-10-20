# 80%以上提速的可行边界（2026-10-10 20:40后只读跟进）

用户目标：加快上一轮观察的高电量充电段。本轮继续定位可操作因素，未调整充电参数，未生成或部署提速候选。优化收益尚未实测。

## 新取得的证据

1. 现场v2.0.13守护pid4714仍存活，配置SHA256 d1137378f6a3a25391be3349d6ac95754c724b044a5e4c3b4dffff18a3a29ba4前后相同；95–96%时电池约39.2–39.4°C，电池端电流约1.0–1.2A，CP电流约5mA，buck继续充电。
2. 系统key_fast_charge_enabled=1；SOC上限与夜间充电控制仍未启用。这些开关不是一个尚未开启的提速入口。
3. 电池device_name=BM6G、cell_vendor=atl、pack_vendor=3、cyclecount=377，当前fg fast_charge=0。SOH各节点含不同口径，未将它们归一为一个健康度数值或据此诊断电池。
4. batteryantiaging服务正在运行，persist.vendor.batteryantiaging=1,2,3；系统存在BasedOnCC-VolDown循环降压策略。

## 4.490V / 4.430V目标的来源已得到配置与算术互证

直接解码当前ROM的 `/odm/etc/charger/BAA_config_common.json` 和 `BAA_config_pudding.json`。使用从同源libbaa_common.so读取的内置配置材料，严格UTF-8/JSON、PKCS padding校验，按原IV回加密与原密文逐字节一致。只在证据目录写解码副本，没有调用原厂程序或向smart_charge_cdev发送任何请求；内置材料不打印、不保存。

- libbaa_common.so SHA256：91726ff1d31b844d575831bf437f4edd3d475dd870b4f0216373fa9300d531f9。
- AESEncryption::KEY符号VA=0x30000，该精确ELF的LOAD映射VA与file offset一致，libc++ SSO长度16。
- decrypt函数VA0x10b44：base64解码后前16字节IV，其余AES-128-CBC密文。
- 可复现脚本：`decode_baa_readonly.py`；摘要：`baa-codec-manifest.json`。

本机身份对应vendor_id_3/CN-battery，377次循环落在301–800区间（cyclecount_index=3）。40–48°C下：

| 控制项目 | 当前ROM循环档配置 | 本次现场修正 | 对应日志 |
|---|---:|---:|---:|
| 有线FFC末行电压 | 4510mV | smart_fv=20mV | 4490mV |
| 有线normal末行电压 | 4450mV | smart_fv=20mV | 4430mV |
| FFC末行低端电流 | 2644mA | — | 2644mA |
| normal末行低端电流 | 339mA | — | 339mA |

两组电压和两组低端电流与上一轮stage9→3的变化同时匹配。此前“DT4555不能直接减20得到4490”的缺口由ROM BAA循环档配置补上；这是源配置+身份+回调反汇编+运行日志的强互证，不等于直接读取RAM表或证明本次具体BAA写入的时间。

该结果支持上一轮换阶段为FFC→normal。到底由哪个条件触发FFC退出仍待动态证据，不能直接说是提前退出、误触发或可延后。

## 旧缓存不能当现役表

`/data/vendor/batteryantiaging/BAA_config_final.json`及`BAA_battSpec.csv`的mtime是2026-08-24；其cycle3表为FFC4520、normal4460mV（40–48°C），与当前ROM对应值均高10mV。仅凭文件名final或battSpec就当当前已下发参数会得出错误结果。原始缓存保持不动，其内容只作历史旁证。

## FFC控制与下一步门槛

- live DT buckchg的allow_start_ffc_batt_soc_para是65535/95，即此处读到的启动门槛参数95，不是80或91；它不能独立解释本次91%退出，也不代表全系统只有这一项SOC条件。
- buckchg反汇编monitor_workfunc 0x1654起读取cycle、0x16c0默认95，0x1770起检查温度和阶段状态；读写fg fastcharge的调用存在多个路径。
- quickchg monitor中有独立charge_done判定（反汇编内联块约0x1f9c–0x2088，日志格式含vterm/vbat/iterm/ibat/count，累计5次成立），另有FFC同步、温度表选择和事件路径。本次console日志只保留部分等级，未捕获足以唯一判定退出原因的那条信息，不能由相邻电流读数反推全部条件已满足。
- `smart_fv=20`的有效值及其末行扣减已经确认，具体写入者、此会话适用理由、是否包含可撤销的重复/额外降压尚未确认。不能仅因原厂存在更高档就认为当前377次循环的电池适合恢复新电池档。

## 提速方向与本轮交付

当前已放宽的温控电流不是主要约束。要评估80–90%的收流和91%后的路径下降，应先定位smart_fv写入来源与FFC退出条件；只有发现非必要限制或误判，才考虑保留原厂电压/温度/老化边界的最小修正。重复-200mV退压的控制效率也可离线评估，但目前不能声称缩小步幅一定提速或稳定。

本轮不采用直接抬电压、强制保持FFC、覆盖终止判断、回退新电池循环档、清零循环数等动作：现有证据不足以证明它们对这块电池可接受。用户提出提速目标，不自动给出某个新电压/电流的可靠执行参数。

需要补的证据：

1. 低于80%开始的同会话观察，记录充入电量/时间，并同步FFC状态、目标电压、电流、温度、UI SOC与RSOC。
2. 在不写充电参数的前提下追踪smart_fv实际写入者与FFC退出信息，区分老化保护与其他场景策略。
3. 若有可修正问题，先离线回放、明确失败恢复，再形成候选；比较80→90和90→95耗时，不只比较瞬时瓦数。

当前没有可声称已提速的结果。系统快速充电已开启，余下“明显提速”的幅度无法凭现有样本估算；本轮提供可复核的限制来源与后续准入条件。

## 文件与身份

- 仓库本地HEAD=774ce7f，origin/main=56060c0，落后5，无分叉；既有未提交data/charge-soc内容保留，未合并/commit/push。
- 原始副本：Android `/data/local/tmp/thermal_work/charge-tail-20261010-2040/`，含原厂库、驱动、解码表、旧缓存、反汇编、节点读回和配置校验。
- 仓库摘要：`tail-voltage-match.json`、`tail-identity-votes.txt`、`tail-baa-source-stat.txt`、`tail-config.start.sha256`、`tail-config.end.sha256`。
- 搜索工具本轮没有返回可用结果；所有本机结论均来自上述原始证据，不援引未取得的网络资料。
