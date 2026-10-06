# 第1步只读定位（2026-10-06，无写入）

## 内核符号真实地址（临时 kptr_restrict=0 读取后已恢复为2）
.text base = 0xffffffd488868000
can_tbat_do_charge = 0xffffffd48887033c
.data base = 0xffffffd4738ba0c8  mca_quick_charge_info_driver
g_strategy_quickchg_if_ops = 0xffffffd4738ba1b8

## 内核内存访问通道探测
/proc/kcore: 不存在; /dev/kmem: 不存在; /dev/mem: 不存在 → 无用户态内核内存通道
CONFIG_KPROBES=y; CONFIG_MODULE_SIG=y; MODULE_SIG_FORCE 未设(未签名模块可加载仅taint)
CONFIG_MODULE_SIG_PROTECT=y + protected_module_names_list(保护列表,需确认不影响新模块加载)
内核 6.12.69-android16-6 GKI; KernelSU 4.2.0

## DT 温度表(运行时初值来源,probe解析后kmalloc拷贝) batt_para=0/atl → batt_para_atl
档结构9字段: min max f1 f2 current normal_para ffc_para ? ffc_stage
-65535 13 0 2 0 null null null null 13 18 0 2 3708 normal_para_13_18 null null null 18 23 0 1 12360 normal_para_18_23 ffc_para_18_23 null ffc_stage_18_23 23 38 0 0 18400 normal_para_23_38 ffc_para_23_38 null ffc_stage_23_38 38 43 1 0 18400 normal_para_38_43 ffc_para_38_43 null ffc_stage_38_43 43 48 1 0 18400 normal_para_43_48 ffc_para_43_48 null ffc_stage_43_48 48 65535 2 0 0 null null null null 

最高快充档 [43,48) current=18400; 禁充档 [48,65535) current=0 → 48°C门控在此
目标: 43,48→43,52 ; 48,65535→52,65535
