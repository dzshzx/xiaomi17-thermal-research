# NekoBox 持续唤醒：本机只读诊断

## 当前结论

configuration.db中acquireWakeLock为00（关闭），batterystats与PowerManager当前锁列表中都没有sagernet:vpn（2026-10-20实机核对）。关闭后的连接可靠性与熄屏收益仍未测量；同期系统自开机后挂起成功0次，主要被移动数据唤醒源中止（见[2026-10-20现场复核](../data/field-review/20261020/README.md)），所以只关这一把锁并未让手机进入深睡。MT管理器`bin.mt.plus:Mcp`另持有一把长唤醒锁。

持锁的原因：“软件设置 → 获取唤醒锁（保持 CPU 开启）”开启时，服务按该开关持续持有sagernet:vpn部分唤醒锁。这是正常路径，不是锁泄漏，不需要修改APK。本机安装包身份、四个设置键的读取结果与查询范围见[data/nekobox-wakelock/20261012](../data/nekobox-wakelock/20261012/README.md)。

## 设置键语义

| 键 | 语义 |
|---|---|
| acquireWakeLock | 获取唤醒锁；代码缺省为false，true是持久化设置值，不能据此推断谁启用了它 |
| wakeResetConnections | 读取于DEVICE_IDLE_MODE_CHANGED的退出idle分支，不是“每次亮屏重置” |
| networkChangeResetConnections | 网络变化时的连接重置，另一独立开关 |
| serviceMode | VPN模式 |

类型解释来自同一APK的KeyValuePair.getBoolean/getString：boolean为type1、首字节非零，string为type5的UTF-8。

## 安装包代码链

获取/释放、默认值和关键分支用原始smali确认（JADX部分协程类有反编译警告）。

1. `SettingsPreferenceFragment`把ACQUIRE_WAKE_LOCK绑定到reloadListener，后者调用UtilsKt.needReload。
2. `UtilsKt.needReload`在服务启动时显示“重载代理服务以应用修改”，点击应用才进入SagerNet.reloadService并发送应用自己的RELOAD请求。只写入设置值不等于已有WakeLock立即释放。
3. `BaseService.Interface.lateInit`先释放此前的锁并清空引用，再读取DataStore.acquireWakeLock；true才调用acquireWakeLock，false仅更新通知状态。服务启动协程在启动代理进程后调用lateInit。
4. `VpnService.acquireWakeLock`调用PowerManager.newWakeLock(1,"sagernet:vpn")，随后调用无timeout的acquire()，再保存该对象。系统实际读数也显示PARTIAL_WAKE_LOCK。
5. 正常停止/清理路径`VpnService.killProcesses → BaseService.Interface.killProcesses`关闭代理并release锁、清空引用。异常情况没有验证，不宣称它在所有异常下都正确释放。

BaseService.reload存在选择器快速分支：满足canReloadSelector时只selectOutbound并返回；常规分支才stopRunner(restart=true)。改这个设置后，以系统锁消失和代理重新可用为验收，而不是只看到“应用”被点击；必要时使用应用正常停止/启动一次，不直接改数据库、撤WAKE_LOCK权限或杀后台进程。

本机安装包名带mod，不能直接当作公开MatsuriDayo/NekoBoxForAndroid某次提交的构建；公开源码只作实现对照。

## 剩余后续

代理连接与推送可靠性没有在本项目内验收。剩余步骤：

1. 熄屏对照20–30分钟：无播放、无MT MCP活动、相同网络/温度/电量范围；以起止电量计、挂起时间、唤醒锁为主要指标，避免每两秒轮询本身制造唤醒。须同时处理移动数据唤醒导致的挂起失败；关闭MCP或其他服务需对应确认。
2. 验证消息推送、亮屏恢复、Wi-Fi/移动网络切换和重连；省电收益与可靠性一起判定。不承诺关闭此选项必然不掉线或能省多少瓦。
3. 若要重新打开或再改这项设置：可能短暂中断代理，需要用户明确同意；若锁未消失，先确认是否走了选择器快路径，不盲目重复切换。

原始证据只在设备/data/local/tmp/eta/nekobox-wakelock-20261012-1500；仓库只存脱敏摘要，不上传安装APK、完整反编译树、用户数据库或凭据。
