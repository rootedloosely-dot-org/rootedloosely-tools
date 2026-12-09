// Package color is the colour math every page generator's token audit asks its
// questions with: WCAG 2.2 contrast, OKLCH (for deriving hues that fit a palette),
// CIEDE2000 (for telling two marks apart), and colour-vision-deficiency simulation.
// Ported from car-piggy shared/color-math.mjs so the formulas exist once here.
package color

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
)

// RGB is an sRGB colour, each channel 0..1.
type RGB struct{ R, G, B float64 }

// Hex parses #rrggbb.
func Hex(s string) (RGB, error) {
	if len(s) != 7 || s[0] != '#' {
		return RGB{}, fmt.Errorf("color: %q is not #rrggbb", s)
	}
	var c [3]float64
	for i := range c {
		v, err := strconv.ParseUint(s[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return RGB{}, fmt.Errorf("color: %q is not #rrggbb", s)
		}
		c[i] = float64(v) / 255
	}
	return RGB{c[0], c[1], c[2]}, nil
}

// MustHex is Hex for literals.
func MustHex(s string) RGB {
	c, err := Hex(s)
	if err != nil {
		panic(err)
	}
	return c
}

func (c RGB) String() string {
	f := func(v float64) int { return int(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return fmt.Sprintf("#%02x%02x%02x", f(c.R), f(c.G), f(c.B))
}

func lin(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func gam(v float64) float64 {
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// Luminance is WCAG relative luminance.
func Luminance(c RGB) float64 { return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B) }

// Contrast is the WCAG contrast ratio, 1..21.
func Contrast(a, b RGB) float64 {
	la, lb := Luminance(a), Luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// Ratio is Contrast on hex strings (kept for the token tests).
func Ratio(a, b string) float64 { return Contrast(MustHex(a), MustHex(b)) }

// OKLCH is Björn Ottosson's OKLab in polar form: L 0..1, C chroma, H degrees.
type OKLCH struct{ L, C, H float64 }

// ToOKLCH converts sRGB to OKLCH.
func ToOKLCH(c RGB) OKLCH {
	r, g, b := lin(c.R), lin(c.G), lin(c.B)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	L := 0.2104542553*l + 0.7936177850*m - 0.0040720468*s
	A := 1.9779984951*l - 2.4285922050*m + 0.4505937099*s
	B := 0.0259040371*l + 0.7827717662*m - 0.8086757660*s
	h := math.Atan2(B, A) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return OKLCH{L, math.Hypot(A, B), h}
}

// rgbOf converts OKLCH to unclamped linear-light-free sRGB and reports gamut.
func rgbOf(o OKLCH) (RGB, bool) {
	A, B := o.C*math.Cos(o.H*math.Pi/180), o.C*math.Sin(o.H*math.Pi/180)
	l := math.Pow(o.L+0.3963377774*A+0.2158037573*B, 3)
	m := math.Pow(o.L-0.1055613458*A-0.0638541728*B, 3)
	s := math.Pow(o.L-0.0894841775*A-1.2914855480*B, 3)
	r := 4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	g := -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	bb := -0.0041960863*l - 0.7034186147*m + 1.7076147010*s
	in := r >= -1e-4 && r <= 1+1e-4 && g >= -1e-4 && g <= 1+1e-4 && bb >= -1e-4 && bb <= 1+1e-4
	return RGB{gam(math.Max(0, r)), gam(math.Max(0, g)), gam(math.Max(0, bb))}, in
}

// FromOKLCH converts to sRGB, reducing chroma (hue and lightness kept) until the
// colour is inside the sRGB gamut, so a derived colour never silently shifts hue.
func FromOKLCH(o OKLCH) RGB {
	for c := o.C; c >= 0; c -= 0.002 {
		if rgb, ok := rgbOf(OKLCH{o.L, c, o.H}); ok {
			return rgb
		}
	}
	rgb, _ := rgbOf(OKLCH{o.L, 0, o.H})
	return rgb
}

// lab is CIELAB under D65.
func lab(c RGB) (L, a, b float64) {
	r, g, bl := lin(c.R), lin(c.G), lin(c.B)
	x := (0.4124564*r + 0.3575761*g + 0.1804375*bl) / 0.95047
	y := 0.2126729*r + 0.7151522*g + 0.0721750*bl
	z := (0.0193339*r + 0.1191920*g + 0.9503041*bl) / 1.08883
	f := func(t float64) float64 {
		if t > 216.0/24389 {
			return math.Cbrt(t)
		}
		return (24389.0/27*t + 16) / 116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return 116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)
}

// DeltaE00 is CIEDE2000 (Sharma, Wu & Dalal 2005). About 2 is just noticeable;
// marks a reader must tell apart at a glance want 20 or more.
func DeltaE00(c1, c2 RGB) float64 {
	L1, a1, b1 := lab(c1)
	L2, a2, b2 := lab(c2)
	rad := math.Pi / 180
	C1, C2 := math.Hypot(a1, b1), math.Hypot(a2, b2)
	Cb := (C1 + C2) / 2
	G := 0.5 * (1 - math.Sqrt(math.Pow(Cb, 7)/(math.Pow(Cb, 7)+math.Pow(25, 7))))
	a1p, a2p := (1+G)*a1, (1+G)*a2
	C1p, C2p := math.Hypot(a1p, b1), math.Hypot(a2p, b2)
	hp := func(b, a float64) float64 {
		if a == 0 && b == 0 {
			return 0
		}
		h := math.Atan2(b, a) / rad
		if h < 0 {
			h += 360
		}
		return h
	}
	h1p, h2p := hp(b1, a1p), hp(b2, a2p)
	dLp, dCp := L2-L1, C2p-C1p
	var dhp float64
	switch {
	case C1p*C2p == 0:
		dhp = 0
	case math.Abs(h2p-h1p) <= 180:
		dhp = h2p - h1p
	case h2p-h1p > 180:
		dhp = h2p - h1p - 360
	default:
		dhp = h2p - h1p + 360
	}
	dHp := 2 * math.Sqrt(C1p*C2p) * math.Sin(dhp/2*rad)
	Lbp, Cbp := (L1+L2)/2, (C1p+C2p)/2
	var hbp float64
	switch {
	case C1p*C2p == 0:
		hbp = h1p + h2p
	case math.Abs(h1p-h2p) <= 180:
		hbp = (h1p + h2p) / 2
	case h1p+h2p < 360:
		hbp = (h1p + h2p + 360) / 2
	default:
		hbp = (h1p + h2p - 360) / 2
	}
	T := 1 - 0.17*math.Cos((hbp-30)*rad) + 0.24*math.Cos(2*hbp*rad) + 0.32*math.Cos((3*hbp+6)*rad) - 0.20*math.Cos((4*hbp-63)*rad)
	dTheta := 30 * math.Exp(-math.Pow((hbp-275)/25, 2))
	Rc := 2 * math.Sqrt(math.Pow(Cbp, 7)/(math.Pow(Cbp, 7)+math.Pow(25, 7)))
	Sl := 1 + 0.015*math.Pow(Lbp-50, 2)/math.Sqrt(20+math.Pow(Lbp-50, 2))
	Sc := 1 + 0.045*Cbp
	Sh := 1 + 0.015*Cbp*T
	Rt := -math.Sin(2*dTheta*rad) * Rc
	return math.Sqrt(math.Pow(dLp/Sl, 2) + math.Pow(dCp/Sc, 2) + math.Pow(dHp/Sh, 2) + Rt*(dCp/Sc)*(dHp/Sh))
}

// Vision is how a reader sees colour.
type Vision string

const (
	Typical Vision = "typical"
	Protan  Vision = "protan"
	Deutan  Vision = "deutan"
	Tritan  Vision = "tritan"
)

// Visions is every vision the audit checks.
var Visions = []Vision{Typical, Protan, Deutan, Tritan}

// Machado, Oliveira & Fernandes (2009), severity 1.0, applied in linear RGB.
var cvd = map[Vision][3][3]float64{
	Protan: {{0.152286, 1.052583, -0.204868}, {0.114503, 0.786281, 0.099216}, {-0.003882, -0.048116, 1.051998}},
	Deutan: {{0.367322, 0.860646, -0.227968}, {0.280085, 0.672501, 0.047413}, {-0.011820, 0.042940, 0.968881}},
	Tritan: {{1.255528, -0.076749, -0.178779}, {-0.078411, 0.930809, 0.147602}, {0.004733, 0.691367, 0.303900}},
}

// Simulate shows c as a reader with vision v would see it.
func Simulate(c RGB, v Vision) RGB {
	m, ok := cvd[v]
	if !ok {
		return c
	}
	x := [3]float64{lin(c.R), lin(c.G), lin(c.B)}
	var y [3]float64
	for i := range y {
		y[i] = math.Max(0, math.Min(1, m[i][0]*x[0]+m[i][1]*x[1]+m[i][2]*x[2]))
	}
	return RGB{gam(y[0]), gam(y[1]), gam(y[2])}
}

var tokRe = regexp.MustCompile(`--([a-z0-9-]+):\s*(#[0-9A-Fa-f]{6})\b`)

// Tokens reads `--name: #rrggbb` declarations from css, first one wins.
func Tokens(css string) map[string]string {
	tok := map[string]string{}
	for _, m := range tokRe.FindAllStringSubmatch(css, -1) {
		if _, seen := tok[m[1]]; !seen {
			tok[m[1]] = m[2]
		}
	}
	return tok
}
