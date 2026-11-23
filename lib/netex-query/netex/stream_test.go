// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package netex_test

import (
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/noi-techpark/opendatahub-public-transport/lib/netex-query/netex"
)

// generatedNeTEx streams a document of n ServiceLinks (about 600 bytes each)
// and n/10 parkings spread over composite frames, without ever holding it.
func generatedNeTEx(n int) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		w := func(s string) { io.WriteString(pw, s) }
		w(pdOpen)
		var pos strings.Builder
		for i := 0; i < 40; i++ {
			fmt.Fprintf(&pos, "11.%06d 46.%06d ", i*37, i*53)
		}
		const perFrame = 5000
		for i := 0; i < n; i++ {
			if i%perFrame == 0 {
				w(fmt.Sprintf(`<CompositeFrame id="c%d"><ValidBetween><FromDate>2026-01-01</FromDate></ValidBetween><frames><ServiceFrame id="sf%d"><serviceLinks>`, i, i))
			}
			w(fmt.Sprintf(`<ServiceLink id="sl%d" version="any"><Distance>%d</Distance><gml:LineString gml:id="g%d"><gml:posList>%s</gml:posList></gml:LineString><FromPointRef ref="a"/><ToPointRef ref="b"/></ServiceLink>`, i, i, i, pos.String()))
			if i%perFrame == perFrame-1 || i == n-1 {
				w(`</serviceLinks></ServiceFrame><SiteFrame id="st"><parkings>`)
				for j := 0; j < perFrame/10; j++ {
					w(fmt.Sprintf(`<Parking id="p%d-%d"><Name>P</Name><TotalCapacity>%d</TotalCapacity></Parking>`, i, j, j))
				}
				w(`</parkings></SiteFrame></frames></CompositeFrame>`)
			}
		}
		w(pdClose)
		pw.Close()
	}()
	return pr
}

// TestParseStreams parses over 100 MB and checks the live heap stays far below
// the input size, measured after a GC every 10000 entities.
func TestParseStreams(t *testing.T) {
	if testing.Short() {
		t.Skip("generates over 100 MB")
	}
	const links = 160000
	prof, _ := netex.GetProfile("epip")
	var counted, peak uint64
	var ms runtime.MemStats
	handler := func(e netex.Entity) {
		counted++
		if counted%10000 == 0 {
			runtime.GC()
			runtime.ReadMemStats(&ms)
			peak = max(peak, ms.HeapAlloc)
		}
	}
	in := &countingReader{r: generatedNeTEx(links)}
	if err := netex.Parse(in, prof, handler); err != nil {
		t.Fatal(err)
	}
	const frames = links / 5000
	if want := uint64(links + frames*(500+3)); counted != want {
		t.Fatalf("emitted %d entities, want %d", counted, want)
	}
	const limit = 16 << 20
	if peak > limit {
		t.Fatalf("live heap peaked at %d MiB parsing %d MiB, want under %d MiB", peak>>20, in.n>>20, limit>>20)
	}
	t.Logf("%d entities from %d MiB, live heap peak %d KiB", counted, in.n>>20, peak>>10)
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func benchmarkParse(b *testing.B, opts ...netex.ParseOption) {
	prof, _ := netex.GetProfile("epip")
	for i := 0; i < b.N; i++ {
		var n int
		if err := netex.Parse(generatedNeTEx(20000), prof, func(netex.Entity) { n++ }, opts...); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseAll(b *testing.B) { benchmarkParse(b) }

func BenchmarkParseFramesOnly(b *testing.B) {
	benchmarkParse(b, netex.WithTypes(func(t string) bool { return t == netex.EntityTypeFrame }))
}
