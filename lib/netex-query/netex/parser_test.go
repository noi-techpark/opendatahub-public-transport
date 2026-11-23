// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package netex_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/noi-techpark/opendatahub-public-transport/lib/netex-query/netex"
	_ "github.com/noi-techpark/opendatahub-public-transport/lib/netex-query/netex/profile"
)

const pdOpen = `<?xml version="1.0" encoding="utf-8"?>
<PublicationDelivery xmlns="http://www.netex.org.uk/netex" xmlns:gml="http://www.opengis.net/gml/3.2" version="1.10">
  <PublicationTimestamp>2026-11-23T00:47:55+01:00</PublicationTimestamp>
  <dataObjects>`

const pdClose = `</dataObjects></PublicationDelivery>`

const serviceFrame = `
<ServiceFrame id="sf1" version="any">
  <TypeOfFrameRef ref="epip:EU_PI_NETWORK"/>
  <routes><Route id="r1" version="1"><Name>Route 1</Name></Route></routes>
  <serviceLinks>
    <ServiceLink id="sl1" version="any">
      <Distance>403</Distance>
      <gml:LineString gml:id="ls1"><gml:posList>11.1 46.1 11.2 46.2</gml:posList></gml:LineString>
      <FromPointRef ref="a"/><ToPointRef ref="b"/>
    </ServiceLink>
  </serviceLinks>
</ServiceFrame>`

const siteFrame = `
<SiteFrame id="st1" version="any">
  <stopPlaces><StopPlace id="sp1" version="any"><Name>Bolzano</Name>
    <Centroid><Location><Longitude>11.35</Longitude><Latitude>46.49</Latitude></Location></Centroid>
  </StopPlace></stopPlaces>
</SiteFrame>`

func parseDoc(t *testing.T, doc string, opts ...netex.ParseOption) []netex.Entity {
	t.Helper()
	prof, err := netex.GetProfile("epip")
	if err != nil {
		t.Fatal(err)
	}
	var out []netex.Entity
	if err := netex.Parse(strings.NewReader(doc), prof, func(e netex.Entity) { out = append(out, e) }, opts...); err != nil {
		t.Fatalf("parse: %v", err)
	}
	return out
}

func ofType(entities []netex.Entity, typ string) []netex.Entity {
	var out []netex.Entity
	for _, e := range entities {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

func typeCounts(entities []netex.Entity) map[string]int {
	counts := map[string]int{}
	for _, e := range entities {
		counts[e.Type]++
	}
	return counts
}

func TestParseNavigation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want map[string]int
	}{
		{
			name: "composite frame with frames",
			body: `<CompositeFrame id="c1" version="any"><frames>` + serviceFrame + siteFrame + `</frames></CompositeFrame>`,
			want: map[string]int{"Frame": 3, "Route": 1, "ServiceLink": 1, "StopPlace": 1},
		},
		{
			name: "service frame directly under dataObjects",
			body: serviceFrame,
			want: map[string]int{"Frame": 1, "Route": 1, "ServiceLink": 1},
		},
		{
			name: "site frame directly under dataObjects",
			body: siteFrame,
			want: map[string]int{"Frame": 1, "StopPlace": 1},
		},
		{
			name: "several frames in sequence",
			body: serviceFrame + siteFrame + `<CompositeFrame id="c2"><frames>` + siteFrame + `</frames></CompositeFrame>`,
			want: map[string]int{"Frame": 4, "Route": 1, "ServiceLink": 1, "StopPlace": 2},
		},
		{
			name: "several composite frames",
			body: `<CompositeFrame id="c1"><frames>` + serviceFrame + `</frames></CompositeFrame>` +
				`<CompositeFrame id="c2"><frames>` + siteFrame + `</frames></CompositeFrame>`,
			want: map[string]int{"Frame": 4, "Route": 1, "ServiceLink": 1, "StopPlace": 1},
		},
		{
			name: "nested composite frame",
			body: `<CompositeFrame id="c1"><frames><CompositeFrame id="c2"><frames>` + siteFrame +
				`</frames></CompositeFrame></frames></CompositeFrame>`,
			want: map[string]int{"Frame": 3, "StopPlace": 1},
		},
		{
			name: "composite children other than frames are skipped",
			body: `<CompositeFrame id="c1"><codespaces><Codespace id="x"/></codespaces><Extensions><a><frames/></a></Extensions>` +
				`<frames>` + siteFrame + `</frames></CompositeFrame>`,
			want: map[string]int{"Frame": 2, "StopPlace": 1},
		},
		{
			name: "unknown frame is skipped",
			body: `<FooFrame id="f"><routes><Route id="x"/></routes></FooFrame>` + siteFrame,
			want: map[string]int{"Frame": 2, "StopPlace": 1},
		},
		{
			name: "self-closing and empty frames",
			body: `<ServiceFrame id="e1"/><SiteFrame id="e2"></SiteFrame><CompositeFrame id="e3"/>`,
			want: map[string]int{"Frame": 3},
		},
		{
			name: "no frames",
			body: ``,
			want: map[string]int{},
		},
	}
	for _, tt := range tests {
		for _, reader := range []string{"plain", "one byte reads"} {
			t.Run(tt.name+"/"+reader, func(t *testing.T) {
				doc := pdOpen + tt.body + pdClose
				prof, _ := netex.GetProfile("epip")
				var got []netex.Entity
				var r = strings.NewReader(doc)
				var err error
				if reader == "plain" {
					err = netex.Parse(r, prof, func(e netex.Entity) { got = append(got, e) })
				} else {
					err = netex.Parse(iotest.OneByteReader(r), prof, func(e netex.Entity) { got = append(got, e) })
				}
				if err != nil {
					t.Fatalf("parse: %v", err)
				}
				if counts := typeCounts(got); !reflect.DeepEqual(counts, tt.want) {
					t.Fatalf("entity counts = %v, want %v", counts, tt.want)
				}
			})
		}
	}
}

