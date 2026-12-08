// Package thermalcfg 离线读取并改写 mi_thermald 场景配置：
// 包含基于指定版本厂商 ELF 重建的编解码器、经格式校验的独立 GPU 监控、有线充电限流与
// dynamic_ttj 监控移除逻辑，以及生成候选目录的命令。本包不执行厂商 ELF，不挂载、安装、
// 重载 mi_thermald 或写入任何设备节点；派生的密钥材料绝不打印或写入文件。
package thermalcfg

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CodecPin 是下列偏移表唯一核对过的指定版本 mi_thermald ELF 的 SHA-256。
// 当 ELF 变更时，必须先在新 ELF 上重新审计编解码器与偏移量再更新此值；
// 绝不可仅修改摘要校验值（见 docs/safety-audit.md 第 10 项）。
const CodecPin = "adb34daeffe08d621173460796281420fa31c2d8489360294f21a3322b1e88a9"

// 编解码格式类型。
const (
	KindWrapped   = "wrapped-aes-cbc"
	KindLegacy    = "legacy-aes-cbc"
	KindPlaintext = "plaintext"
)

var legacyKey = []byte("thermalopenssl.h")

// CodecError 表示编解码器身份校验、格式或编解码往返失败。
type CodecError struct{ Msg string }

func (e *CodecError) Error() string { return e.Msg }

func codecErr(format string, a ...any) error { return &CodecError{Msg: fmt.Sprintf(format, a...)} }

// Codec 是指定版本 mi_thermald 的离线编解码器。
type Codec struct {
	ELFSHA256   string
	permutation [16]int
	rounds      [9][2][]uint32
	final       []byte
	material    []byte
}

// NewCodec 以纯数据方式读取 path 处的 ELF 文件并重建配置文件密钥。
func NewCodec(path string) (*Codec, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	c := &Codec{ELFSHA256: hex.EncodeToString(sum[:])}
	if c.ELFSHA256 != CodecPin {
		return nil, codecErr("mi_thermald identity mismatch: table offsets are only verified for the pinned ELF; re-audit the codec on the new ELF before updating PIN (docs/safety-audit.md item 10)")
	}
	// 取自 ELF 虚拟地址 0xc4c98 处指令及逆行查表辅助函数的精确常量。
	seen := make([]bool, 16)
	for i := range 16 {
		v := binary.LittleEndian.Uint32(b[0x9bc00+4*i:])
		if v >= 16 || seen[v] {
			return nil, codecErr("invalid permutation")
		}
		seen[v] = true
		c.permutation[i] = int(v)
	}
	for i := range 9 {
		c.rounds[i][0] = words(b, 0x52bc0+i*0x4000)
		c.rounds[i][1] = words(b, 0x77bc0+i*0x4000)
	}
	c.final = b[0x76bc0:0x77bc0]
	return c, c.unwrapMaterial(b)
}

func words(b []byte, off int) []uint32 {
	out := make([]uint32, 4096)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(b[off+4*i:])
	}
	return out
}

