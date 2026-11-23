// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package netex

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
)

// ErrNoPublicationDelivery is returned by Parse when the input has no
// PublicationDelivery element.
var ErrNoPublicationDelivery = errors.New("netex: no PublicationDelivery element")

// ParseOption configures Parse.
type ParseOption func(*Decoder)

// WithTypes restricts Parse to the entity types accepted by fn. Other entities
// are never emitted, and subtrees holding only such entities are skipped
// without being parsed.
func WithTypes(accepts func(entityType string) bool) ParseOption {
	return func(d *Decoder) { d.accepts = accepts }
}

// WithAllFields makes entity parsers keep, in Entity.Fields, every simple leaf
// child element they have no explicit field for. See CaptureChild for the key
// rules. It is off by default because it grows Fields, which matters for
// high-volume entities such as TimetabledPassingTime; with it off, output is
// exactly what the parsers always produced.
func WithAllFields() ParseOption {
	return func(d *Decoder) { d.allFields = true }
}

// Parse reads a NeTEx XML from r, using the given profile to drive parsing and
// emitting entities.
//
// Frames are taken from PublicationDelivery > dataObjects, which may hold any
// number of frames in sequence: CompositeFrames, whose nested frames sit in
// frames and may be composites themselves, and plain frames such as a
// ServiceFrame or SiteFrame without a composite. Every frame, composite or
// not, is first reported as a "Frame" entity (see FrameFields), then handed to
// the profile's frame parser by element name. Frames the profile does not know
// are skipped without being parsed.
func Parse(r io.Reader, prof Profile, emit EntityHandler, opts ...ParseOption) error {
	decoder := NewDecoder(r)
	for _, opt := range opts {
		opt(decoder)
	}
	if decoder.accepts != nil {
		all := emit
		emit = func(e Entity) {
			if decoder.accepts(e.Type) {
				all(e)
			}
		}
	}
	p := &parser{
		decoder:       decoder,
		frameParsers:  prof.FrameParsers(),
		entityParsers: prof.EntityParsers(),
		emit:          emit,
	}
	return p.document()
}

type parser struct {
	decoder       *Decoder
	frameParsers  map[string]FrameParserFunc
	entityParsers map[string]EntityParserFunc
	emit          EntityHandler
}

// document finds PublicationDelivery, skipping anything before it.
func (p *parser) document() error {
	for {
		tok, err := p.decoder.Token()
		if err == io.EOF {
			return ErrNoPublicationDelivery
		}
		if err != nil {
			return fmt.Errorf("looking for PublicationDelivery: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if start.Name.Local != "PublicationDelivery" {
			if err := p.decoder.Skip(); err != nil {
				return fmt.Errorf("skip %s: %w", start.Name.Local, err)
			}
			continue
		}
		return p.children("PublicationDelivery", func(child xml.StartElement) error {
			if child.Name.Local == "dataObjects" {
				return p.frames("")
			}
			return p.decoder.Skip()
		})
	}
}

// children calls visit for each child element of the element just opened,
// until its end tag.
func (p *parser) children(name string, visit func(xml.StartElement) error) error {
	for {
		tok, err := p.decoder.Token()
		if err != nil {
			return fmt.Errorf("reading %s: %w", name, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if err := visit(t); err != nil {
				return err
			}
		case xml.EndElement:
			return nil
		}
	}
}

// frames parses the frames of a dataObjects or frames element.
func (p *parser) frames(parentID string) error {
	return p.children("frames", func(frame xml.StartElement) error {
		return p.frame(frame, parentID)
	})
}

func (p *parser) frame(start xml.StartElement, parentID string) error {
	name := start.Name.Local
	id, headerRead, err := p.reportFrame(start, parentID)
	if err != nil {
		return fmt.Errorf("frame %s: %w", name, err)
	}
	if name == "CompositeFrame" {
		return p.children(name, func(child xml.StartElement) error {
			if child.Name.Local == "frames" {
				return p.frames(id)
			}
			return p.decoder.Skip()
		})
	}
	fp, ok := p.frameParsers[name]
	if !ok {
		return p.skipFrame(name, headerRead)
	}
	if err := fp(p.decoder, start, p.entityParsers, p.emit); err != nil {
		return fmt.Errorf("frame %s: %w", name, err)
	}
	return nil
}

// skipFrame skips a frame, or what is left of it once its header was read.
func (p *parser) skipFrame(name string, headerRead bool) error {
	if !headerRead {
		return p.decoder.Skip()
	}
	err := p.children(name, func(xml.StartElement) error { return p.decoder.Skip() })
	if err != nil {
		return fmt.Errorf("skip frame %s: %w", name, err)
	}
	return nil
}
