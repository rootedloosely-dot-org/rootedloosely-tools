// Package palette turns a design system's tokens into a page's CSS custom
// properties, deriving any colour the system lacks so that it fits the system:
// a derived mark takes the median lightness and chroma of the system's own neon
// accents, and the hue in its allowed range that sits farthest from every other
// mark, for typical vision and for protan, deutan and tritan vision. Every token
// that paints text, and every mark, is then audited against every ground.
package palette

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/rootedloosely-dot-org/rootedloosely-tools/internal/color"
)

// Spec is a palette source file (templates/palette/*.json).
type Spec struct {
	Name         string            `json:"name"`
	Selector     string            `json:"selector"` // CSS selector the tokens apply under; default :root
	Print        bool              `json:"print"`    // also apply these tokens when printing (dark ink on paper)
	Device       string            `json:"device"`   // also apply when the device prefers this scheme and no data-theme is set ("light"), so the page follows the device without script
	Source       string            `json:"source"`
	Tokens       map[string]string `json:"tokens"`
	Neon         []string          `json:"neon"`
	Grounds      []string          `json:"grounds"`
	Text         []string          `json:"text"`
	Marks        []Mark            `json:"marks"`
	MinText      float64           `json:"min_text"`
	MinMarkDelta float64           `json:"min_mark_delta"`
	MinCVDDelta  float64           `json:"min_cvd_delta"`
	// Adjacent lists marks drawn touching each other (bar segments side by side).
	// Each pair must reach MinAdjacent between the two colours, so neighbours
	// differ in lightness, not hue alone (WCAG 1.4.11 "against adjacent colors").
	Adjacent    [][2]string `json:"adjacent"`
	MinAdjacent float64     `json:"min_adjacent"`
	// Cues names groups whose marks always carry a non-colour cue (a shape and a
	// label). Within a cued group, a colour-vision pair below MinCVDDelta is
	// told apart by the cue; the page's own tests must prove the cue is drawn.
	Cues map[string]string `json:"cues"`
}

// Mark is a colour for charts and chips: taken from a token, or derived in a hue range.
type Mark struct {
	Name   string    `json:"name"`
	Use    string    `json:"use"`
	From   string    `json:"from"`
	Derive []float64 `json:"derive"`    // [from, to] degrees, may wrap past 360
	Chroma float64   `json:"chroma"`    // optional: override the neon chroma (a neutral wants ~0.02)
	Light  float64   `json:"lightness"` // optional: start the lightness search here instead of the neon median
	HueOf  string    `json:"hue_of"`    // derive at this colour's OKLCH hue (±4°), so a mark keeps its identity across themes
	Group  string    `json:"group"`     // marks are compared only with marks drawn alongside them
	// MinContrast lowers or raises this mark's floor against the grounds. Area fills
	// (bars) need 3:1 (WCAG 1.4.11); anything read as text keeps MinText. Default MinText.
	MinContrast float64 `json:"min_contrast"`
	// Ink names a token drawn on top of this mark (a count inside a bar); it must
	// reach MinText against the mark.
	Ink string `json:"ink"`
	Hex string `json:"-"`
	Why string `json:"-"`
}

