# 2026-10-07 用户提供的第三方温控模块静态分析

时间为Asia/Shanghai（UTC+08:00）。结论见[社区研究对照](../../../docs/community-research.md)文末“S11：定制温控v6.2”一节。

## 范围

- 输入：用户放在`/storage/emulated/0/Download/定制温控v6.2.zip`的模块包（116547字节）。
- 方法：解压后阅读脚本与WebUI源码，解析两个ELF的符号表和可打印字符串；用本机解码器的派生材料及仓库已有的legacy字面量做等值比较，并用openssl对`/odm/etc`副本做解密校验。
- 未执行模块内任何程序，未安装模块，未写`/data/vendor/thermal/config/`。比较只记录是否相等，派生材料不写入本目录。

## 文件

| 文件 | 内容 |
|---|---|
| `analysis.json` | ZIP与14个文件的大小/SHA-256、module.prop字段、两个ELF的选定函数名与字符串、两处常量与本机解码材料的等值结果、4个`/odm/etc`配置的解密校验、mi_thermald中的覆盖目录字符串及机制摘要 |
| `SHA256SUMS.txt` | 本目录文件校验 |

第三方脚本与二进制不入库。设备副本：`/data/local/tmp/thermal_work/peer-module-v6.2/`（`module.zip`及解压目录`src/`）。
