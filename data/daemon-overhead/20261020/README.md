# 第二轮守护开销优化：去掉每轮子进程（候选，未部署）

2026-10-20，用户要求“优化模块的消耗”。依据是[现场复核](../../field-review/20261020/README.md)：v2.0.14守护开机以来单核18.8%，每轮约62次fork、14次exec，CPU的87%花在子进程上，读sysfs本身几乎不花时间。本轮只改`module/v2/run.sh`和对应测试，构建了候选包并在手机上做隔离验证；**没有部署，现役仍是v2.0.14（run.sh `f6562e70…`）**。专题见[daemon-overhead.md](../../../docs/daemon-overhead.md)，开放项见safety-audit第10项。

## 候选身份

| 项目 | 值 |
|---|---|
| 基线提交 | c6330d3e3e71e3e826430ca499b235424a2de638 |
| 候选包 | `xiaomi17_charge_thermal_v2.0.14_overhead2-633cb7cf.zip`，1761738字节，437个条目 |
| 候选包SHA256 | e41b274df24057c7681a29cdadd33fad81fc93eb440e74e8099ebd64b23f7c5e |
| run.sh SHA256 | 633cb7cfb53d6b0e13858d5732097ea222351afd715fe3f0213b1350585d939b |
| 与已装模块对比 | 436个文件除run.sh外逐字节一致；customize.sh只在包内 |

module.prop仍是v2.0.14/2014，没有升版本，必须按文件名后缀和哈希区分。候选包在已忽略的`module/release/`，见`candidate.json`。

## 改了什么

思路：在主循环每轮都会走到的路径上，把“命令替换调用函数”改成“函数直接把结果写进变量”，并去掉每轮固定执行、但结果不需要每轮更新的外部命令。

1. 新增变量版读取`rtemp`、`rval`、`rclean`：正常数字读数不再创建子进程；空白、CR、多行、文本等异常输入仍走原来的`tr`/`cat`，结果和返回码与原写法相同。`read_temp`、`read_value`保留给测试和非周期路径。
2. 机身七个传感器、电池、充电泵、boost、芯片温度、开机秒数、频率表查档、充电器投票、台账effective、所有写入后的读回都改用变量版。`state_of_freq`改为`sof_v`，循环变量换成私有名，不再碰`calc_body`的`f`。
3. 充电器投票和effective改为Shell内建逐行解析，语义与原`grep -m1`加贪婪`sed`、`sed | head -1`一致（含本机实测status）。
4. 状态文件：每轮只调用一次`date`，同时给出ts和ts_epoch；`sensors`行直接用本轮`calc_body`的读数，不再重读七个节点；`nolimit_bind`（只用于显示）改为每15轮（约30秒）重查一次`/proc/mounts`。
5. 配置变更检测：锁目录里放一个参考文件，用`touch -r`对齐到配置文件的mtime；平时只用内建`-nt`/`-ot`比较，有差异或参考文件不可用时才`stat`复核，是否重载仍按原来的stat秒值判断。
6. 日志大小检查只在本守护写过日志之后才做。

没有改：两秒等待、读取的传感器数量、所有安全读回、阈值与保护逻辑、配置层校验、状态文件的键名和顺序。

语义上能看到的差别：`sensors`行的数值就是本轮计算机身温度用的那组（原来是同一轮稍后重读，差几毫秒）；ts与ts_epoch不会再跨秒不一致；WebUI上“是否有绑定挂载”最多晚约30秒更新；若有别的程序往engine.log追加，截断要等守护下次写日志时才检查。

## 验证

### 仓库与变异

