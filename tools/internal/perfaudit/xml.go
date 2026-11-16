package perfaudit

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// element is an XML element tree: text before the first child, tail after
// the element, attributes in document order. A comment is an element with
// comment set and its text in Text.
type element struct {
	Tag      string
	Attrs    []xml.Attr
	Text     string
	Tail     string
	Children []*element
	comment  bool
}

// Get returns an attribute value and whether it is present.
func (e *element) Get(name string) (string, bool) {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

// GetOr returns an attribute value or def.
func (e *element) GetOr(name, def string) string {
	if v, ok := e.Get(name); ok {
		return v
	}
	return def
}

// Set replaces an attribute value or appends the attribute.
func (e *element) Set(name, value string) {
	for i := range e.Attrs {
		if e.Attrs[i].Name.Local == name {
			e.Attrs[i].Value = value
			return
		}
	}
	e.Attrs = append(e.Attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
}

// attrs returns the attributes by local name; a later duplicate wins.
func attrs(e *element) map[string]string {
	m := map[string]string{}
	for _, a := range e.Attrs {
		m[a.Name.Local] = a.Value
	}
	return m
}

// Find returns the first direct child with the tag.
func (e *element) Find(tag string) *element {
	for _, c := range e.Children {
		if !c.comment && c.Tag == tag {
			return c
		}
	}
	return nil
}

// FindAll returns the direct children with the tag.
func (e *element) FindAll(tag string) []*element {
	var out []*element
	for _, c := range e.Children {
		if !c.comment && c.Tag == tag {
			out = append(out, c)
		}
	}
	return out
}

// Iter returns the element and its descendants with the tag in document
// order; an empty tag means every element (comments excluded).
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

// parseXML parses a document into its root element. Comments inside the root
// are kept when comments is set; processing instructions and comments
// outside the root are dropped. Namespaced names are refused.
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

// serialize writes root after an XML declaration with single quotes:
// attributes in document order with &, <, >, ", CR, LF and tab escaped,
// text and tails with &, < and > escaped, comments as they were, and an
// element without text or children as <Tag />.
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

// normalizeAttrWhitespace turns each literal tab, newline, carriage return or
// CR LF inside an attribute value into one space, the attribute-value
// normalization of XML 1.0 (3.3.3) that expat applies and encoding/xml does
// not. Character references such as &#10; are left for the decoder.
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

// markupEnd returns the end of a comment, CDATA section, processing
// instruction or declaration starting at i, or i when none starts there.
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

// copyTag copies the tag starting at b[i] ('<') and returns the index after it.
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
