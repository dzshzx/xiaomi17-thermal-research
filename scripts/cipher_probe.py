#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
# 对比 加密/明文 文件对，尝试识别加密方案
import sys

def load(p):
    return open(p, 'rb').read()

enc = load(sys.argv[1])
dec = load(sys.argv[2])
print("加密 %d 字节 / 明文 %d 字节 / 差 %d" % (len(enc), len(dec), len(enc) - len(dec)))

# 明文开头是否出现在密文中（说明是整体变换而非偏移）
print("\n明文前 32 字节:", dec[:32])
print("密文前 32 字节:", enc[:32].hex())

# 尝试：密文是否 = 明文 XOR 某 keystream？比较长度对齐后的差异
n = min(len(enc), len(dec))
print("\n--- 逐字节前 64 字节对照（enc, dec, xor）---")
for i in range(min(64, n)):
    print(" %3d  0x%02x  %-3s  ^= 0x%02x" % (i, enc[i], chr(dec[i]) if 32 <= dec[i] < 127 else '.', enc[i] ^ dec[i]))

# XOR 结果是否呈现重复周期（简单流密码/固定密钥）
ks = bytes(enc[i] ^ dec[i] for i in range(n))
print("\nXOR 结果前 64 字节 hex:", ks[:64].hex())

# 找周期
for period in range(2, 33):
    ok = all(ks[i] == ks[i % period] for i in range(min(len(ks), 256)))
    if ok:
        print("发现周期 =", period, " 密钥 =", ks[:period].hex())
        break
else:
    print("在前 256 字节内未发现 <=32 的重复周期（非简单重复密钥 XOR）")

# 统计 XOR 结果的取值分布（若为随机密钥流，取值应较均匀）
from collections import Counter
c = Counter(ks)
print("\nXOR 取值 Top10:", c.most_common(10))
print("不同取值数:", len(c), "/ 256")