- check.sh 9项通过；test_safety 114、test_tj_layer 94、test_deploy_inplace 11、WebUI单元全部通过。
- test_daemon_overhead由59项扩到67项。新增8项：变量版读取与原写法逐文件对照（55个输入，含越界、负号位置、CRLF、多行、超长数字、目录与缺失文件）；投票解析与原grep/sed/head对照（22份status另加缺失文件与空路径，含本机实测）；`sof_v`与原查档对照（三张实际频率表的全部边界）且不改动全局变量；开机秒数；配置重载判断在4组各80步随机事件（改mtime、同秒不同纳秒、删参考文件、删配置、删锁目录等）下与“每轮stat比较”逐轮一致；主循环与每轮函数里的命令替换只允许白名单；状态文件键名与顺序不变。
- `mutate.sh`：13个故意改坏的版本全部被测试抓到（`mutate.log`）。“先对齐参考文件再取mtime”这一顺序防的是两步之间的保存，无法稳定构造，属于设计论证，没有测试覆盖。

### 手机原生Shell

为mksh（/system/bin/sh）和BusyBox ash分别生成新夹具后运行：配置层/芯片阈值92项、安全分支108项、新增读取与解析对照5组，两种Shell全部通过（`native-*.log`）。第一次运行误让两种Shell共用一套夹具，ash有9项因夹具已被改写而失败；用v2.0.14原代码在同一份用过的夹具上复现了同样的失败，重新为每种Shell生成夹具后全部通过。

### 完整主循环隔离回放

`prepare_full2.py`以10-12留存的完整输入为模板，生成基线（HEAD）与候选两份副本；所有硬件和配置路径都指向普通文件，setprop/kill/mount有拒绝替身，不含两秒等待和启动段。手机上交替顺序各跑6次、每次20轮（`full-grid.csv`），未固定频率，手机同时在正常使用：

| 每轮 | 基线 v2.0.14 | 候选 |
|---|---:|---:|
| CPU秒中位数（范围） | 0.441（0.200–0.482） | 0.043（0.017–0.057） |
| 墙钟秒中位数（范围） | 0.413（0.205–0.449） | 0.044（0.021–0.060） |
| fork | 69.0 | 2.1 |
| exec | 15.0 | 2.1（date、mv各1；grep每15轮1次） |

fork/exec来自临时tracefs实例（`trace_replay.sh`，结束即删除实例，系统自带实例保持btspi/hsuart/km），用40轮与0轮两次捕获相减去掉启动段（`trace-rounds.txt`）。真实守护每轮另有一次外部`sleep`，回放不含。

输出一致性：常温输入20轮后两份状态文件除ts外59个字段相同；`hot_variant.sh`把两份副本同样加热（七个传感器+6°C、电池44.5°C、充电器投票6000mA）再跑5轮，609个共同文件逐字节一致，CPU上限、GPU上限、充电限流与读回都相同（`hot-variant-result.txt`）。

### 微基准

`bench2.sh`：一次`date`、`stat`、`mv`、`sleep`、`cut`各约3–8毫秒CPU，一次命令替换调用函数约0.4–0.8毫秒，内建读取和`-nt`接近0（`bench2-output.txt`）。

## 不能据此说明的

- 回放的每轮CPU约降到原来的十分之一，但这是隔离副本，不是真实守护；真实单核占用要部署后用同一方法实测。
- 不是整机省电数字。系统本次开机一直无法挂起（suspend成功0次），做电量A/B前要先解决。
- 未接电时每轮写WTR、读cp_master三节点并引发内核报错的问题没有改，需要插拔实测等价；保险丝轮次、曲线回差、充电台账等第10项其余问题也未动。

## 文件

| 文件 | 内容 |
|---|---|
| `candidate.json` | 候选身份 |
| `prepare_full2.py`、`full-grid.csv` | 完整回放生成与计时 |
| `trace_replay.sh`、`tree_rounds.py`、`trace-rounds.txt` | fork/exec捕获与每轮统计 |
| `hot_variant.sh`、`hot-variant-result.txt` | 加热输入下的输出一致性 |
| `prepare_native.py`、`native-*.log` | 手机两种Shell的导出用例与结果 |
| `mutate.sh`、`mutate.log` | 变异对照 |
| `bench2.sh`、`bench2-output.txt` | 外部命令与内建的单次开销 |

原始trace（含全机进程名）、完整回放副本和夹具留在设备`/data/local/tmp/eta/overhead2-20261020/`，不入库。
