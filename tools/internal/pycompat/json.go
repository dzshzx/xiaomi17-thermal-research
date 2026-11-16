// Package pycompat holds the value rules the research tools share with their
// archived outputs: JSON written the way Python's json.dumps writes it (key
// order, separators, float repr, escaping), and Python's rules for parsing
// numbers, rounding, splitting lines and fields, and exact means.
package pycompat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strconv"
	"strings"
)

// Obj is a JSON object that keeps insertion order, like a Python dict.
// Setting a key that exists keeps its position.
type Obj struct {
	keys []string
	vals map[string]any
}

// NewObj returns an empty object; kv lists keys and values in turn.
func NewObj(kv ...any) *Obj {
	o := &Obj{vals: map[string]any{}}
	for i := 0; i+1 < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// Set stores v under k.
func (o *Obj) Set(k string, v any) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

// Get returns the value under k.
func (o *Obj) Get(k string) (any, bool) {
	v, ok := o.vals[k]
	return v, ok
}

// Keys returns the keys in insertion order.
func (o *Obj) Keys() []string { return o.keys }

// Len is the number of keys.
func (o *Obj) Len() int { return len(o.keys) }

// Dumps encodes v like json.dumps(v, indent=indent, ensure_ascii=ascii); indent
// below 0 means no indent (separators ", " and ": ").
func Dumps(v any, indent int, ascii bool) string {
	e := encoder{indent: indent, ascii: ascii}
	e.value(v, 0)
	return e.b.String()
}

type encoder struct {
	b      bytes.Buffer
	indent int
	ascii  bool
}

func (e *encoder) newline(depth int) {
	if e.indent >= 0 {
		e.b.WriteByte('\n')
		e.b.WriteString(strings.Repeat(" ", e.indent*depth))
	}
}

func (e *encoder) sep() {
	if e.indent >= 0 {
		e.b.WriteByte(',')
	} else {
		e.b.WriteString(", ")
	}
}

func (e *encoder) value(v any, depth int) {
	switch x := v.(type) {
	case nil:
		e.b.WriteString("null")
	case bool:
		e.b.WriteString(strconv.FormatBool(x))
	case string:
		e.b.WriteString(QuoteString(x, e.ascii))
	case float64:
		e.b.WriteString(jsonFloat(x))
	case json.Number:
		e.b.WriteString(numberLiteral(x))
	case *big.Int:
		e.b.WriteString(x.String())
	case *Obj:
		e.object(x, depth)
	default:
		e.reflectValue(v, depth)
	}
}

func (e *encoder) reflectValue(v any, depth int) {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		e.b.WriteString(strconv.FormatInt(rv.Int(), 10))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		e.b.WriteString(strconv.FormatUint(rv.Uint(), 10))
	case reflect.Float32, reflect.Float64:
		e.b.WriteString(jsonFloat(rv.Float()))
	case reflect.String:
		e.b.WriteString(QuoteString(rv.String(), e.ascii))
	case reflect.Bool:
		e.b.WriteString(strconv.FormatBool(rv.Bool()))
	case reflect.Pointer:
		if rv.IsNil() {
			e.b.WriteString("null")
			return
		}
		e.value(rv.Elem().Interface(), depth)
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			e.b.WriteString("[]")
			return
		}
		e.array(rv, depth)
	default:
		panic(fmt.Sprintf("pycompat: cannot encode %T", v))
	}
}

func (e *encoder) array(rv reflect.Value, depth int) {
	if rv.Len() == 0 {
		e.b.WriteString("[]")
		return
	}
	e.b.WriteByte('[')
	for i := range rv.Len() {
		if i > 0 {
			e.sep()
		}
		e.newline(depth + 1)
		e.value(rv.Index(i).Interface(), depth+1)
	}
	e.newline(depth)
	e.b.WriteByte(']')
}

func (e *encoder) object(o *Obj, depth int) {
	if o == nil {
		e.b.WriteString("null")
		return
	}
	if o.Len() == 0 {
		e.b.WriteString("{}")
		return
	}
	e.b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			e.sep()
		}
		e.newline(depth + 1)
		e.b.WriteString(QuoteString(k, e.ascii))
		e.b.WriteString(": ")
		e.value(o.vals[k], depth+1)
	}
	e.newline(depth)
	e.b.WriteByte('}')
}

// QuoteString quotes s like Python's json module; ascii also escapes every
// character outside space..~ as \uXXXX (surrogate pairs above the BMP).
func QuoteString(s string, ascii bool) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			writeRune(&b, r, ascii)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func writeRune(b *strings.Builder, r rune, ascii bool) {
	switch {
	case r < 0x20 || (ascii && r > 0x7e && r <= 0xffff):
		fmt.Fprintf(b, `\u%04x`, r)
	case ascii && r > 0xffff:
		r -= 0x10000
		fmt.Fprintf(b, `\u%04x\u%04x`, 0xd800|(r>>10), 0xdc00|(r&0x3ff))
	default:
		b.WriteRune(r)
	}
}

func jsonFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	return FloatRepr(f)
}

// numberLiteral writes a JSON number the way Python's json.loads then
// json.dumps would: integer literals as integers, the rest as float repr.
func numberLiteral(n json.Number) string {
	s := string(n)
	if !strings.ContainsAny(s, ".eE") {
		if i, ok := new(big.Int).SetString(s, 10); ok {
			return i.String()
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !isRange(err) {
		return s
	}
	return jsonFloat(f)
}

// Decode parses JSON keeping object key order (*Obj) and number literals
// (json.Number), as Python's json.loads keeps them for a later dumps.
func Decode(data []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	v, err := decodeValue(d)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err == nil {
		return nil, fmt.Errorf("extra data after JSON value")
	}
	return v, nil
}

func decodeValue(d *json.Decoder) (any, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		o := NewObj()
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			v, err := decodeValue(d)
			if err != nil {
				return nil, err
			}
			o.Set(k.(string), v)
		}
		_, err := d.Token()
		return o, err
	case json.Delim('['):
		out := []any{}
		for d.More() {
			v, err := decodeValue(d)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		_, err := d.Token()
		return out, err
	}
	return t, nil
}

// Str is Python's str() of a value decoded by Decode (None, True and False
// spelled as Python spells them; containers fall back to their JSON form).
func Str(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		return x
	case json.Number:
		return numberLiteral(x)
	case float64:
		return FloatRepr(x)
	}
	return Dumps(v, -1, false)
}

// IsFalsyJSON reports a decoded value Python treats as equal to False or
// None: null, false, and numeric zero.
func IsFalsyJSON(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case json.Number:
		f, err := x.Float64()
		return err == nil && f == 0
	}
	return false
}
