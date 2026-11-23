// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package netex

import (
	"errors"
	"reflect"
	"testing"
)

func TestEntityLineStringInvalid(t *testing.T) {
	tests := []struct {
		name   string
		fields map[string]string
	}{
		{"odd value count", map[string]string{FieldGeometryPosList: "1 2 3"}},
		{"not a multiple of the dimension", map[string]string{FieldGeometryPosList: "1 2 3 4", FieldGeometrySRSDimension: "3"}},
		{"bad number", map[string]string{FieldGeometryPosList: "1 x"}},
		{"bad dimension", map[string]string{FieldGeometryPosList: "1 2", FieldGeometrySRSDimension: "two"}},
		{"dimension below two", map[string]string{FieldGeometryPosList: "1 2", FieldGeometrySRSDimension: "1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Entity{Type: "ServiceLink", Fields: tt.fields}.LineString()
			if err == nil || errors.Is(err, ErrNoGeometry) {
				t.Fatalf("err = %v, want a decoding error", err)
			}
		})
	}
}

func TestLineStringPositions(t *testing.T) {
	g, err := Entity{Fields: map[string]string{
		FieldGeometryPosList:      "1 2 3\n4 5 6",
		FieldGeometrySRSDimension: "3",
	}}.LineString()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]float64{{1, 2, 3}, {4, 5, 6}}
	if got := g.Positions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Positions = %v, want %v", got, want)
	}
}

func TestLineStringAxisOrder(t *testing.T) {
	tests := []struct {
		srs    string
		labels []string
		want   AxisOrder
		err    error
	}{
		{"", nil, AxisOrderLonLat, nil},
		{"EPSG:4326", nil, AxisOrderLonLat, nil},
		{"CRS84", nil, AxisOrderLonLat, nil},
		{"http://www.opengis.net/def/crs/OGC/1.3/CRS84", nil, AxisOrderLonLat, nil},
		{"urn:ogc:def:crs:EPSG::4326", nil, AxisOrderLatLon, nil},
		{"urn:ogc:def:crs:EPSG:6.6:4326", nil, AxisOrderLatLon, nil},
		{"http://www.opengis.net/def/crs/EPSG/0/4326", nil, AxisOrderLatLon, nil},
		{"urn:ogc:def:crs:EPSG::4326", []string{"Lon", "Lat"}, AxisOrderLonLat, nil},
		{"", []string{"latitude", "longitude"}, AxisOrderLatLon, nil},
		{"", []string{"foo", "bar"}, AxisOrderLonLat, nil},
		{"EPSG:3857", nil, 0, ErrUnsupportedCRS},
		{"urn:ogc:def:crs:EPSG::25832", []string{"x", "y"}, 0, ErrUnsupportedCRS},
	}
	for _, tt := range tests {
		got, err := LineString{SRSName: tt.srs, AxisLabels: tt.labels}.AxisOrder()
		if !errors.Is(err, tt.err) || got != tt.want {
			t.Errorf("AxisOrder(%q, %v) = %v, %v; want %v, %v", tt.srs, tt.labels, got, err, tt.want, tt.err)
		}
	}
}
