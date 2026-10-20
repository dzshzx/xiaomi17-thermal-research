# NekoBox 持续唤醒只读证据

2026-10-12。专题见[nekobox-wakelock.md](../../../docs/nekobox-wakelock.md)。只读定位，未切换开关、重载/停止VPN、修改数据库或重打包。本目录在2026-10-20知识收尾时入库；2026-10-20复查结果写在专题，本目录文件保持当时内容。

## 证据

- installed APK：com.nb4a 1.4.2-mod-8/230，SHA256 a08d7c692794d036167c5aeb7ca802b86d8364f6289247814fb4b3414c65029b。
- settings-selected.json：只读schema与四个固定键的类型/原字节，查询前后整个configuration.db哈希一致。未复制数据库，不查询订阅/节点值，不打开sager_net.db。
- evidence-summary.json：本机smali方法的SHA、UI中文标签及12项静态证据断言。声明true导致lateInit获取锁，停止正常路径release；不是动态切换或长期连接验证。
- short-summary.json：已知两个PID约60秒CPU差分及目标/MT锁状态，不是待机功率或每App独占功耗。
- sources.json：本机输入为权威；公开上游和Android官方页仅作对照，mod来源未认定。
- readonly-final.json：APK、白名单设置/数据库摘要、PID和模块状态的末次核验；没有服务控制或配置写入。

## 原始文件留存

/data/local/tmp/eta/nekobox-wakelock-20261012-1500下保留已安装APK副本、JADX只选类输出、baksmali选类反汇编、资源解码、原始锁和CPU窗口、extract_evidence.py与observe-short.sh。这些文件不进入本次仓库摘要；原始本机目录权限0700。

部分JADX类返回反编译警告，关键方法以原始smali核验。初次选取合成默认值lambda时，JADX别名包路径与真实moe/matsuri/nb4a路径不同；已按smali引用定位正确类。没有把工具警告当成目标不可分析，也没有依赖缺失的函数体下结论。

## 复现范围

Python脚本只在原始目录操作APK副本和摘要，执行`python3 extract_evidence.py`应为12项PASS；依赖已保存的选类smali，不是脱离原始目录的独立通用测试。

运行观察脚本固定了当时已知PID，复用前须先验证PID/启动时刻，不得把PID复用误当同一服务。完整重连及熄屏对照尚待用户允许；其合格条件是锁释放、代理/推送可用，以及排除MT MCP/播放等另一持续唤醒来源后的起止电量与挂起时间。
