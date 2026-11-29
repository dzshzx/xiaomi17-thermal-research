package perfaudit

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// element 表示 XML 元素树：包含第一个子元素前的文本、元素后的尾随文本以及按文档顺序排列的属性。
// 注释节点同样使用 element 表示，其中 comment 为 true 且内容存放在 Text 中。
type element struct {
	Tag      string
	Attrs    []xml.Attr
	Text     string
	Tail     string
	Children []*element
	comment  bool
}

// Get 返回指定属性值及其是否存在。
func (e *element) Get(name string) (string, bool) {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

// GetOr 返回指定属性值，属性不存在时返回 def。
func (e *element) GetOr(name, def string) string {
	if v, ok := e.Get(name); ok {
		return v
	}
	return def
}

// Set 替换已有属性值或追加新属性。
func (e *element) Set(name, value string) {
	for i := range e.Attrs {
		if e.Attrs[i].Name.Local == name {
			e.Attrs[i].Value = value
			return
		}
	}
	e.Attrs = append(e.Attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
}

// attrs 按局部名称返回属性映射；若存在同名重复属性，后者覆盖前者。
func attrs(e *element) map[string]string {
	m := map[string]string{}
	for _, a := range e.Attrs {
		m[a.Name.Local] = a.Value
	}
	return m
}

// Find 返回第一个匹配指定标签的直接子元素。
func (e *element) Find(tag string) *element {
	for _, c := range e.Children {
		if !c.comment && c.Tag == tag {
			return c
		}
	}
	return nil
}

// FindAll 返回所有匹配指定标签的直接子元素。
func (e *element) FindAll(tag string) []*element {
	var out []*element
	for _, c := range e.Children {
		if !c.comment && c.Tag == tag {
			out = append(out, c)
		}
	}
	return out
}

// Iter 按文档顺序返回当前元素及其所有匹配标签的后代元素；tag 为空时返回全部元素（不含注释）。
func (e *element) Iter(tag string) []*element {
	var out []*element
	var walk func(*element)
	walk = func(x *element) {
		if !x.comment && (tag == "" || x.Tag == tag) {
			out = append(out, x)
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(e)
	return out
}

var errNamespace = errors.New("unsupported XML namespace")

// parseXML 将文档解析为根元素。若 comments 为 true，则保留根元素内部的注释；
// 根元素外部的处理指令与注释一律丢弃。拒绝含命名空间的名称。
func parseXML(blob []byte, comments bool) (*element, error) {
	d := xml.NewDecoder(bytes.NewReader(normalizeAttrWhitespace(blob)))
	var root *element
	var stack []*element
	appendText := func(s string) {
		if len(stack) == 0 {
			return
		}
		top := stack[len(stack)-1]
		if n := len(top.Children); n > 0 {
			top.Children[n-1].Tail += s
		} else {
			top.Text += s
		}
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			el, err := newElement(t)
			if err != nil {
				return nil, err
			}
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.Children = append(top.Children, el)
			} else if root == nil {
				root = el
			}
			stack = append(stack, el)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			appendText(string(t))
		case xml.Comment:
			if comments && len(stack) > 0 {
				top := stack[len(stack)-1]
				top.Children = append(top.Children, &element{Text: string(t), comment: true})
			}
		}
	}
	if root == nil {
		return nil, errors.New("no element found")
	}
	return root, nil
}

func newElement(t xml.StartElement) (*element, error) {
	if t.Name.Space != "" {
		return nil, errNamespace
	}
	el := &element{Tag: t.Name.Local}
	for _, a := range t.Attr {
		if a.Name.Space != "" || a.Name.Local == "xmlns" {
			return nil, errNamespace
		}
		el.Attrs = append(el.Attrs, a)
	}
	return el, nil
}

var (
	cdataEscaper  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	attribEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;",
		"\r", "&#13;", "\n", "&#10;", "\t", "&#09;")
)

// serialize 在单引号 XML 声明之后写出 root：属性按文档顺序输出并对 `&`、`<`、`>`、`"`、
// CR、LF 和制表符进行转义；正文与尾随文本仅转义 `&`、`<` 和 `>`；注释保持原样；
// 无正文与子元素的空元素输出为 `<Tag />`。
func serialize(root *element) []byte {
	var b bytes.Buffer
	b.WriteString("<?xml version='1.0' encoding='utf-8'?>\n")
	writeElement(&b, root)
	return b.Bytes()
}

func writeElement(b *bytes.Buffer, e *element) {
	if e.comment {
		fmt.Fprintf(b, "<!--%s-->", e.Text)
	} else {
		b.WriteString("<" + e.Tag)
		for _, a := range e.Attrs {
			b.WriteString(" " + a.Name.Local + `="` + attribEscaper.Replace(a.Value) + `"`)
		}
		if e.Text != "" || len(e.Children) > 0 {
			b.WriteString(">" + cdataEscaper.Replace(e.Text))
			for _, c := range e.Children {
				writeElement(b, c)
			}
			b.WriteString("</" + e.Tag + ">")
		} else {
			b.WriteString(" />")
		}
	}
	b.WriteString(cdataEscaper.Replace(e.Tail))
}

// normalizeAttrWhitespace 将属性值中的字面制表符、换行符、回车符或 CRLF 转换为单个空格，
// 即 expat 执行而标准库 encoding/xml 未执行的 XML 1.0 (3.3.3) 属性值空白规范化；
// 形如 `&#10;` 的字符引用保留给解码器处理。
func normalizeAttrWhitespace(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		if skip := markupEnd(b, i); skip > i {
			out = append(out, b[i:skip]...)
			i = skip
			continue
		}
		if b[i] != '<' {
			out = append(out, b[i])
			i++
			continue
		}
		i = copyTag(b, i, &out)
	}
	return out
}

// markupEnd 返回从 i 开始的注释、CDATA 节、处理指令或声明的结束位置；若此处并非此类标记则返回 i。
func markupEnd(b []byte, i int) int {
	for _, m := range [][2]string{{"<!--", "-->"}, {"<![CDATA[", "]]>"}, {"<?", "?>"}, {"<!", ">"}} {
		if bytes.HasPrefix(b[i:], []byte(m[0])) {
			if end := bytes.Index(b[i+len(m[0]):], []byte(m[1])); end >= 0 {
				return i + len(m[0]) + end + len(m[1])
			}
			return len(b)
		}
	}
	return i
}

// copyTag 复制从 `b[i]`（`'<'`）开始的标签并返回其后的索引位置。
func copyTag(b []byte, i int, out *[]byte) int {
	var q byte
	for ; i < len(b); i++ {
		c := b[i]
		switch {
		case q == 0 && c == '>':
			*out = append(*out, c)
			return i + 1
		case q == 0 && (c == '"' || c == '\''):
			q = c
		case q != 0 && c == q:
			q = 0
		case q != 0 && c == '\r' && i+1 < len(b) && b[i+1] == '\n':
			i++
			c = ' '
		case q != 0 && (c == '\t' || c == '\n' || c == '\r'):
			c = ' '
		}
		*out = append(*out, c)
	}
	return i
}