func (c *Codec) unwrapMaterial(b []byte) error {
	hidden, _, _ := bytes.Cut(b[0xd055a:], []byte{0})
	wrapped, err := hex.DecodeString(string(hidden))
	if err != nil {
		return codecErr("wrapped material malformed")
	}
	if len(wrapped) != 32 {
		return codecErr("wrapped length mismatch")
	}
	iv := make([]byte, 16)
	var plain []byte
	for i := 0; i < 32; i += 16 {
		block := wrapped[i : i+16]
		out := c.whiteboxBlock(block)
		for j := range out {
			out[j] ^= iv[j]
		}
		plain = append(plain, out...)
		iv = block
	}
	pad := int(plain[len(plain)-1])
	if pad < 1 || pad > 16 || !bytes.Equal(plain[len(plain)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return codecErr("white-box padding mismatch")
	}
	c.material = plain[:len(plain)-pad]
	if len(c.material) != 16 {
		return codecErr("derived profile material length mismatch")
	}
	return nil
}

func (c *Codec) whiteboxBlock(block []byte) []byte {
	state := slices.Clone(block)
	permute := func(s []byte) []byte {
		out := make([]byte, 16)
		for i, k := range c.permutation {
			out[i] = s[k]
		}
		return out
	}
	for _, tables := range c.rounds {
		state = permute(state)
		for _, t := range tables {
			next := make([]byte, 0, 16)
			for j := 0; j < 16; j += 4 {
				v := t[j*256+int(state[j])] ^ t[(j+1)*256+int(state[j+1])] ^ t[(j+2)*256+int(state[j+2])] ^ t[(j+3)*256+int(state[j+3])]
				next = binary.BigEndian.AppendUint32(next, v)
			}
			state = next
		}
	}
	state = permute(state)
	out := make([]byte, 16)
	for i := range out {
		out[i] = c.final[i*256+int(state[i])]
	}
	return out
}

func (c *Codec) key(legacy bool) []byte {
	if legacy {
		return legacyKey
	}
	return c.material
}

// crypt 使用密钥同时作为 IV 并采用 PKCS#7 填充执行 AES-128-CBC 加解密，
// 与 mi_thermald 传给 OpenSSL 的参数一致。
func (c *Codec) crypt(data []byte, decrypt, legacy bool) ([]byte, error) {
	k := c.key(legacy)
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	if !decrypt {
		pad := 16 - len(data)%16
		buf := append(slices.Clone(data), bytes.Repeat([]byte{byte(pad)}, pad)...)
		cipher.NewCBCEncrypter(block, k).CryptBlocks(buf, buf)
		return buf, nil
	}
	if len(data) == 0 || len(data)%16 != 0 {
		return nil, codecErr("ciphertext must contain full blocks")
	}
	buf := slices.Clone(data)
	cipher.NewCBCDecrypter(block, k).CryptBlocks(buf, buf)
	pad := int(buf[len(buf)-1])
	if pad < 1 || pad > 16 || !bytes.Equal(buf[len(buf)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return nil, codecErr("CBC padding validation failed")
	}
	return buf[:len(buf)-pad], nil
}

// Decrypt 使用派生出的配置文件密钥解密 data。
func (c *Codec) Decrypt(data []byte) ([]byte, error) { return c.crypt(data, true, false) }

// Encrypt 按指定的 kind（wrapped、legacy 或 plaintext）编码 data。
func (c *Codec) Encrypt(data []byte, kind string) ([]byte, error) {
	switch kind {
	case KindPlaintext:
		return data, nil
	case KindWrapped, KindLegacy:
		return c.crypt(data, false, kind == KindLegacy)
	}
	return nil, codecErr("unsupported encode kind")
}

// hasControl 判断 s 中是否包含除换行、回车与制表符之外的控制字符（ASCII < 32）。
func hasControl(s []byte) bool {
	for _, r := range string(s) {
		if r < 32 && r != '\n' && r != '\r' && r != '\t' {
			return true
		}
	}
	return false
}

// Decode 返回配置文件的明文内容及其存储编码格式。仅当候选解密结果为干净的 UTF-8 文本
// 且重新加密后与原输入完全一致时，才视为解码成功。
func (c *Codec) Decode(data []byte) ([]byte, string, error) {
	if utf8.Valid(data) {
		text := strings.TrimLeftFunc(string(data), unicode.IsSpace)
		if (strings.HasPrefix(text, "[") || strings.HasPrefix(text, "#")) && !hasControl(data) {
			return data, KindPlaintext, nil
		}
	}
	for _, kind := range []string{KindWrapped, KindLegacy} {
		plain, err := c.crypt(data, true, kind == KindLegacy)
		if err != nil || !utf8.Valid(plain) || hasControl(plain) {
			continue
		}
		again, err := c.Encrypt(plain, kind)
		if err != nil || !bytes.Equal(again, data) {
			continue
		}
		return plain, kind, nil
	}
	return nil, "", codecErr("no checked codec round-trip succeeded")
}