func TestParseErrors(t *testing.T) {
	prof, _ := netex.GetProfile("epip")
	noop := func(netex.Entity) {}

	for name, doc := range map[string]string{
		"empty":          ``,
		"other root":     `<Foo><dataObjects/></Foo>`,
		"only a comment": `<!-- x -->`,
		"siri delivery":  `<Siri><ServiceDelivery/></Siri>`,
	} {
		if err := netex.Parse(strings.NewReader(doc), prof, noop); !errors.Is(err, netex.ErrNoPublicationDelivery) {
			t.Errorf("%s: err = %v, want ErrNoPublicationDelivery", name, err)
		}
	}

	truncated := pdOpen + `<ServiceFrame id="a"><routes><Route id="r"`
	if err := netex.Parse(strings.NewReader(truncated), prof, noop); err == nil {
		t.Error("truncated document: expected an error")
	}
	truncatedSkipped := pdOpen + `<FooFrame id="a"><x>`
	if err := netex.Parse(strings.NewReader(truncatedSkipped), prof, noop); err == nil {
		t.Error("truncated skipped frame: expected an error")
	}
}

func TestParseFrameEvents(t *testing.T) {
	const doc = pdOpen + `
<CompositeFrame id="c1" version="2">
  <ValidBetween><FromDate>2025-12-14T00:00:00</FromDate><ToDate>2026-12-12T23:59:59</ToDate></ValidBetween>
  <TypeOfFrameRef ref="epip:EU_PI_LINE_OFFER"/>
  <codespaces><Codespace id="x"><Xmlns>x</Xmlns></Codespace></codespaces>
  <FrameDefaults><DefaultCodespaceRef ref="x"/></FrameDefaults>
  <frames>
    <ServiceFrame id="sf" version="1">
      <ValidBetween><FromDate>2026-01-01</FromDate></ValidBetween>
      <ValidBetween><FromDate>2026-02-01</FromDate><ToDate>2026-02-28</ToDate></ValidBetween>
      <routes><Route id="r1"/></routes>
    </ServiceFrame>
    <SiteFrame id="st">
      <validityConditions>
        <AvailabilityCondition id="ac1" version="1">
          <FromDate>2026-03-01T00:00:00</FromDate><ToDate>2026-03-31T00:00:00</ToDate><IsAvailable>true</IsAvailable>
        </AvailabilityCondition>
        <ValidBetween><FromDate>2026-04-01</FromDate><ToDate>2026-04-30</ToDate></ValidBetween>
      </validityConditions>
      <stopPlaces><StopPlace id="sp"/></stopPlaces>
    </SiteFrame>
    <ServiceCalendarFrame id="cal"><TypeOfFrameRef ref="epip:EU_PI_CALENDAR"/></ServiceCalendarFrame>
  </frames>
</CompositeFrame>` + pdClose

	got := ofType(parseDoc(t, doc), "Frame")
	want := []map[string]string{
		{
			"frame_type": "CompositeFrame", "id": "c1", "version": "2",
			"type_of_frame_ref":  "epip:EU_PI_LINE_OFFER",
			"valid_between_from": "2025-12-14T00:00:00", "valid_between_to": "2026-12-12T23:59:59",
		},
		{
			"frame_type": "ServiceFrame", "id": "sf", "version": "1", "parent_id": "c1",
			"valid_between_from": "2026-01-01",
			"condition_count":    "1",
			"condition_0_type":   "ValidBetween", "condition_0_from": "2026-02-01", "condition_0_to": "2026-02-28",
		},
		{
			"frame_type": "SiteFrame", "id": "st", "parent_id": "c1",
			"condition_count":  "2",
			"condition_0_type": "AvailabilityCondition", "condition_0_id": "ac1",
			"condition_0_from": "2026-03-01T00:00:00", "condition_0_to": "2026-03-31T00:00:00",
			"condition_0_is_available": "true",
			"condition_1_type":         "ValidBetween", "condition_1_from": "2026-04-01", "condition_1_to": "2026-04-30",
		},
		{
			"frame_type": "ServiceCalendarFrame", "id": "cal", "parent_id": "c1",
			"type_of_frame_ref": "epip:EU_PI_CALENDAR",
		},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d frames, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i].Fields, want[i]) {
			t.Errorf("frame %d:\n got %v\nwant %v", i, got[i].Fields, want[i])
		}
	}
}

