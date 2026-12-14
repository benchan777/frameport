package main

import (
	"strings"
	"testing"
	"time"
)

func TestGalleryTimingExcludesApproval(t *testing.T) {
	t0 := time.Now()
	g := galleryTiming{
		scan: t0, start: t0.Add(180607318 * time.Microsecond),
		ready:   t0.Add(183029575 * time.Microsecond),
		list:    t0.Add(183728749 * time.Microsecond),
		preview: t0.Add(183859671 * time.Microsecond),
	}
	for _, line := range []string{"Gallery request to first grid thumbnail received · 3252.353 ms", "Bluetooth scan to first grid thumbnail received · 183859.671 ms", "Gallery request to first photo IDs · 3121.431 ms"} {
		if !strings.Contains(g.report(), line) {
			t.Fatal(g.report())
		}
	}
}
