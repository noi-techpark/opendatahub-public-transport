// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package netex_test

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/noi-techpark/opendatahub-public-transport/lib/netex-query/netex"
)

func TestSnakeCase(t *testing.T) {
	tests := []struct{ in, want string }{
		{"PublicCode", "public_code"},
		{"TransportMode", "transport_mode"},
		{"HasLiftOrRamp", "has_lift_or_ramp"},
		{"TypeOfLineRef", "type_of_line_ref"},
		{"privateCodes", "private_codes"},
		{"srsName", "srs_name"},
		{"Name", "name"},
		{"id", "id"},
		{"URL", "url"},
		{"URLRef", "url_ref"},
		{"HTTPServer", "http_server"},
		{"Line2Ref", "line2_ref"},
		{"xml-lang", "xml_lang"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := netex.SnakeCase(tt.in); got != tt.want {
			t.Errorf("SnakeCase(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

type dumped map[string][]netex.Entity

func parseFixture(t *testing.T, profile string, opts ...netex.ParseOption) []netex.Entity {
	t.Helper()
	prof, err := netex.GetProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("testdata/all_entities.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []netex.Entity
	if err := netex.Parse(f, prof, func(e netex.Entity) { out = append(out, e) }, opts...); err != nil {
		t.Fatal(err)
	}
	return out
}

func loadV016(t *testing.T) dumped {
	t.Helper()
	raw, err := os.ReadFile("testdata/all_entities.v0.1.6.json")
	if err != nil {
		t.Fatal(err)
	}
	var want dumped
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	return want
}

// The golden file was produced by lib/v0.1.6 on the same fixture, so a match
// proves the default output did not change.
func TestAllFieldsOffMatchesV016(t *testing.T) {
	want := loadV016(t)
	for _, profile := range []string{"epip", "it-l2"} {
		t.Run(profile, func(t *testing.T) {
			got := parseFixture(t, profile)
			if !reflect.DeepEqual(got, want[profile]) {
				t.Fatalf("output differs from v0.1.6\n got %v\nwant %v", got, want[profile])
			}
		})
	}
}

// With the option on, every entity keeps its type and order, and every field
// v0.1.6 produced keeps its value.
func TestAllFieldsOnKeepsHandledFields(t *testing.T) {
	want := loadV016(t)
	for _, profile := range []string{"epip", "it-l2"} {
		t.Run(profile, func(t *testing.T) {
			got := parseFixture(t, profile, netex.WithAllFields())
			if len(got) != len(want[profile]) {
				t.Fatalf("got %d entities, want %d", len(got), len(want[profile]))
			}
			extra := 0
			for i, e := range want[profile] {
				if got[i].Type != e.Type {
					t.Fatalf("entity %d: type %s, want %s", i, got[i].Type, e.Type)
				}
				for k, v := range e.Fields {
					if got[i].Fields[k] != v {
						t.Errorf("%s %s: field %q = %q, want %q", e.Type, e.Fields["id"], k, got[i].Fields[k], v)
					}
				}
				extra += len(got[i].Fields) - len(e.Fields)
			}
			if extra == 0 {
				t.Fatal("the option captured nothing on a fixture full of unhandled leaves")
			}
		})
	}
}

// extraFields returns what WithAllFields adds to the entities of typ.
func extraFields(t *testing.T, doc, typ string) map[string]string {
	t.Helper()
	off := ofType(parseDoc(t, doc), typ)
	on := ofType(parseDoc(t, doc, netex.WithAllFields()), typ)
	if len(off) != 1 || len(on) != 1 {
		t.Fatalf("%s: got %d entities without and %d with the option, want 1 each", typ, len(off), len(on))
	}
	extra := map[string]string{}
	for k, v := range on[0].Fields {
		if old, ok := off[0].Fields[k]; !ok {
			extra[k] = v
		} else if old != v {
			t.Errorf("%s: field %q changed from %q to %q", typ, k, old, v)
		}
	}
	return extra
}

func TestAllFieldsKeys(t *testing.T) {
	tests := []struct {
		name  string
		frame string
		typ   string
		want  map[string]string
	}{
		{
			name: "leaf key is snake_case of the element name",
			frame: `<ServiceFrame id="f"><directions><Direction id="d">
				<DirectionType>outbound</DirectionType><Description>Out</Description>
				<ShortDescription>to the hills</ShortDescription></Direction></directions></ServiceFrame>`,
			typ:  "Direction",
			want: map[string]string{"description": "Out", "short_description": "to the hills"},
		},
		{
			name: "leaves in unhandled containers join with dots",
			frame: `<SiteFrame id="f"><stopPlaces><StopPlace id="s">
				<accessibilityAssessment id="a"><MobilityImpairedAccess>true</MobilityImpairedAccess>
				<limitations><AccessibilityLimitation><WheelchairAccess>false</WheelchairAccess></AccessibilityLimitation></limitations>
				</accessibilityAssessment></StopPlace></stopPlaces></SiteFrame>`,
			typ: "StopPlace",
			want: map[string]string{
				"accessibility_assessment.mobility_impaired_access":                               "true",
				"accessibility_assessment.limitations.accessibility_limitation.wheelchair_access": "false",
			},
		},
		{
			name: "repeated leaves keep the first and number the others from 2",
			frame: `<SiteFrame id="f"><stopPlaces><StopPlace id="s">
				<alternativeNames>
				  <AlternativeName><Name>Bozen</Name></AlternativeName>
				  <AlternativeName><Name>Bolzano</Name></AlternativeName>
				  <AlternativeName><Name>Balsan</Name></AlternativeName>
				</alternativeNames>
				<Weighting>a</Weighting><Weighting>b</Weighting></StopPlace></stopPlaces></SiteFrame>`,
			typ: "StopPlace",
			want: map[string]string{
				"alternative_names.alternative_name.name":    "Bozen",
				"alternative_names.alternative_name.name[2]": "Bolzano",
				"alternative_names.alternative_name.name[3]": "Balsan",
				"weighting":    "a",
				"weighting[2]": "b",
			},
		},
		{
			name: "attributes of a leaf follow as key@attr",
			frame: `<ServiceFrame id="f"><lines><Line id="l"><Name lang="it">Linea</Name>
				<privateCodes><PrivateCode type="a">X</PrivateCode><PrivateCode type="b">Y</PrivateCode></privateCodes>
				<Colour xml:lang="en" fontSize="12">FF0000</Colour></Line></lines></ServiceFrame>`,
			typ: "Line",
			want: map[string]string{
				"private_codes.private_code":         "X",
				"private_codes.private_code@type":    "a",
				"private_codes.private_code[2]":      "Y",
				"private_codes.private_code[2]@type": "b",
				"colour":                             "FF0000",
				"colour@lang":                        "en",
				"colour@font_size":                   "12",
			},
		},
		{
			name: "a ref without text is the value, other attributes follow",
			frame: `<ServiceFrame id="f"><lines><Line id="l">
				<BrandingRef ref="br1" version="3"/><GroupOfLinesRef ref="g1"/><GroupOfLinesRef ref="g2"/>
				</Line></lines></ServiceFrame>`,
			typ: "Line",
			want: map[string]string{
				"branding_ref":          "br1",
				"branding_ref@version":  "3",
				"group_of_lines_ref":    "g1",
				"group_of_lines_ref[2]": "g2",
			},
		},
		{
			name: "a leaf with text and a ref keeps both",
			frame: `<ServiceFrame id="f"><directions><Direction id="d">
				<Label ref="r">text</Label></Direction></directions></ServiceFrame>`,
			typ:  "Direction",
			want: map[string]string{"label": "text", "label@ref": "r"},
		},
		{
			name: "attribute-only leaf without ref",
			frame: `<ServiceFrame id="f"><directions><Direction id="d">
				<Flag state="on"/></Direction></directions></ServiceFrame>`,
			typ:  "Direction",
			want: map[string]string{"flag@state": "on"},
		},
		{
			name: "empty leaves, namespace declarations and container text are dropped",
			frame: `<ServiceFrame id="f"><directions><Direction id="d">
				<Empty/><AlsoEmpty></AlsoEmpty><Blank>   </Blank><Ns xmlns:x="urn:x"/>
				<Box>stray text<Inner>v</Inner>more</Box></Direction></directions></ServiceFrame>`,
			typ:  "Direction",
			want: map[string]string{"box.inner": "v"},
		},
		{
			name: "names with a namespace prefix use the local name",
			frame: `<ServiceFrame id="f"><directions><Direction id="d">
				<gml:pos>1 2</gml:pos></Direction></directions></ServiceFrame>`,
			typ:  "Direction",
			want: map[string]string{"pos": "1 2"},
		},
		{
			name: "text is trimmed and CDATA kept",
			frame: `<ServiceFrame id="f"><directions><Direction id="d">
				<Note>
				  hello <![CDATA[<b>]]> there
				</Note></Direction></directions></ServiceFrame>`,
			typ:  "Direction",
			want: map[string]string{"note": "hello <b> there"},
		},
		{
			name: "an existing field is never overwritten",
			frame: `<ServiceFrame id="f"><directions><Direction id="d" version="1">
				<Id>other</Id><Version>2</Version><DirectionType>outbound</DirectionType>
				</Direction></directions></ServiceFrame>`,
			typ:  "Direction",
			want: map[string]string{"id[2]": "other", "version[2]": "2"},
		},
		{
			name: "handled nesting keeps its handling",
			frame: `<SiteFrame id="f"><stopPlaces><StopPlace id="s">
				<keyList><KeyValue><Key>k</Key><Value>v</Value></KeyValue></keyList>
				<ValidBetween><FromDate>2026-01-01</FromDate><Remark>r</Remark></ValidBetween>
				<Centroid><Location><Longitude>1</Longitude><Latitude>2</Latitude><Altitude>3</Altitude></Location></Centroid>
				<TopographicPlaceRef ref="tp"/><Extra>e</Extra></StopPlace></stopPlaces></SiteFrame>`,
			typ:  "StopPlace",
			want: map[string]string{"extra": "e"},
		},
		{
			name: "an unhandled keyList becomes key fields",
			frame: `<ServiceFrame id="f"><scheduledStopPoints><ScheduledStopPoint id="s">
				<keyList><KeyValue><Key>GlobalID</Key><Value>it:1</Value></KeyValue>
				<KeyValue><Key>other</Key><Value>2</Value></KeyValue></keyList>
				</ScheduledStopPoint></scheduledStopPoints></ServiceFrame>`,
			typ:  "ScheduledStopPoint",
			want: map[string]string{"key:GlobalID": "it:1", "key:other": "2"},
		},
		{
			name: "child entities capture their own leaves",
			frame: `<SiteFrame id="f"><stopPlaces><StopPlace id="s"><quays>
				<Quay id="q"><QuayType>busStop</QuayType><Covered>outdoors</Covered></Quay>
				</quays></StopPlace></stopPlaces></SiteFrame>`,
			typ:  "Quay",
			want: map[string]string{"covered": "outdoors"},
		},
		{
			name: "passing times",
			frame: `<TimetableFrame id="f"><vehicleJourneys><ServiceJourney id="sj"><passingTimes>
				<TimetabledPassingTime id="t"><StopPointInJourneyPatternRef ref="x" order="1"/>
				<ArrivalTime>08:00:00</ArrivalTime><IsWaitTime>false</IsWaitTime></TimetabledPassingTime>
				</passingTimes></ServiceJourney></vehicleJourneys></TimetableFrame>`,
			typ:  "TimetabledPassingTime",
			want: map[string]string{"is_wait_time": "false"},
		},
		{
			name: "service journey leaves",
			frame: `<TimetableFrame id="f"><vehicleJourneys><ServiceJourney id="sj">
				<PrivateCode>SJ-1</PrivateCode><JourneyDuration>PT1H</JourneyDuration>
				<noticeAssignments><NoticeAssignment><NoticeRef ref="n1"/></NoticeAssignment></noticeAssignments>
				</ServiceJourney></vehicleJourneys></TimetableFrame>`,
			typ: "ServiceJourney",
			want: map[string]string{
				"private_code":     "SJ-1",
				"journey_duration": "PT1H",
				"notice_assignments.notice_assignment.notice_ref": "n1",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := pdOpen + tt.frame + pdClose
			got := extraFields(t, doc, tt.typ)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("extra fields\n got %v\nwant %v", got, tt.want)
			}
		})
	}
}

func TestAllFieldsWithTypes(t *testing.T) {
	const doc = pdOpen + `
<ServiceFrame id="sf"><lines><Line id="l"><Colour>red</Colour></Line></lines></ServiceFrame>
<TimetableFrame id="tf"><vehicleJourneys><ServiceJourney id="sj"><PrivateCode>x</PrivateCode><passingTimes>
  <TimetabledPassingTime id="t1"><IsWaitTime>true</IsWaitTime></TimetabledPassingTime>
</passingTimes></ServiceJourney></vehicleJourneys></TimetableFrame>` + pdClose

	only := func(types ...string) netex.ParseOption {
		return netex.WithTypes(func(typ string) bool {
			for _, want := range types {
				if typ == want {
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
		{"line only", only("Line"), map[string]int{"Line": 1}},
		{"passing times only", only("TimetabledPassingTime"), map[string]int{"TimetabledPassingTime": 1}},
		{"journeys only", only("ServiceJourney"), map[string]int{"ServiceJourney": 1}},
		{"nothing", only(), map[string]int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseDoc(t, doc, tt.opt, netex.WithAllFields())
			if counts := typeCounts(got); !reflect.DeepEqual(counts, tt.want) {
				t.Fatalf("counts = %v, want %v", counts, tt.want)
			}
		})
	}

	got := ofType(parseDoc(t, doc, only("ServiceJourney"), netex.WithAllFields()), "ServiceJourney")
	if v := got[0].Fields["private_code"]; v != "x" {
		t.Errorf("private_code = %q, want x", v)
	}
}

func TestAllFieldsMalformedInputFails(t *testing.T) {
	const doc = pdOpen + `<ServiceFrame id="sf"><lines><Line id="l"><Colour>red` + pdClose
	prof, _ := netex.GetProfile("epip")
	err := netex.Parse(strings.NewReader(doc), prof, func(netex.Entity) {}, netex.WithAllFields())
	if err == nil {
		t.Fatal("want an error for a truncated leaf")
	}
}
