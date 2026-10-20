# NekoBox 持续唤醒：本机只读诊断

## 当前结论

**2026-10-20复查**：configuration.db中acquireWakeLock已为00（关闭），该文件修改时间2026-10-18 13:22；当天batterystats（07:31充满后约4小时）与PowerManager当前锁列表中都没有sagernet:vpn。关闭由谁、以何种方式完成没有记录，本轮也没有改动它。关闭后的连接可靠性与熄屏收益仍未测量；同期系统自开机后挂起成功0次，主要被移动数据唤醒源中止（见[2026-10-20现场复核](../data/field-review/20261020/README.md)），所以只关这一把锁并未让手机进入深睡。

以下为2026-10-12的定位结论。

2026-10-12。已核对本机已安装APK、四个选定设置键和系统锁状态：**当时开启了“软件设置 → 获取唤醒锁（保持 CPU 开启）”，服务会按该开关持续持有sagernet:vpn部分唤醒锁。** 现有观察与这条正常路径吻合，不需要先修改APK，也不足以诊断成锁泄漏。

该轮没有切换设置、重载/重连VPN、修改appops或数据库。

## 本机身份与可见事实

- 包名com.nb4a，版本1.4.2-mod-8/230，UID10510；从实际安装路径复制APK，源/副本SHA256一致：a08d7c692794d036167c5aeb7ca802b86d8364f6289247814fb4b3414c65029b。
- 系统15:02:22读回sagernet:vpn已持有约15小时36分，WAKE_LOCK appop为allow/running，后台PID10944。后续同一PID/同一启动时刻的60.12秒短窗，锁持续到约15小时46分。
- 该短窗后台进程自身CPU0.20秒、已回收子进程0，约单核0.33%；主界面进程0个CPU计时tick。计时分辨率10ms，未统计所有内核网络处理或整机电量归属；低进程CPU不代表允许系统挂起。
- MT管理器bin.mt.plus:Mcp同时持有另一把长唤醒锁。本轮屏幕为Awake，不能当成熄屏待机测试；仅释放NekoBox一把锁不保证系统就能挂起。
- 初始媒体状态未看到PLAYING会话；这只代表该时刻，正式熄屏实验前仍需重新核对播放、MCP、屏幕与任务。

温控模块保持v2.0.14正常运行，没有把这项研究混入模块发行包。此前清场的提交7938348和a61c6f1已在origin/main，两处批准副本不存在，原始输入与回退树保留。

## 仅查询四个设置键

先读取configuration.db的schema，再以SQLite只读连接与query_only查询四个固定键；不打开sager_net.db，不复制用户数据库，不读取订阅、节点或自定义配置内容。查询前后数据库SHA一致。

| 键 | 类型/原字节 | 当前语义 |
|---|---|---|
| acquireWakeLock | valueType=1，01 | 开启获取唤醒锁 |
| wakeResetConnections | valueType=1，00 | 退出设备idle状态时的连接重置关闭 |
| networkChangeResetConnections | valueType=1，01 | 网络变化时的连接重置开启 |
| serviceMode | valueType=5，UTF-8 vpn | VPN模式 |

类型解释来自同一APK的KeyValuePair.getBoolean/getString：boolean为type1、首字节非零，string为type5的UTF-8。acquireWakeLock代码缺省为false，当前true是持久化设置值；不能据此推断是谁、何时或为什么启用了它。

## 安装包代码链

主要代码为普通Kotlin/Java DEX，使用已安装的Debian JADX、baksmali及Apktool只读解码。JADX部分协程类有反编译警告，因此获取/释放、默认值和关键分支另用原始smali确认；没有重打包或安装修改版。

