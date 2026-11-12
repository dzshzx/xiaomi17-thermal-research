# v2.0.14 发布与线上资产原子部署

2026-10-12用户授权发布，并要求GitHub构建完成后，用线上构建产物整目录原子替换本机模块。全部步骤已完成；没有重启手机，用户配置字节未变。

## 正式发布身份

| 项目 | 已确认值 |
|---|---|
| 版本 | v2.0.14 / 2014 |
| 发布提交 | 5f5e7e46a9b3757bd3d2e24a7c0cd385c8074072 |
| annotated tag对象 | be33b97a8f6efb854f6f76e3a04ad146fd21fb02，解引用到上述发布提交 |
| GitHub CI | 38210434746，success，标签v2.0.14，headSha与标签一致 |
| Release | v2.0.14，正式非草稿、非预发布，已核实latest |
| 发布时间 | 2026-10-12 14:00:39 +08:00 |
| ZIP | xiaomi17_charge_thermal_v2.0.14.zip，1760277字节，437文件 |
| ZIP SHA256 | 20bf52fabcdaf7d74e1d569e07f7b62cd237170c770eaa8e2b4404c77291c193 |
| GitHub资产ID | 632835113，上传者github-actions[bot] |
| run.sh SHA256 | f6562e70366a46d5b37ac7cdbf3e878df3cc7ba15df1100d92338a46fc34a494 |

[Release](https://github.com/dzshzx/xiaomi17-thermal-research/releases/tag/v2.0.14)；[线上构建](https://github.com/dzshzx/xiaomi17-thermal-research/actions/runs/38210434746)。

本地六项检查和干净发布副本的release.sh --dry-run通过后，仅推送main与标签，资产由GitHub工作流构建并上传，没有本地抢先上传Release。已检查CI的六项检查/构建/发布步骤、资产上传者、线上ZIP与.sha256、GitHub digest；线上ZIP与同提交本地构建字节相同。与已验收overhead-f6562e70候选相比，437个文件中只有module.prop的版本号/versionCode变化。

## 本机整目录原子替换

1. 先用同一data文件系统的普通实验目录验证非空目录RENAME_EXCHANGE与交换回退；未用现役目录做探针。
2. 在模块发现目录外准备`/data/adb/xtc-previous-v2014-20261012-1400`。复制阶段得到的SELinux标签按原目录逐项重新设置并验证，442个目录/文件标签匹配。解包实际下载的线上ZIP，运行目录排除customize.sh，436文件完整核对，权限和属主与原目录一致。
3. **2026-10-12 14:03:08.368 +08:00**执行一次renameat2(RENAME_EXCHANGE)。原模块目录inode2861055与暂存目录inode2956565互换；系统调用后读回两个inode和两棵完整文件树均符合预期。发布目录本身不是挂载点/符号链接，两目录st_dev均65086。
4. 原目录完整保留在`/data/adb/xtc-previous-v2014-20261012-1400`，作为回退副本。交换后仅重启守护，返回成功，PID6746→28612。

原子性指目录名称到完整文件树的切换；后续守护重启单独确认，不宣称进程状态或已打开文件句柄也原子迁移。操作脚本带inode/文件树/config/boot_id前置校验，结果不明不能盲目重放。实际未触发回退；回退系统调用机制已在独立探针验证。

## 安装后验收

- 正式线上ZIP对应的436个运行文件逐字节一致，无多余文件，customize.sh未保留；权限、属主和SELinux标签一致。
- `ctl.sh version`为v2.0.14/2014，守护alive PID28612；ARMED、active/nogpu-nochg、tj_state=armed、trip_bad=0。
- 61条连续样本覆盖122.49秒，状态时间戳更新间隔27次2秒、23次3秒，最大3秒。PID和配置哈希保持一致。该正常启动复核没有覆盖所有异常路径。
- 17个CPU/GPU/NSP降频点均105000，dynamic_tj=105000，刷新率温控属性仍52。105个原厂、105个载荷、105个正在使用的配置共315个哈希匹配。
- 配置SHA256始终为1a419f353db54fc8b6c226ec3bb38ff13bd9a86910f1a7200a49408cea004e7b，字节cmp一致；本次正式发布未再touch配置。
- boot_id始终22afb967-8417-41a9-98c3-9e6a18424b01，无手机重启。
- 本轮观测守护CPU合计23.25秒/122.49秒，即单核18.98%；前台活动/频率等没有控制，不与早先候选的11%窗口作同条件对比，也不据此宣称固定占用或节电比例。

线上ZIP及.sha256已放入手机Download。报告与原始部署证据曾放在手机的`/data/local/tmp/eta/release-v2014-20261012-1350`（线上下载、准备清单、交换意图/结果和原始状态）；该目录已于2026-11-12经用户确认删除，留存的记录是本目录里的文件。

## 回归与工程边界

- 发布检查：check.sh、安全114项、Tj94项、开销59项、部署11项、WebUI全部通过；本地脚本和GitHub CI均包含新开销测试。
- 同逻辑候选此前的双Shell与真机跨周期验收见[隔离验证](../../daemon-overhead/20261012/continued/README.md)、[候选部署观察](../../daemon-overhead/20261012/deployed/README.md)。
- WebUI、保护阈值、固定两秒等待和四套载荷与候选保持不变。本次没有故障注入、升温负载或更改Scene/VPN设置。
- 严格同条件电量A/B、自然高温和异常恢复路径最长间隔仍开放。NekoBox唤醒为下一阶段独立研究。
- 无关data/charge-soc的26个文件保留原位、哈希复核不变，未进入本次提交。为满足发布脚本干净工作区要求，使用独立发布克隆，没有全量暂存或清场。

流程合同见[release-flow.md](../../../docs/release-flow.md)。本目录的CI/资产身份与交换摘要是本次已执行事件的证据；后续文档提交不改变v2.0.14标签与发行包。
