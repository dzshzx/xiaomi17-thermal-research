// Package thermalcfg reads and rewrites mi_thermald scene profiles offline:
// the codec rebuilt from the pinned vendor ELF, the schema-checked removal of
// dedicated GPU monitors, wired-charge throttles and dynamic_ttj monitors,
// and the commands that write candidate directories. Nothing here executes
// the vendor ELF, mounts, installs, reloads mi_thermald or writes a device
// node; derived key material is never printed or written.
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
	"unicode/utf8"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// CodecPin is the SHA-256 of the only mi_thermald ELF the table offsets below
// were checked against. When the ELF changes, re-audit the codec and offsets
// on the new ELF before updating it; never bump the pin alone
// (docs/safety-audit.md item 10).
const CodecPin = "adb34daeffe08d621173460796281420fa31c2d8489360294f21a3322b1e88a9"

// Codec kinds.
const (
	KindWrapped   = "wrapped-aes-cbc"
	KindLegacy    = "legacy-aes-cbc"
	KindPlaintext = "plaintext"
)

var legacyKey = []byte("thermalopenssl.h")

// CodecError is a codec identity, format or round-trip failure.
type CodecError struct{ Msg string }

func (e *CodecError) Error() string { return e.Msg }

func codecErr(format string, a ...any) error { return &CodecError{Msg: fmt.Sprintf(format, a...)} }

// Codec is the offline codec of the pinned mi_thermald.
type Codec struct {
	ELFSHA256   string
	permutation [16]int
	rounds      [9][2][]uint32
	final       []byte
	material    []byte
}

// NewCodec reads the ELF at path as data and rebuilds the profile key.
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
	// Exact constants from instructions at ELF virtual address 0xc4c98 and inverse-row helper.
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

// crypt is AES-128-CBC with the key also as IV and PKCS#7 padding, the
// arguments mi_thermald passes to OpenSSL.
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

// Decrypt decrypts data with the derived profile key.
func (c *Codec) Decrypt(data []byte) ([]byte, error) { return c.crypt(data, true, false) }

// Encrypt encodes data as kind (wrapped, legacy or plaintext).
func (c *Codec) Encrypt(data []byte, kind string) ([]byte, error) {
	switch kind {
	case KindPlaintext:
		return data, nil
	case KindWrapped, KindLegacy:
		return c.crypt(data, false, kind == KindLegacy)
	}
	return nil, codecErr("unsupported encode kind")
}

// hasControl reports a character below space other than newline, return and tab.
func hasControl(s []byte) bool {
	for _, r := range string(s) {
		if r < 32 && r != '\n' && r != '\r' && r != '\t' {
			return true
		}
	}
	return false
}

// Decode returns the plaintext of a profile and the kind it was stored as. A
// candidate decryption counts only when it is clean UTF-8 text and encrypts
// back to exactly the input.
func (c *Codec) Decode(data []byte) ([]byte, string, error) {
	if utf8.Valid(data) {
		text := strings.TrimLeftFunc(string(data), pycompat.IsSpace)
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