1. `SettingsPreferenceFragment`把ACQUIRE_WAKE_LOCK绑定到reloadListener，后者调用UtilsKt.needReload。
2. `UtilsKt.needReload`在服务启动时显示“重载代理服务以应用修改”，点击应用才进入SagerNet.reloadService并发送应用自己的RELOAD请求。只写入设置值不等于已有WakeLock立即释放。
3. `BaseService.Interface.lateInit`先释放此前的锁并清空引用，再读取DataStore.acquireWakeLock；true才调用acquireWakeLock，false仅更新通知状态。服务启动协程在启动代理进程后调用lateInit。
4. `VpnService.acquireWakeLock`调用PowerManager.newWakeLock(1,"sagernet:vpn")，随后调用无timeout的acquire()，再保存该对象。系统实际读回也显示PARTIAL_WAKE_LOCK。
5. 正常停止/清理路径`VpnService.killProcesses → BaseService.Interface.killProcesses`关闭代理并release锁、清空引用。此次没有执行这条路径验证异常情况，因此不宣称它在所有异常下都正确释放。

### 重载的一个边界

BaseService.reload存在选择器快速分支：满足canReloadSelector时只selectOutbound并返回；常规分支才stopRunner(restart=true)。本轮未查询用户profile/group，所以不判断当前连接属于哪一类。后续必须以系统锁消失和代理重新可用为验收，而不是只看到“应用”被点击；必要时使用应用正常停止/启动一次，不直接改数据库、撤WAKE_LOCK权限或杀后台进程。

`wakeResetConnections`在此安装包中读取于DEVICE_IDLE_MODE_CHANGED退出idle分支，不应简单称为“每次亮屏重置”；网络变化重置是另一独立开关。本轮保持它们不动，避免一次更改多个变量。

## 核验与来源边界

本机证据组合为：实际APK哈希 → smali方法 → 设置资源/中文标签 → 只读持久化值 → 系统锁读回。12项静态/证据一致性断言通过，包含无timeout acquire、lateInit条件、停止release、类型解码、默认false的合成lambda路由、UI键和重载分支。它们不是“关闭开关后仍能稳定代理”的动态验收。

公开MatsuriDayo/NekoBoxForAndroid的BaseService源码可作实现对照，已读到类似lateInit/killProcesses逻辑；当前公开main提交5768494d8ae3c74a057bb6d46c0f8dc071b0d821仅记录为参考。不能把名称带mod的安装包直接当作该公开提交的构建，改包来源未在本轮确认。Android官方WakeLock说明用于平台语义参考。

公开检索通道没有返回可用来源条目，改用原始源码/Android官方页面读取；一次VpnService源码页面请求超时，不据此声称源码不存在。最终本机结论不依赖搜索摘要。网页来源见[sources.json](../data/nekobox-wakelock/20261012/sources.json)。

## 最小后续方案（2026-10-12制定）

第1、2步的设置已于2026-10-18处于关闭状态、锁已消失（见当前结论）；代理连接与推送可靠性没有在本项目内验收。剩余的熄屏对照须同时处理移动数据唤醒导致的挂起失败。

1. 通过NekoBox自身设置关闭“获取唤醒锁”，保持其他代理参数不变，允许一次正常重载/重连。可能短暂中断代理；需要用户明确同意。
2. 读回acquireWakeLock=false、系统sagernet:vpn锁消失，并检查代理连接、DNS和常用访问恢复。不能只相信UI状态。
3. 若锁未消失，先确认是否走了选择器快路径，不盲目重复切换；若连接异常，按同一入口恢复开关并正常重连，核对结果。
4. 再安排20–30分钟熄屏对照：无播放、无MT MCP活动、相同网络/温度/电量范围；以起止电量计、挂起时间、唤醒锁为主要指标，避免每两秒轮询本身制造唤醒。关闭MCP或其他服务亦需对应确认。
5. 最后验证消息推送、亮屏恢复、Wi-Fi/移动网络切换和重连；省电收益与可靠性一起判定。当前不承诺关闭此选项必然不掉线或能省多少瓦。

原始证据：/data/local/tmp/eta/nekobox-wakelock-20261012-1500。仓库只存脱敏摘要，不上传安装APK、完整反编译树、用户数据库或凭据。复现与查询范围见[data/nekobox-wakelock/20261012](../data/nekobox-wakelock/20261012/README.md)。
