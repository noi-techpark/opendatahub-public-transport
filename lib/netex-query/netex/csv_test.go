// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package netex_test

import (
	"strings"
	"testing"

	"github.com/noi-techpark/opendatahub-public-transport/lib/netex-query/netex"
)

func TestCSVRoundTripFramesParkingsGeometry(t *testing.T) {
	const doc = pdOpen + `
<CompositeFrame id="c1" version="1">
  <ValidBetween><FromDate>2026-01-01</FromDate><ToDate>2026-12-31</ToDate></ValidBetween>
  <frames>` + serviceFrame + `<SiteFrame id="pk"><parkings>
    <Parking id="p1"><Name>P</Name><Centroid><Location><Longitude>11.3</Longitude><Latitude>46.4</Latitude></Location></Centroid><TotalCapacity>12</TotalCapacity></Parking>
  </parkings></SiteFrame></frames>
</CompositeFrame>` + pdClose

	for _, name := range []string{"epip", "it-l2"} {
		t.Run(name, func(t *testing.T) {
			prof, err := netex.GetProfile(name)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			out, err := netex.NewCSVOutput(dir, prof.Tables())
			if err != nil {
				t.Fatal(err)
			}
			if err := netex.Parse(strings.NewReader(doc), prof, out.Handle); err != nil {
				t.Fatal(err)
			}
			out.CloseAll()

			store := netex.NewMemStore()
			if _, err := netex.Load(dir, store); err != nil {
				t.Fatal(err)
			}
			if got := store.Count("Frame"); got != 3 {
				t.Errorf("Frame count = %d, want 3", got)
			}
			if f := store.Get("Frame", "c1"); f == nil || f.Fields["valid_between_to"] != "2026-12-31" {
				t.Errorf("composite frame row = %v", f)
			}
			if p := store.Get("Parking", "p1"); p == nil || p.Fields["total_capacity"] != "12" || p.Fields["longitude"] != "11.3" {
				t.Errorf("parking row = %v", p)
			}
			link := store.Get("ServiceLink", "sl1")
			if link == nil {
				t.Fatal("service link row missing")
			}
			g, err := link.LineString()
			if err != nil || len(g.Coords) != 4 {
				t.Errorf("service link geometry from csv: %v, %v", g, err)
			}
		})
	}
}