func TestParseFrameEmittedBeforeContent(t *testing.T) {
	doc := pdOpen + `<CompositeFrame id="c"><frames>` + siteFrame + `</frames></CompositeFrame>` + pdClose
	var order []string
	prof, _ := netex.GetProfile("epip")
	err := netex.Parse(strings.NewReader(doc), prof, func(e netex.Entity) { order = append(order, e.Type) })
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Frame", "Frame", "StopPlace"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestParseServiceLinkGeometry(t *testing.T) {
	tests := []struct {
		name       string
		lineString string
		wantFields map[string]string
		wantLonLat [][2]float64
		wantErr    error
	}{
		{
			name:       "no srs defaults to lon lat",
			lineString: `<gml:LineString gml:id="a"><gml:posList>11.1 46.1 11.2 46.2</gml:posList></gml:LineString>`,
			wantFields: map[string]string{"geometry_pos_list": "11.1 46.1 11.2 46.2"},
			wantLonLat: [][2]float64{{11.1, 46.1}, {11.2, 46.2}},
		},
		{
			name:       "EPSG 4326 URN is lat lon",
			lineString: `<gml:LineString srsName="urn:ogc:def:crs:EPSG::4326"><gml:posList>46.1 11.1 46.2 11.2</gml:posList></gml:LineString>`,
			wantFields: map[string]string{"geometry_srs_name": "urn:ogc:def:crs:EPSG::4326", "geometry_pos_list": "46.1 11.1 46.2 11.2"},
			wantLonLat: [][2]float64{{11.1, 46.1}, {11.2, 46.2}},
		},
		{
			name:       "short EPSG 4326 is lon lat",
			lineString: `<gml:LineString srsName="EPSG:4326"><gml:posList>11.1 46.1</gml:posList></gml:LineString>`,
			wantFields: map[string]string{"geometry_srs_name": "EPSG:4326", "geometry_pos_list": "11.1 46.1"},
			wantLonLat: [][2]float64{{11.1, 46.1}},
		},
		{
			name:       "CRS84 is lon lat",
			lineString: `<gml:LineString srsName="urn:ogc:def:crs:OGC:1.3:CRS84"><gml:posList>11.1 46.1</gml:posList></gml:LineString>`,
			wantFields: map[string]string{"geometry_srs_name": "urn:ogc:def:crs:OGC:1.3:CRS84", "geometry_pos_list": "11.1 46.1"},
			wantLonLat: [][2]float64{{11.1, 46.1}},
		},
		{
			name:       "axis labels override the srs default",
			lineString: `<gml:LineString srsName="urn:ogc:def:crs:EPSG::4326"><gml:posList axisLabels="lon lat">11.1 46.1</gml:posList></gml:LineString>`,
			wantFields: map[string]string{"geometry_srs_name": "urn:ogc:def:crs:EPSG::4326", "geometry_axis_labels": "lon lat", "geometry_pos_list": "11.1 46.1"},
			wantLonLat: [][2]float64{{11.1, 46.1}},
		},
		{
			name:       "axisLabel on the LineString, lat lon",
			lineString: `<gml:LineString axisLabel="Lat Long"><gml:posList>46.1 11.1</gml:posList></gml:LineString>`,
			wantFields: map[string]string{"geometry_axis_labels": "Lat Long", "geometry_pos_list": "46.1 11.1"},
			wantLonLat: [][2]float64{{11.1, 46.1}},
		},
		{
			name:       "three dimensions drop the third value",
			lineString: `<gml:LineString srsName="CRS84"><gml:posList srsDimension="3">11.1 46.1 250 11.2 46.2 251</gml:posList></gml:LineString>`,
			wantFields: map[string]string{"geometry_srs_name": "CRS84", "geometry_srs_dimension": "3", "geometry_pos_list": "11.1 46.1 250 11.2 46.2 251"},
			wantLonLat: [][2]float64{{11.1, 46.1}, {11.2, 46.2}},
		},
		{
			name:       "gml pos children",
			lineString: `<gml:LineString><gml:pos>11.1 46.1</gml:pos><gml:pos>11.2 46.2</gml:pos></gml:LineString>`,
			wantFields: map[string]string{"geometry_pos_list": "11.1 46.1 11.2 46.2"},
			wantLonLat: [][2]float64{{11.1, 46.1}, {11.2, 46.2}},
		},
		{
			name:       "projected CRS is not converted",
			lineString: `<gml:LineString srsName="EPSG:25832"><gml:posList>680000 5150000</gml:posList></gml:LineString>`,
			wantFields: map[string]string{"geometry_srs_name": "EPSG:25832", "geometry_pos_list": "680000 5150000"},
			wantErr:    netex.ErrUnsupportedCRS,
		},
		{
			name:       "projected CRS with xy labels is still not lon lat",
			lineString: `<gml:LineString srsName="EPSG:25832"><gml:posList axisLabels="x y">680000 5150000</gml:posList></gml:LineString>`,
			wantFields: map[string]string{"geometry_srs_name": "EPSG:25832", "geometry_axis_labels": "x y", "geometry_pos_list": "680000 5150000"},
			wantErr:    netex.ErrUnsupportedCRS,
		},
		{
			name:       "LineString inside projections",
			lineString: `<projections><LinkSequenceProjection id="p"><gml:LineString><gml:posList>11.1 46.1</gml:posList></gml:LineString></LinkSequenceProjection></projections>`,
			wantFields: map[string]string{"geometry_pos_list": "11.1 46.1"},
			wantLonLat: [][2]float64{{11.1, 46.1}},
		},
		{
			name:       "no geometry",
			lineString: ``,
			wantFields: map[string]string{},
			wantErr:    netex.ErrNoGeometry,
		},
		{
			name:       "empty LineString",
			lineString: `<gml:LineString/>`,
			wantFields: map[string]string{},
			wantErr:    netex.ErrNoGeometry,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := pdOpen + `<ServiceFrame id="sf"><serviceLinks><ServiceLink id="sl" version="any"><Distance>5</Distance>` +
				tt.lineString + `<FromPointRef ref="a"/><ToPointRef ref="b"/></ServiceLink></serviceLinks></ServiceFrame>` + pdClose
			links := ofType(parseDoc(t, doc), "ServiceLink")
			if len(links) != 1 {
				t.Fatalf("got %d service links", len(links))
			}
			link := links[0]
			if link.Fields["from_point_ref"] != "a" || link.Fields["to_point_ref"] != "b" || link.Fields["distance"] != "5" {
				t.Errorf("regular fields lost: %v", link.Fields)
			}
			for k := range link.Fields {
				if strings.HasPrefix(k, "geometry_") {
					if tt.wantFields[k] != link.Fields[k] {
						t.Errorf("%s = %q, want %q", k, link.Fields[k], tt.wantFields[k])
					}
				}
			}
			for k, v := range tt.wantFields {
				if link.Fields[k] != v {
					t.Errorf("%s = %q, want %q", k, link.Fields[k], v)
				}
			}

			g, err := link.LineString()
			if tt.wantErr == netex.ErrNoGeometry {
				if !errors.Is(err, netex.ErrNoGeometry) {
					t.Fatalf("LineString err = %v, want ErrNoGeometry", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("LineString: %v", err)
			}
			lonlat, err := g.LonLat()
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("LonLat err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("LonLat: %v", err)
			}
			if !reflect.DeepEqual(lonlat, tt.wantLonLat) {
				t.Errorf("LonLat = %v, want %v", lonlat, tt.wantLonLat)
			}
		})
	}
}

func TestParseParking(t *testing.T) {
	const doc = pdOpen + `
<SiteFrame id="st">
  <parkings>
    <Parking id="p1" version="3">
      <Name lang="it">Parcheggio Stazione</Name>
      <ShortName>PS</ShortName>
      <Centroid><Location><Longitude>11.3589</Longitude><Latitude>46.4981</Latitude></Location></Centroid>
      <ParkingType>parkAndRide</ParkingType>
      <ParkingVehicleTypes>car motorcycle</ParkingVehicleTypes>
      <ParkingLayout>multistorey</ParkingLayout>
      <PrincipalCapacity>180</PrincipalCapacity>
      <TotalCapacity>200</TotalCapacity>
      <entrances><Entrance id="e"/></entrances>
    </Parking>
    <Parking id="p2" version="1">
      <Name>Nested</Name>
      <parkingProperties><ParkingProperties><ParkingVehicleTypes>cycle</ParkingVehicleTypes><TotalCapacity>40</TotalCapacity></ParkingProperties></parkingProperties>
    </Parking>
  </parkings>
  <stopPlaces><StopPlace id="sp"/></stopPlaces>
</SiteFrame>` + pdClose

	parkings := ofType(parseDoc(t, doc), "Parking")
	want := []map[string]string{
		{
			"id": "p1", "version": "3", "name": "Parcheggio Stazione", "name_lang": "it", "short_name": "PS",
			"longitude": "11.3589", "latitude": "46.4981", "parking_type": "parkAndRide",
			"parking_vehicle_types": "car motorcycle", "parking_layout": "multistorey",
			"principal_capacity": "180", "total_capacity": "200",
		},
		{
			"id": "p2", "version": "1", "name": "Nested", "name_lang": "",
			"parking_vehicle_types": "cycle", "total_capacity": "40",
		},
	}
	if len(parkings) != len(want) {
		t.Fatalf("got %d parkings, want %d", len(parkings), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(parkings[i].Fields, want[i]) {
			t.Errorf("parking %d:\n got %v\nwant %v", i, parkings[i].Fields, want[i])
		}
	}
	if n := len(ofType(parseDoc(t, doc), "StopPlace")); n != 1 {
		t.Errorf("StopPlace after parkings: got %d, want 1", n)
	}
}

func TestParseWithTypes(t *testing.T) {
	const body = `<CompositeFrame id="c1"><frames>` + serviceFrame + siteFrame +
		`<SiteFrame id="pk"><parkings><Parking id="p"/></parkings></SiteFrame></frames></CompositeFrame>`
	doc := pdOpen + body + pdClose

	only := func(types ...string) netex.ParseOption {
		return netex.WithTypes(func(t string) bool {
			for _, want := range types {
				if t == want {
					return true
				}
			}
			return false
		})
	}
	tests := []struct {
		name string
		opt  netex.ParseOption
		want map[string]int
	}{
		{"everything", nil, map[string]int{"Frame": 4, "Route": 1, "ServiceLink": 1, "StopPlace": 1, "Parking": 1}},
		{"frames only", only("Frame"), map[string]int{"Frame": 4}},
		{"service links only", only("ServiceLink"), map[string]int{"ServiceLink": 1}},
		{"parkings only", only("Parking"), map[string]int{"Parking": 1}},
		{"links and frames", only("ServiceLink", "Frame"), map[string]int{"Frame": 4, "ServiceLink": 1}},
		{"nothing", only(), map[string]int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts []netex.ParseOption
			if tt.opt != nil {
				opts = append(opts, tt.opt)
			}
			if got := typeCounts(parseDoc(t, doc, opts...)); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("counts = %v, want %v", got, tt.want)
			}
		})
	}
}

// Subtrees of unwanted types are skipped on raw bytes: content that would
// break the tokenizer must not be reached.
func TestParseWithTypesSkipsUnwantedSubtrees(t *testing.T) {
	const doc = pdOpen + `
<ServiceFrame id="sf">
  <serviceLinks>
    <ServiceLink id="bad"><gml:LineString><gml:posList>1 2</gml:posList><bad attr=unquoted/></gml:LineString></ServiceLink>
  </serviceLinks>
</ServiceFrame>
<SiteFrame id="st"><stopPlaces><StopPlace id="sp"/></stopPlaces></SiteFrame>` + pdClose

	got := typeCounts(parseDoc(t, doc, netex.WithTypes(func(t string) bool { return t == "StopPlace" })))
	if want := map[string]int{"StopPlace": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("counts = %v, want %v", got, want)
	}

	prof, _ := netex.GetProfile("epip")
	err := netex.Parse(strings.NewReader(doc), prof, func(netex.Entity) {})
	if err == nil {
		t.Fatal("parsing the malformed link without WithTypes should fail")
	}
}
