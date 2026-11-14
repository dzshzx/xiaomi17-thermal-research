# 低开销完整候选与第二轮验证

2026-10-12，用户在第一轮探索后要求继续。专题：[daemon-overhead.md](../../../../docs/daemon-overhead.md)。以下为构建阶段记录，当时只修改工作区和测试副本，未部署。随后经用户确认完成[候选部署](../deployed/README.md)，本轮代码和证据已提交并随[v2.0.14](../../../releases/v2.0.14/README.md)正式发布。下文是构建阶段实验记录。

## 候选身份

- 基线HEAD/origin/main：56060c04e887584639b2166aea39a954051cc713。
- 候选：xiaomi17_charge_thermal_v2.0.13_overhead-f6562e70.zip，1760277字节，437文件。
- ZIP SHA256：f81f6d289e1c5973f0166f20caa97b1cb518257a20e077d8cfb68483eced021b。
- run.sh SHA256：f6562e70366a46d5b37ac7cdbf3e878df3cc7ba15df1100d92338a46fc34a494。
- 已核对ZIP的CRC、全部载荷manifest、内部run.sh与被测源码；ctl.sh/config.default.conf/system.prop相对现役的差异仅为已fetch的注释。未升版本，必须按候选后缀和哈希区分。
- 现役仍v2.0.13，run.sh 71128a65…，配置1a419f35…；最终完整读回见final-validation.txt。

## 改动与边界

1. 保留第一轮read_temp与tj_cpu_max内建读取优化。
2. 新read_value覆盖34处节点/状态读取调用点：正常数字使用内建read，异常、多行、文本回退cat，保持命令替换输出/返回值语义。没有删除安全读回。
3. 配置层仅在已经active且同一载荷时尝试快速核验。每次重新读manifest、验证唯一简单文件名与SHA格式、核对目标集合，批量检查原厂/载荷/目标三组全部哈希。显式stdin并核对每一条“文件: OK”确认，不能只看退出码。任一不满足立即回原逐文件诊断/恢复。
4. layer_record每次重新读取模块清单与历史记录。当前清单本来就无条件进入新记录，不再对重复行反复哈希；仍核验未知历史行，保留原所有权落盘与失败处理。
5. 无跨轮哈希缓存、无阈值/两秒等待/传感器数量变化，待重启补做逻辑保留。异常恢复、换载荷和服务重启路径仍可能阻塞，未宣称硬实时响应保证。

## 已验证结果

| 项目 | 原实现 | 最终候选 | 范围 |
|---|---:|---:|---|
| 正常定期校验实际用时中位数 | 14.10 s | 0.17 s | 最终三组105文件复制夹具，顺序反转；原范围13.96–19.96s、候选0.12–0.18s |
| 正常定期校验CPU中位数 | 20.53 s | 0.19 s | 自身+已回收子进程 |
| 普通主循环CPU/轮中位数 | 1.608 s | 0.422 s | 三组各5轮完整主循环副本，不含sleep与启动 |
| 普通主循环每轮实际用时中位数 | 1.392 s | 0.388 s | 同上 |
| 含到期校验的一轮实际用时 | 24.48 s | 1.16 s | 各一次完整主循环副本 |

完整主循环复制温度/节点/配置，所有硬件路径重定向为普通文件，系统服务与进程控制有拒绝替身。只代表隔离回放；没有部署后的真实节点CPU或瓦数结果。固定两秒等待保留在实际模块，回放为测工作开销而省略。未固定频率，所以以重复分布说明，不把耗时当普适常量。

最终state.txt除ts/ts_epoch外59个字段逐项相同。原始错误输出为空。完整副本上的冷热/错误输入矩阵并未全部跑计时，功能错误分支另由回归覆盖。

- check.sh通过。
- test_safety：114 PASS。
- test_tj_layer：94 PASS（含2个卸载用例）。因新增共享read_value，提取夹具同步包含该函数。
- 新test_daemon_overhead：59 PASS，22项批量校验/故障用例+37项read_value对照。
- test_deploy_inplace：11 PASS；WebUI单元ALL PASS。
- 手机mksh与BusyBox ash分别：92项配置层用例、45项温度/类型差分、37项节点读取对照全部通过。上述92项不含Python执行的2项卸载用例，不能重复计为94。

### 手机兼容性反例

早期批量原型只用sha256sum -c从stdin读取，在本机Toybox中没有处理输入却返回0；Linux测试没有暴露，手机原生4项篡改/换载荷用例失败。该原型从未部署，耗时结果不纳入结论。最终显式使用-c -，并核对全部确认行；新增“退出0但无输出”“只返回部分OK”故障测试后复核通过。相关原始失败证据保留于设备目录。

## 现役只读观察

独立低开销采样持续约898.38秒，共444条，记录289个不同状态时间戳。最大更新间隔23秒，另一次14秒；PID一直11990。此采样与本轮实验并行，不能当安静CPU/能量基线；state时间戳也不等同于直接记录保险丝检测时刻。只证明该观察窗确实存在长状态更新间隔，不足以把每次间隔唯一归因于校验函数。

## 证据与复现

原始目录：/data/local/tmp/eta/daemon-overhead-20261012-1218；Debian映射/workspace/mounts/data/local/tmp/eta/daemon-overhead-20261012-1218。当时完整副本/workspace/daemon-overhead-sandbox-20261012已于2026-10-12 14:52获批清理，重新回放需按保留生成工具与被测源码重建；原始输入/失败现场未删。构建阶段的源码与证据后续已随发布提交5f5e7e4入库；现役发布身份见v2.0.14凭证。第一轮目录保留。

本目录存摘要、计时、结果、脚本和哈希。大量完整夹具、生成脚本及失败原型保留设备；不自动清理。ZIP留module/release和设备目录，不入库。

```sh
# 仓库回归，不触碰真实sysfs
uv run --locked --script scripts/test_daemon_overhead.py
uv run --locked --script scripts/test_safety.py
uv run --locked --script scripts/test_tj_layer.py
node scripts/test_webui_units.js
uv run --locked --script scripts/test_deploy_inplace.py
bash scripts/check.sh

# Android，已保存的隔离副本；不会部署
O=/data/local/tmp/eta/daemon-overhead-20261012-1218
/system/bin/sh "$O/full-baseline.sh" 5 0
/system/bin/sh "$O/full-candidate.sh" 5 0
/system/bin/sh "$O/layer-candidate.sh" "$O/layer-fixture"
```

后续状态：候选原地部署、正常跨周期观察、正式发布及线上资产原子替换已完成，分别见候选验收与v2.0.14凭证。真实故障恢复最大间隔和匹配情境电量A/B仍待验证，不能声称已确定实际省电幅度。NekoBox仍排下一阶段，只读核实锁与设置后，在无播放/无MCP活动条件下做20–30分钟熄屏对照，并验证代理、推送和重连。
