# 2026-10-07 云控参数复核

时间为Asia/Shanghai（UTC+08:00），02:13–02:25只读采集。结论见[云控机制](../../../docs/cloud-control.md)末尾“2026-10-07复核”一节。

## 来源

| 位置 | 内容 | 采集方式 |
|---|---|---|
| `/data/vendor/thermal/config/` | mi_thermald云端配置目录 | 列目录，为空 |
| PowerKeeper `cloud_data_sub_module_md5.xml` | 云控子模块版本MD5 | 只读复制 |
| Joyose `teg_config.db`、`SmartP.db`、`teg_config_pref.xml` | 游戏加速云配置 | 只读复制；SQLite以`mode=ro`打开 |

Root环境中`/data/data`当前不是用户0的真实应用数据目录（SukiSU新profile下的挂载视图），本轮从`/data_mirror/data_ce/null/0/`读取。

## 文件

| 文件 | 内容 |
|---|---|
| `joyose-cpu-commands.json` | 从两份booster_config提取的`glk`命令CPU上下限（`MA`/`MM`，两个数依次为cluster0、cluster6，kHz），连同配置头、版本、拉取时间与来源SHA-256；PowerKeeper四个温控子模块与两个已下发模块的MD5 |
| `SHA256SUMS.txt` | 本目录文件校验 |

原始数据库含应用名单与本机使用记录，不入库；设备端副本`/data/local/tmp/thermal_work/cloud-20261007/`另有SHA256SUMS。

## 读法

- `teg_config.db`的booster_config（版本2026042801）完整含`scene_config`与31组`ovrride_config`，提取到143条带CPU上下限的命令。
- `SmartP.db`的booster_config（版本2026090401）头部`lazy_load_booster_config=true`，库内副本没有`scene_config`/`ovrride_config`展开内容，提取为0条；运行时实际采用哪一版本未确认。
- `glk`命令前缀和参数名（MA、MM、MF、WA、BI、BE、BP、SCN）由Joyose解释；MA/MM对应CPU上下限的含义依据取值与`clusterList=[0,6]`判断，具体执行写入哪个节点未追踪。
