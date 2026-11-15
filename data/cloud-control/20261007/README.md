# 2026-10-07 云控参数复核

时间为 Asia/Shanghai（UTC+08:00），02:13–02:25 只读采集。结论见[云控机制](../../../docs/cloud-control.md)末尾的复核一节。

## 来源

| 位置 | 内容 | 采集方式 |
|---|---|---|
| `/data/vendor/thermal/config/` | mi_thermald 云端配置目录 | 列目录，为空 |
| PowerKeeper `cloud_data_sub_module_md5.xml` | 云控子模块版本 MD5 | 只读复制 |
| Joyose `teg_config.db`、`SmartP.db`、`teg_config_pref.xml` | 游戏加速云配置 | 只读复制；SQLite 以 `mode=ro` 打开 |

应用数据从 `/data_mirror/data_ce/null/0/` 读取（Root 下的 `/data/data` 不是用户 0 的真实目录）。

## 文件

| 文件 | 内容 |
|---|---|
| `joyose-cpu-commands.json` | 从两份 booster_config 提取的 `glk` 命令 CPU 上下限（`MA`/`MM`，两个数依次为 cluster0、cluster6，kHz），连同配置头、版本、拉取时间与来源 SHA-256；PowerKeeper 四个温控子模块与两个已下发模块的 MD5 |
| `SHA256SUMS.txt` | 本目录文件校验 |

原始数据库含应用名单与本机使用记录，不入库；设备端副本 `/data/local/tmp/thermal_work/cloud-20261007/` 另有 SHA256SUMS。`SmartP.db` 的 booster_config（2026090401）为延迟加载、提取为 0 条，运行时 Joyose 实际采用哪一版本未确认。