// Load reads and checks a spec.
func Load(p string) (*Spec, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var s Spec
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	for k, v := range s.Tokens {
		if _, err := color.Hex(v); err != nil {
			return nil, fmt.Errorf("token %s: %w", k, err)
		}
	}
	for _, list := range [][]string{s.Neon, s.Grounds, s.Text} {
		for _, k := range list {
			if s.Tokens[k] == "" {
				return nil, fmt.Errorf("unknown token %q", k)
			}
		}
	}
	if len(s.Neon) == 0 || len(s.Grounds) == 0 {
		return nil, fmt.Errorf("spec needs neon anchors and grounds")
	}
	for i, m := range s.Marks {
		if m.HueOf != "" {
			c, err := color.Hex(m.HueOf)
			if err != nil {
				return nil, fmt.Errorf("mark %s: hue_of: %w", m.Name, err)
			}
			h := color.ToOKLCH(c).H
			m.Derive = []float64{math.Mod(h+356, 360), math.Mod(h+4, 360)}
			s.Marks[i] = m
		}
		if (m.From == "") == (len(m.Derive) != 2) {
			return nil, fmt.Errorf("mark %s: needs exactly one of from or derive [lo, hi]", m.Name)
		}
		if m.Group == "" {
			return nil, fmt.Errorf("mark %s: needs a group", m.Name)
		}
		if m.From != "" && s.Tokens[m.From] == "" {
			return nil, fmt.Errorf("mark %s: unknown token %q", m.Name, m.From)
		}
	}
	names := map[string]bool{}
	for _, m := range s.Marks {
		names[m.Name] = true
	}
	for _, pr := range s.Adjacent {
		if !names[pr[0]] || !names[pr[1]] || pr[0] == pr[1] {
			return nil, fmt.Errorf("adjacent pair %v: needs two different marks of this spec", pr)
		}
	}
	if len(s.Adjacent) > 0 && s.MinAdjacent <= 0 {
		return nil, fmt.Errorf("adjacent pairs need min_adjacent")
	}
	return &s, nil
}

