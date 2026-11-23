// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package netex

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Entity.Fields keys under which a parser stores a gml:LineString. The values
// are the raw document text: nothing is reprojected or reordered.
const (
	FieldGeometrySRSName      = "geometry_srs_name"      // srsName of the LineString
	FieldGeometrySRSDimension = "geometry_srs_dimension" // srsDimension of posList, else of the LineString
	FieldGeometryAxisLabels   = "geometry_axis_labels"   // axisLabels (or axisLabel), e.g. "lon lat"
	FieldGeometryPosList      = "geometry_pos_list"      // posList text, or the gml:pos texts joined by a space
)

// ErrNoGeometry is returned by Entity.LineString when the entity carries no
// LineString.
var ErrNoGeometry = errors.New("netex: entity has no geometry")

// ErrUnsupportedCRS is returned when the axis order of a LineString cannot be
// determined, because its CRS is neither WGS84 nor labelled with axes.
var ErrUnsupportedCRS = errors.New("netex: unsupported CRS")

// AxisOrder is the order of the horizontal coordinates in a position.
type AxisOrder int

const (
	AxisOrderLonLat AxisOrder = iota + 1 // x = longitude, y = latitude
	AxisOrderLatLon                      // x = latitude, y = longitude
)

// LineString is a gml:LineString exactly as it appears in the document.
type LineString struct {
	SRSName      string    // srsName attribute, empty when absent
	SRSDimension int       // coordinates per position; 2 when absent
	AxisLabels   []string  // axisLabels (or axisLabel) split on whitespace, nil when absent
	Coords       []float64 // flattened posList: SRSDimension values per position
}

// LineString decodes the geometry parsers store on an entity such as a
// ServiceLink. It returns ErrNoGeometry when there is none.
func (e Entity) LineString() (LineString, error) {
	posList, ok := e.Fields[FieldGeometryPosList]
	if !ok {
		return LineString{}, ErrNoGeometry
	}
	g := LineString{
		SRSName:    e.Fields[FieldGeometrySRSName],
		AxisLabels: strings.Fields(e.Fields[FieldGeometryAxisLabels]),
	}
	g.SRSDimension = 2
	if s := e.Fields[FieldGeometrySRSDimension]; s != "" {
		dim, err := strconv.Atoi(s)
		if err != nil || dim < 2 {
			return LineString{}, fmt.Errorf("netex: invalid srsDimension %q", s)
		}
		g.SRSDimension = dim
	}
	words := strings.Fields(posList)
	if len(words)%g.SRSDimension != 0 {
		return LineString{}, fmt.Errorf("netex: posList has %d values, not a multiple of srsDimension %d", len(words), g.SRSDimension)
	}
	g.Coords = make([]float64, len(words))
	for i, w := range words {
		v, err := strconv.ParseFloat(w, 64)
		if err != nil {
			return LineString{}, fmt.Errorf("netex: invalid posList value %q", w)
		}
		g.Coords[i] = v
	}
	return g, nil
}

// Positions returns the points as written in the document, SRSDimension values
// each, in the document's axis order.
func (g LineString) Positions() [][]float64 {
	n := len(g.Coords) / g.SRSDimension
	out := make([][]float64, n)
	for i := range out {
		out[i] = g.Coords[i*g.SRSDimension : (i+1)*g.SRSDimension : (i+1)*g.SRSDimension]
	}
	return out
}

// AxisOrder reports the order of the first two coordinates of a WGS84 line.
//
// srsName must be empty, "EPSG:4326", CRS84 or an EPSG 4326 URN or URL, else
// the result is ErrUnsupportedCRS. Axis labels decide the order when present
// (lon, long, longitude, x, e, easting versus lat, latitude, y, n, northing).
// Otherwise an empty name, "EPSG:4326" and CRS84 are longitude/latitude, as
// NeTEx producers write them, and the URN and URL forms of EPSG 4326 follow
// the EPSG definition and are latitude/longitude.
func (g LineString) AxisOrder() (AxisOrder, error) {
	name := strings.ToLower(strings.TrimSpace(g.SRSName))
	byName := AxisOrderLonLat
	switch {
	case name == "", name == "epsg:4326", name == "ogc:crs84", strings.HasSuffix(name, "crs84"):
	case isEPSG4326Reference(name):
		byName = AxisOrderLatLon
	default:
		return 0, fmt.Errorf("%w: %q", ErrUnsupportedCRS, g.SRSName)
	}
	if len(g.AxisLabels) >= 2 {
		first, second := axisKind(g.AxisLabels[0]), axisKind(g.AxisLabels[1])
		switch {
		case first == 'x' && second == 'y':
			return AxisOrderLonLat, nil
		case first == 'y' && second == 'x':
			return AxisOrderLatLon, nil
		}
	}
	return byName, nil
}

// LonLat returns the line as [longitude, latitude] pairs. Extra dimensions are
// dropped and nothing is reprojected; see AxisOrder for the supported CRS.
func (g LineString) LonLat() ([][2]float64, error) {
	order, err := g.AxisOrder()
	if err != nil {
		return nil, err
	}
	n := len(g.Coords) / g.SRSDimension
	out := make([][2]float64, n)
	for i := range out {
		a, b := g.Coords[i*g.SRSDimension], g.Coords[i*g.SRSDimension+1]
		if order == AxisOrderLatLon {
			a, b = b, a
		}
		out[i] = [2]float64{a, b}
	}
	return out, nil
}

// axisKind classifies an axis label as 'x' (east or longitude), 'y' (north or
// latitude) or 0.
func axisKind(label string) byte {
	switch strings.ToLower(label) {
	case "lon", "long", "longitude", "x", "e", "easting":
		return 'x'
	case "lat", "latitude", "y", "n", "northing":
		return 'y'
	}
	return 0
}

// isEPSG4326Reference matches urn:ogc:def:crs:EPSG:<version>:4326 and
// http://www.opengis.net/def/crs/EPSG/0/4326, lower-cased.
func isEPSG4326Reference(name string) bool {
	if !strings.HasSuffix(name, "4326") || !strings.Contains(name, "epsg") {
		return false
	}
	return strings.HasPrefix(name, "urn:ogc:def:crs:epsg:") ||
		strings.HasPrefix(name, "urn:x-ogc:def:crs:epsg:") ||
		strings.Contains(name, "/def/crs/epsg/")
}
