// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package netex

import (
	"encoding/xml"
	"strconv"
	"strings"
)

// AllFields reports whether WithAllFields was given.
func (d *Decoder) AllFields() bool { return d.allFields }

// CaptureChild consumes the element whose StartElement Token just returned, as
// Skip does, and under WithAllFields first copies its simple leaves into
// fields. Entity parsers call it for every child they have no case for.
//
// Keys, relative to the entity element:
//
//   - The key of a leaf is the snake_case of its element name (PublicCode is
//     public_code, TransportMode is transport_mode). A leaf nested in
//     containers the parser does not handle joins the snake_case names with
//     "." (privateCodes > PrivateCode is private_codes.private_code). Prefixes
//     of namespaces are dropped.
//   - A leaf is an element without child elements. Its value is its trimmed
//     text. Containers contribute only their leaves; their own attributes and
//     text are ignored. Leaves with neither text nor attributes are dropped.
//   - Attributes of a leaf are stored as "<key>@<attr_snake>" (Name lang="it"
//     gives name@lang), except xmlns declarations. A leaf with no text and a
//     ref attribute (OperatorRef ref="x") takes the ref as its value under the
//     plain key, like the explicit parsers do; its other attributes still
//     follow as "<key>@<attr>".
//   - Repeated leaves keep the first under the plain key and number the later
//     ones from 2: "key", "key[2]", "key[3]". A key already in fields, set by
//     an explicit case or by the entity attributes, counts as taken and is
//     never overwritten. "[" cannot occur in a snake_case name, so a numbered
//     key never collides with a real one.
//
// Children of the containers explicit parsers do handle (Centroid, Location,
// ValidBetween, keyList, geometry, refs lists) keep that handling and are not
// captured.
func (d *Decoder) CaptureChild(start xml.StartElement, fields map[string]string) error {
	if !d.allFields {
		return d.Skip()
	}
	type level struct {
		attrs    []xml.Attr
		text     []byte
		hasChild bool
	}
	path := make([]string, 0, 4)
	levels := make([]level, 0, 4)
	push := func(s xml.StartElement) {
		if n := len(levels); n > 0 {
			levels[n-1].hasChild = true
		}
		path = append(path, d.snakeName(s.Name.Local))
		levels = append(levels, level{attrs: s.Attr})
	}
	push(start)
	for len(levels) > 0 {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			push(t)
		case xml.CharData:
			top := &levels[len(levels)-1]
			top.text = append(top.text, t...)
		case xml.EndElement:
			top := levels[len(levels)-1]
			if !top.hasChild {
				d.setLeaf(fields, strings.Join(path, "."), strings.TrimSpace(string(top.text)), top.attrs)
			}
			levels = levels[:len(levels)-1]
			path = path[:len(path)-1]
		}
	}
	return nil
}

func (d *Decoder) setLeaf(fields map[string]string, key, text string, attrs []xml.Attr) {
	attrs = leafAttrs(attrs)
	if text == "" && len(attrs) == 0 {
		return
	}
	key = freeKey(fields, key, attrs, d)
	if text != "" {
		fields[key] = text
	}
	for _, a := range attrs {
		if a.Name.Local == "ref" && text == "" {
			fields[key] = a.Value
			continue
		}
		fields[key+"@"+d.snakeName(a.Name.Local)] = a.Value
	}
}

// leafAttrs drops namespace declarations without modifying attrs.
func leafAttrs(attrs []xml.Attr) []xml.Attr {
	var kept []xml.Attr
	for i, a := range attrs {
		if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" {
			if kept == nil {
				kept = append(make([]xml.Attr, 0, len(attrs)), attrs[:i]...)
			}
			continue
		}
		if kept != nil {
			kept = append(kept, a)
		}
	}
	if kept == nil {
		return attrs
	}
	return kept
}

// freeKey returns key, or key[n] for the first n >= 2 where neither the value
// key nor an attribute key of this leaf is in fields yet.
func freeKey(fields map[string]string, key string, attrs []xml.Attr, d *Decoder) string {
	taken := func(k string) bool {
		if _, ok := fields[k]; ok {
			return true
		}
		for _, a := range attrs {
			if _, ok := fields[k+"@"+d.snakeName(a.Name.Local)]; ok {
				return true
			}
		}
		return false
	}
	if !taken(key) {
		return key
	}
	for n := 2; ; n++ {
		if k := key + "[" + strconv.Itoa(n) + "]"; !taken(k) {
			return k
		}
	}
}

func (d *Decoder) snakeName(name string) string {
	if s, ok := d.snake[name]; ok {
		return s
	}
	if d.snake == nil {
		d.snake = map[string]string{}
	}
	s := SnakeCase(name)
	d.snake[name] = s
	return s
}

// SnakeCase converts a NeTEx element or attribute name to the lower snake_case
// used in field keys: PublicCode to public_code, HasLiftOrRamp to
// has_lift_or_ramp, srsName to srs_name, URLRef to url_ref. A run of capitals
// is one word, ending before a capital that starts a lowercase word. Digits
// stay with the word before them. Other separators ('-', ':', '.') become '_'.
func SnakeCase(name string) string {
	r := []rune(name)
	var b strings.Builder
	b.Grow(len(name) + 4)
	for i, c := range r {
		switch {
		case c >= 'A' && c <= 'Z':
			if i > 0 && needsBreak(r, i) {
				b.WriteByte('_')
			}
			b.WriteRune(c + 'a' - 'A')
		case c == '-' || c == ':' || c == '.' || c == ' ':
			b.WriteByte('_')
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

func needsBreak(r []rune, i int) bool {
	prev := r[i-1]
	if prev == '_' || prev == '-' || prev == ':' || prev == '.' {
		return false
	}
	if !isUpper(prev) {
		return true
	}
	return i+1 < len(r) && !isUpper(r[i+1]) && r[i+1] != '_' && !isDigit(r[i+1])
}

func isUpper(c rune) bool { return c >= 'A' && c <= 'Z' }
func isDigit(c rune) bool { return c >= '0' && c <= '9' }