func median(v []float64) float64 {
	sort.Float64s(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

// separation is the smallest ΔE00 between c and any of others, for each vision.
func separation(c color.RGB, others []color.RGB) map[color.Vision]float64 {
	out := map[color.Vision]float64{}
	for _, v := range color.Visions {
		min := math.Inf(1)
		for _, o := range others {
			min = math.Min(min, color.DeltaE00(color.Simulate(c, v), color.Simulate(o, v)))
		}
		out[v] = min
	}
	return out
}

// score weighs typical vision and the worst colour-vision deficiency equally.
func score(s map[color.Vision]float64) float64 {
	worst := math.Min(s[color.Protan], math.Min(s[color.Deutan], s[color.Tritan]))
	return math.Min(s[color.Typical], 2*worst)
}

// Resolve fills in every mark's colour. Marks taken from tokens are fixed first;
// derived marks are placed one at a time, each as far from the rest as it can get.
func (s *Spec) Resolve() error {
	var Ls, Cs []float64
	for _, k := range s.Neon {
		o := color.ToOKLCH(color.MustHex(s.Tokens[k]))
		Ls, Cs = append(Ls, o.L), append(Cs, o.C)
	}
	L, C := median(Ls), median(Cs)
	placed := map[string][]color.RGB{}
	for i := range s.Marks {
		m := &s.Marks[i]
		if m.From != "" {
			m.Hex = s.Tokens[m.From]
			m.Why = "token " + m.From
			placed[m.Group] = append(placed[m.Group], color.MustHex(m.Hex))
		}
	}
	for i := range s.Marks {
		m := &s.Marks[i]
		if m.From != "" {
			continue
		}
		lo, hi := m.Derive[0], m.Derive[1]
		if hi < lo {
			hi += 360
		}
		best, bestScore := color.RGB{}, -1.0
		var bestH, bestL float64
		c0 := C
		if m.Chroma > 0 {
			c0 = m.Chroma
		}
		for h := lo; h <= hi; h++ {
			// Lift lightness until the mark reads as text on every ground.
			l0 := L
			if m.Light > 0 {
				l0 = m.Light
			}
			// On light grounds a mark gets readable by darkening, on dark ones by lightening.
			step := 0.01
			if s.lightGrounds() {
				step = -0.01
			}
			for l := l0; l <= 0.97 && l >= 0.15; l += step {
				// Judge the colour as shipped: hex rounding can move it across the floor.
				c := color.MustHex(color.FromOKLCH(color.OKLCH{L: l, C: c0, H: math.Mod(h, 360)}).String())
				if !s.onAll(c, s.floor(m)) {
					continue
				}
				sc := 100.0
				if len(placed[m.Group]) > 0 {
					sc = score(separation(c, placed[m.Group]))
				}
				if sc > bestScore {
					best, bestScore, bestH, bestL = c, sc, math.Mod(h, 360), l
				}
				break
			}
		}
		if bestScore < 0 {
			return fmt.Errorf("mark %s: no hue in %v reaches %.1f:1 on every ground", m.Name, m.Derive, s.floor(m))
		}
		m.Hex = best.String()
		basis := "lightness and chroma of the palette's neon (" + strings.Join(s.Neon, ", ") + ")"
		if m.Chroma > 0 || m.Light > 0 {
			basis = "the spec's own lightness/chroma"
		}
		m.Why = fmt.Sprintf("derived: oklch(%.2f %.3f %.0f), %s, hue in %s farthest from the other %s marks", bestL, c0, bestH, basis, hueRange(m.Derive), m.Group)
		placed[m.Group] = append(placed[m.Group], best)
	}
	return nil
}

// floor is the contrast a mark must reach on every ground.
func (s *Spec) floor(m *Mark) float64 {
	if m.MinContrast > 0 {
		return m.MinContrast
	}
	return s.MinText
}

func (s *Spec) lightGrounds() bool {
	return color.Luminance(color.MustHex(s.Tokens[s.Grounds[0]])) > 0.5
}

func (s *Spec) onAll(c color.RGB, min float64) bool {
	for _, g := range s.Grounds {
		if color.Contrast(c, color.MustHex(s.Tokens[g])) < min {
			return false
		}
	}
	return true
}

// Audit lists every failure: a text token or mark below MinText on a ground, two
// marks closer than MinMarkDelta for typical vision, or MinCVDDelta for any
// deficiency, and two text tokens that collapse to the same colour.
func (s *Spec) Audit() (report []string, fails []string) {
	for _, k := range s.Text {
		for _, g := range s.Grounds {
			r := color.Contrast(color.MustHex(s.Tokens[k]), color.MustHex(s.Tokens[g]))
			line := fmt.Sprintf("text %-10s on %-8s %5.2f:1", k, g, r)
			if r < s.MinText {
				fails = append(fails, line+fmt.Sprintf(" < %.1f", s.MinText))
			}
			report = append(report, line)
		}
	}
	seen := map[string]string{}
	for _, k := range s.Text {
		if o, dup := seen[s.Tokens[k]]; dup {
			fails = append(fails, fmt.Sprintf("text %s and %s are one colour %s", o, k, s.Tokens[k]))
		}
		seen[s.Tokens[k]] = k
	}
	for i := range s.Marks {
		m := &s.Marks[i]
		min := s.floor(m)
		for _, g := range s.Grounds {
			r := color.Contrast(color.MustHex(m.Hex), color.MustHex(s.Tokens[g]))
			if r < min {
				fails = append(fails, fmt.Sprintf("mark %s %s on %s %.2f:1 < %.1f", m.Name, m.Hex, g, r, min))
			}
		}
		if m.Ink != "" {
			ink, ok := s.Tokens[m.Ink]
			if !ok {
				fails = append(fails, fmt.Sprintf("mark %s: ink token %q is not defined", m.Name, m.Ink))
				continue
			}
			r := color.Contrast(color.MustHex(ink), color.MustHex(m.Hex))
			line := fmt.Sprintf("ink  %-10s on %-8s %5.2f:1", m.Ink, m.Name, r)
			if r < s.MinText {
				fails = append(fails, line+fmt.Sprintf(" < %.1f", s.MinText))
			}
			report = append(report, line)
		}
	}
	hex := map[string]string{}
	for _, m := range s.Marks {
		hex[m.Name] = m.Hex
	}
	for _, pr := range s.Adjacent {
		r := color.Contrast(color.MustHex(hex[pr[0]]), color.MustHex(hex[pr[1]]))
		line := fmt.Sprintf("touch %-7s|%-7s %5.2f:1", pr[0], pr[1], r)
		if r < s.MinAdjacent {
			fails = append(fails, line+fmt.Sprintf(" < %.1f", s.MinAdjacent))
		}
		report = append(report, line)
	}
	for i, a := range s.Marks {
		for _, b := range s.Marks[i+1:] {
			if a.Group != b.Group {
				continue
			}
			cue := s.Cues[a.Group]
			var parts []string
			for _, v := range color.Visions {
				d := color.DeltaE00(color.Simulate(color.MustHex(a.Hex), v), color.Simulate(color.MustHex(b.Hex), v))
				min := s.MinCVDDelta
				if v == color.Typical {
					min = s.MinMarkDelta
				}
				if d < min && !(cue != "" && v != color.Typical) {
					fails = append(fails, fmt.Sprintf("marks %s and %s: ΔE00 %.1f for %s vision < %.0f", a.Name, b.Name, d, v, min))
				}
				parts = append(parts, fmt.Sprintf("%s %.0f", v, d))
			}
			note := ""
			if cue != "" {
				note = " (colour-vision pairs below the floor are told apart by " + cue + ")"
			}
			report = append(report, fmt.Sprintf("marks %-7s/%-7s ΔE00 %s%s", a.Name, b.Name, strings.Join(parts, ", "), note))
		}
	}
	return report, fails
}

// CSS renders the tokens and marks as custom properties.
func (s *Spec) CSS() string {
	var b, body strings.Builder
	sel := s.Selector
	if sel == "" {
		sel = ":root"
	}
	keys := make([]string, 0, len(s.Tokens))
	for k := range s.Tokens {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&body, "  --%s: %s;\n", k, s.Tokens[k])
	}
	for _, m := range s.Marks {
		fmt.Fprintf(&body, "  --%s: %s; /* %s — %s */\n", m.Name, m.Hex, m.Use, m.Why)
		if m.Ink != "" {
			fmt.Fprintf(&body, "  --%s-ink: %s; /* text drawn on %s */\n", m.Name, s.Tokens[m.Ink], m.Name)
		}
	}
	if s.lightGrounds() {
		body.WriteString("  color-scheme: light;\n")
	} else {
		body.WriteString("  color-scheme: dark;\n")
	}
	fmt.Fprintf(&b, "/* GENERATED by `go run ./cmd/palette` from templates/palette/%s.json. Do not edit.\n   Source: %s */\n%s{\n%s}\n", s.Name, s.Source, sel, body.String())
	if s.Device != "" {
		fmt.Fprintf(&b, "@media (prefers-color-scheme: %s){:root:not([data-theme]){\n%s}}\n", s.Device, body.String())
	}
	if s.Print {
		fmt.Fprintf(&b, "@media print{:root{\n%s}}\n", body.String())
	}
	return b.String()
}

// Build loads, resolves and audits every spec, writing the audit to log, and
// returns their CSS joined in order. Any audit failure fails the build.
func Build(paths []string, log io.Writer) (string, error) {
	var b strings.Builder
	total := 0
	for _, p := range paths {
		s, err := Load(p)
		if err != nil {
			return "", err
		}
		if err := s.Resolve(); err != nil {
			return "", fmt.Errorf("%s: %w", s.Name, err)
		}
		report, fails := s.Audit()
		for _, l := range report {
			fmt.Fprintf(log, "palette: %s: %s\n", s.Name, l)
		}
		for _, f := range fails {
			fmt.Fprintf(log, "palette: FAIL %s: %s\n", s.Name, f)
		}
		total += len(fails)
		b.WriteString(s.CSS())
	}
	if total > 0 {
		return "", fmt.Errorf("%d audit failure(s)", total)
	}
	return b.String(), nil
}

// hueRange prints a derive range rounded to 0.01 degree. Full float precision differs in the
// last digits between arm64 (fused multiply-add) and amd64, which made generated CSS host-dependent.
func hueRange(r []float64) string {
	parts := make([]string, len(r))
	for i, h := range r {
		parts[i] = strconv.FormatFloat(math.Round(h*100)/100, 'f', -1, 64)
	}
	return "[" + strings.Join(parts, " ") + "]"
}
