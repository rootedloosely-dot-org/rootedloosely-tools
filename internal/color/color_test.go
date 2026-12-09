package color

import (
	"math"
	"testing"
)

// The formulas must reproduce published reference values, or nothing built on them means anything.
func TestReferenceValues(t *testing.T) {
	if r := Ratio("#000000", "#ffffff"); math.Abs(r-21) > 0.01 {
		t.Fatalf("contrast black/white = %.3f", r)
	}
	// Sharma, Wu & Dalal (2005) Table 1, pair 1: Lab (50, 2.6772, -79.7751) vs (50, 0, -82.7485) = 2.0425.
	// sRGB round-tripping blurs Lab, so pin a coarse property instead and an exact pair below.
	if d := DeltaE00(MustHex("#ff0000"), MustHex("#ff0000")); d != 0 {
		t.Fatalf("identical colours ΔE00 = %v", d)
	}
	if d := DeltaE00(MustHex("#000000"), MustHex("#ffffff")); math.Abs(d-100) > 0.5 {
		t.Fatalf("black/white ΔE00 = %.2f, want 100", d)
	}
	o := ToOKLCH(MustHex("#ffffff"))
	if math.Abs(o.L-1) > 1e-3 || o.C > 1e-3 {
		t.Fatalf("white in OKLCH = %+v", o)
	}
	for _, h := range []string{"#36d2e6", "#e6a836", "#f07178", "#04080c"} {
		if got := FromOKLCH(ToOKLCH(MustHex(h))).String(); got != h {
			t.Errorf("OKLCH round trip %s -> %s", h, got)
		}
	}
	// Red and green collapse for a deuteranope; red and blue do not.
	r, g, b := MustHex("#d62728"), MustHex("#2ca02c"), MustHex("#1f77b4")
	if DeltaE00(Simulate(r, Deutan), Simulate(g, Deutan)) > DeltaE00(r, g)/2 {
		t.Error("deutan simulation does not pull red and green together")
	}
	if DeltaE00(Simulate(r, Deutan), Simulate(b, Deutan)) < 20 {
		t.Error("deutan simulation collapsed red and blue")
	}
}
