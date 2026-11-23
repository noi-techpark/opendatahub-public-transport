// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package netex

import (
	"encoding/xml"
	"strconv"
	"strings"
)

// EntityTypeFrame is the Entity.Type of the frame events Parse emits, one per
// frame, composite or not. Request or exclude it with WithTypes like any other
// type.
//
// A Frame entity carries these Fields; absent values are not set:
//
//	frame_type              element name: CompositeFrame, ServiceFrame, SiteFrame, ...
//	id, version             attributes of the frame
//	parent_id               id of the enclosing CompositeFrame, empty at the top
//	type_of_frame_ref       ref of TypeOfFrameRef
//	valid_between_from/to   FromDate and ToDate of the first ValidBetween, as written
//	condition_count         number of further validity conditions, see below
//	condition_<n>_type      ValidBetween or AvailabilityCondition, n from 0
//	condition_<n>_id        id of an AvailabilityCondition
//	condition_<n>_from/to   FromDate and ToDate of the condition
//	condition_<n>_is_available  IsAvailable of an AvailabilityCondition
//
// Conditions are the children of validityConditions plus every ValidBetween of
// the frame after the first. The Frame is emitted before the frame's content.
const EntityTypeFrame = "Frame"

// frameHeaderElements are the elements a frame carries before its content. The
// header is read up to the first element not in this set.
var frameHeaderElements = map[string]bool{
	"ValidBetween":       true,
	"validityConditions": true,
	"ValidityConditions": true,
	"TypeOfFrameRef":     true,
	"Name":               true,
	"Description":        true,
	"codespaces":         true,
	"FrameDefaults":      true,
	"versions":           true,
	"keyList":            true,
	"Extensions":         true,
}

// reportFrame reads the header of the frame just opened and emits its Frame
// entity. The first element after the header is handed back to the decoder, so
// the frame's parser still sees all its content. When Frame is not wanted the
// header is left unread and only the id is returned.
func (p *parser) reportFrame(start xml.StartElement, parentID string) (id string, headerRead bool, err error) {
	id = attr(start, "id")
	if !p.decoder.Wants(EntityTypeFrame) {
		return id, false, nil
	}
	h := frameHeader{decoder: p.decoder, fields: map[string]string{"frame_type": start.Name.Local}}
	setField(h.fields, "id", id)
	setField(h.fields, "version", attr(start, "version"))
	setField(h.fields, "parent_id", parentID)
	if err := h.read(); err != nil {
		return id, true, err
	}
	if len(h.conditions) > 0 {
		h.fields["condition_count"] = strconv.Itoa(len(h.conditions))
	}
	for i, c := range h.conditions {
		prefix := "condition_" + strconv.Itoa(i) + "_"
		setField(h.fields, prefix+"type", c.kind)
		setField(h.fields, prefix+"id", c.id)
		setField(h.fields, prefix+"from", c.from)
		setField(h.fields, prefix+"to", c.to)
		setField(h.fields, prefix+"is_available", c.isAvailable)
	}
	p.emit(Entity{Type: EntityTypeFrame, Fields: h.fields})
	return id, true, nil
}

type frameHeader struct {
	decoder    *Decoder
	fields     map[string]string
	periodSeen bool
	conditions []condition
}

// condition is a validity period: a ValidBetween or an AvailabilityCondition.
type condition struct {
	kind, id, from, to, isAvailable string
}

func (h *frameHeader) read() error {
	for {
		tok, err := h.decoder.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if !frameHeaderElements[t.Name.Local] {
				h.decoder.unread(t)
				return nil
			}
			if err := h.element(t); err != nil {
				return err
			}
		case xml.EndElement:
			h.decoder.unread(t)
			return nil
		}
	}
}

func (h *frameHeader) element(t xml.StartElement) error {
	switch t.Name.Local {
	case "ValidBetween":
		c, err := readCondition(h.decoder, t)
		if err != nil {
			return err
		}
		if h.periodSeen {
			h.conditions = append(h.conditions, c)
			return nil
		}
		h.periodSeen = true
		setField(h.fields, "valid_between_from", c.from)
		setField(h.fields, "valid_between_to", c.to)
		return nil
	case "validityConditions", "ValidityConditions":
		return h.validityConditions()
	case "TypeOfFrameRef":
		setField(h.fields, "type_of_frame_ref", attr(t, "ref"))
	}
	return h.decoder.Skip()
}

// validityConditions reads the children of the validityConditions just opened.
func (h *frameHeader) validityConditions() error {
	for {
		tok, err := h.decoder.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "ValidBetween", "AvailabilityCondition":
				c, err := readCondition(h.decoder, t)
				if err != nil {
					return err
				}
				h.conditions = append(h.conditions, c)
			default:
				if err := h.decoder.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			return nil
		}
	}
}

// readCondition reads a ValidBetween or AvailabilityCondition. A ValidBetween
// nested in an AvailabilityCondition supplies the dates if it has none itself.
func readCondition(d *Decoder, start xml.StartElement) (condition, error) {
	c := condition{kind: start.Name.Local, id: attr(start, "id")}
	for {
		tok, err := d.Token()
		if err != nil {
			return c, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "FromDate":
				c.from, err = elementText(d)
			case "ToDate":
				c.to, err = elementText(d)
			case "IsAvailable":
				c.isAvailable, err = elementText(d)
			case "ValidBetween":
				var nested condition
				if nested, err = readCondition(d, t); err == nil {
					if c.from == "" {
						c.from = nested.from
					}
					if c.to == "" {
						c.to = nested.to
					}
				}
			default:
				err = d.Skip()
			}
			if err != nil {
				return c, err
			}
		case xml.EndElement:
			return c, nil
		}
	}
}

// elementText returns the trimmed text of the element just opened.
func elementText(d *Decoder) (string, error) {
	var b strings.Builder
	for {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.StartElement:
			if err := d.Skip(); err != nil {
				return "", err
			}
		case xml.EndElement:
			return strings.TrimSpace(b.String()), nil
		}
	}
}

func attr(start xml.StartElement, name string) string {
	for _, a := range start.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func setField(fields map[string]string, key, value string) {
	if value != "" {
		fields[key] = value
	}
}
