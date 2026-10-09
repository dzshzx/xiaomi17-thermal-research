# 充电影子表：接入覆盖矩阵

核对日期：2026-10-06（UTC+08:00），基线e4c483e。本页是[生命周期接入审查](charge-shadow-lifetime.md)第6节门槛的落实：把固定quickchg驱动里每一个触及持久别名槽的指令、每个工作项、BAA写者可达路径和原厂remove行为，逐一绑定到协作生命周期模型的具体义务。仍是离线静态证据与模型检查；适配器未实现，每一行的`adapter_status`均为`not_implemented`。

## 当前结论速览

1. 对固定quickchg全部`.text`做穷举，触及`#3064/#3080/#3088`的指令共20条；其中16条读、3条写别名，1条是偏移碰撞（`vfc_work 27a0`以工作指针为基，实际读`D+3312`），被显式排除。表与ELF任一漂移都会让采集脚本失败。
2. 新增此前未列出的读者：`select_stage`对`D+3080`三处、`D+3088`三处；`regulation`对`D+3080/3088`各一处及`D+3064`另三处；`start`第二处`998c`。parallel两个槽各自有独立读者，必须作为两个独立别名登记和重绑。
3. BAA写者在quickchg内没有直接`bl`调用，只经`.data`中`g_quickchg_smartchg_if_ops`偏移72的重定位槽发布；mca_smart_charge内三处`ldr [x8,#72]`后`blr`均在`smart_charge_file_close`。写者入口是文件release回调，审计枚举的直接mutex调用没有覆盖它。
4. 原厂`mca_quick_charge_remove`只调用`mca_sysfs_remove_link_group`，不取消或flush任何工作项。接入不能把remove当作worker排空。
5. 矩阵10行：准入门控、parallel选择器、status/start/regulation/stage四类读者、5个工作项、BAA写者、remove、偏移碰撞；15项绑定测试把每个访问族作为pin回放，模型在该族释放前拒绝grace/collect；24种混合释放次序全部通过。5项模型故障和1项矩阵证据篡改都被检测。

证据：[data/charge-integration-matrix/20261006](../data/charge-integration-matrix/20261006/README.md)。验收和开放项仍统一在[safety-audit.md](safety-audit.md)。

## 1. 别名槽访问点

`D`为驱动结构解释，基址寄存器由各函数序言锚点（`select_stage 60a8`、`qc_regulation 652c`、`regulation 6948`、`start 97cc`均为`mov xN, x0`）或线性序言检查（`x0`在访问前未被改写且无分支）确定。

| 函数 | 地址 | 槽 | 角色 |
|---|---|---|---|
| mca_quick_charge_get_status | 3a4c | D+3064 | 读者 |
| mca_quick_charge_select_stage | 62d4、630c、635c | D+3080 | 读者 |
| mca_quick_charge_select_stage | 63cc、6404、6454 | D+3088 | 读者 |
| mca_qc_quick_charge_regulation | 6538 | D+3064 | 读者 |
| mca_quick_charge_regulation | 6958、6984、6a00、7044 | D+3064 | 读者 |
| mca_quick_charge_regulation | 6e24 | D+3080 | 读者 |
| mca_quick_charge_regulation | 6f30 | D+3088 | 读者 |
| mca_quick_charge_start_charging | 988c、998c | D+3064 | 读者 |
| mca_quick_charge_can_tbat_do_charge | 8638 | D+3064 | 别名写入 |
| mca_quick_get_parallel_volt_para | 8800、8844 | D+3080+8*index | 别名写入 |
| mca_quick_charge_vfc_work | 27a0 | 非别名（D+3312） | 排除 |

parallel选择器的`x9 = D + 8*index`，index来自调用方传0/1，两条store分别写行内+48和+24。`D+3088`的读者证明第二槽不是备用字段。

## 2. 矩阵

| 行 | 访问点 | 协作义务 | 模型API |
|---|---|---|---|
| admission_gate | 8638 | 门控选择前先`admission()`；只在active代际上登记`D+3064` | admission、alias_attach |
| parallel_selector | 8800、8844 | `D+3080/D+3088`作为两个独立别名登记；停机确认后分别重绑 | alias_attach、alias_rebind_stock |
| status_reader | 3a4c–3a68 | 读链前后`reader_enter(alias)/reader_exit`；pin存在时grace阻塞 | reader_enter、reader_exit、grace_ack |
| start_reader | 988c、998c | 启动全程pin；撤回后启动必须看到原厂根 | reader_enter、reader_exit |
| regulation_reader | 6538、6958、6984、6a00、6e24、6f30、7044 | 每次调节pin三个槽；运行在monitor worker上下文 | reader_enter、reader_exit、worker_enter、worker_exit |
| stage_reader | 62d4–6454 | 阶段选择pin两个parallel槽 | reader_enter、reader_exit |
| workers | D+40/144/248/352/456 | 五个工作项登记；stop只取消D+248；VFC不得自取消；monitor重排队需显式排空 | worker_enter、worker_exit、stop_dispatch_context |
| baa_writer | affc、b004、b03c | 写者登记；旧数组kfree须等前一数组读者；分配失败的部分更新按故障处理 | writer_enter、writer_exit |
| driver_remove | 149c | remove不排空worker；collect在worker存在时阻塞 | worker_exit、collect |
| slot_offset_collision | 27a0 | 排除于读者义务 | 无 |

## 3. 已验证与未验证

绑定测试（`test_charge_integration_matrix.py`，15项）：固定计数与锚点、全部别名访问以驱动指针为基或被显式排除、remove不排空、BAA仅经ops槽可达、每个读者点/工作项/写者单独pin、parallel槽独立、stop不能在VFC内发出、4族×24种释放次序。模型故障（忽略别名/读者/worker/写者、允许VFC自取消）和篡改矩阵证据各被测试拒绝。

未覆盖：读者的调用方（process_event、sysfs、notifier）、锚点与访问之间的寄存器改写、BAA之外的间接派发形态、锁序、RCU、异步延迟和任何运行时行为。矩阵把义务和模型API对上了，但没有一行是已实现的适配。

## 4. 复现

```sh
BASE=/workspace/mounts/data/local/tmp/thermal_work
DRIVER=$BASE/strategy-engineering-20261006/drivers/mca_strategy_quickchg.ko
SMART=$BASE/strategy-engineering-20261006/drivers/mca_smart_charge.ko
cd scripts
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script charge_integration_matrix.py "$DRIVER" "$SMART" 新矩阵目录
MATRIX=新矩阵目录/matrix.json PYTHONDONTWRITEBYTECODE=1 uv run --locked --script test_charge_integration_matrix.py
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script test_charge_integration_matrix.py   # 使用归档矩阵
```

下一步按矩阵逐行实现适配接口，先从读者登记（status/start/regulation/stage）和两个parallel别名开始，再处理worker排空与BAA写者协调；实际内核锁/RCU、停机读回和真机验收仍在[safety-audit.md](safety-audit.md)开放项。
