# 温控守护开销与验证边界

## 当前结论

守护是 Go 静态二进制 xtcd，常态每轮不创建子进程（真机单核约 0.2%–0.9%，fork/exec 0，见 [daemon-v3.md](daemon-v3.md) 与 [safety-audit.md](safety-audit.md)「v3.0.0发布验收」；进程模型见 `module/v3/CLAUDE.md`）。shell 版 v2 的两轮降开销优化与测量数字在 `data/daemon-overhead/20261012/`、`data/daemon-overhead/20261020/` 与 [data/releases/v2.0.14](../data/releases/v2.0.14/README.md)。

## 测量口径

- 单核CPU%表示一颗CPU核被占满的时间，不是整机电量。瞬时电流积分与电量计差分有未解释差异；不直接相减给出节电瓦数。
- 做电量A/B前要先让系统能正常挂起，否则守护的差异会被醒着待机的底噪淹没。一次实测开机后挂起成功0次（失败906次，主要被移动数据唤醒源中止），熄屏平均约211mA（[data/field-review/20261020](../data/field-review/20261020/README.md)）。
- 状态文件更新间隔不是保险丝调用时刻或其最大响应时延，不能据此给出所有路径的响应上界。

## 取舍与设备上的坑

- 不以延长保护检查周期换取开销下降。
- Toybox 的 `sha256sum -c` 不处理 stdin 却返回 0（Linux 测试不暴露，手机上篡改用例才失败）；手机 shell 里校验要显式 `-c -` 并核对完整的「文件: OK」输出。
- 读 `/sys/power/wakeup_count` 会阻塞到下一次唤醒事件，采集脚本不要读它。
- 手机 mksh 上一次外部命令（date、stat、mv、cut 等）约 3–8 ms CPU，命令替换调用 shell 函数约 0.4–1.2 ms，内建读取接近 0（微基准见 `data/daemon-overhead/20261020/bench2-output.txt` 与 `data/field-review/20261020/`）。

## 相关记录

NekoBox 的「获取唤醒锁」选项与待机对照见[nekobox-wakelock.md](nekobox-wakelock.md)。

## 尚待推进

匹配情境（固定亮度、前台、播放、网络和温度）且系统能正常挂起时的电量A/B，尚未做。
