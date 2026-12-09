package palette

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rootedloosely-dot-org/rootedloosely-tools/internal/color"
)

const good = `{"name":"t","source":"test",
 "tokens":{"bg":"#04080c","raised":"#102230","text":"#cfe6f2","accent":"#36d2e6","focus":"#e6a836"},
 "neon":["accent","focus"],"grounds":["bg","raised"],"text":["text","accent","focus"],
 "marks":[{"name":"a","group":"g","use":"x","from":"accent"},{"name":"b","group":"g","use":"y","derive":[300,20]}],
 "min_text":4.5,"min_mark_delta":20,"min_cvd_delta":10}`

func run(t *testing.T, spec string) (*Spec, []string, error) {
	p := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(p, []byte(spec), 0o644)
	s, err := Load(p)
	if err != nil {
		return nil, nil, err
	}
	if err := s.Resolve(); err != nil {
		return s, nil, err
	}
	_, fails := s.Audit()
	return s, fails, nil
}

func TestDerivedMarkFitsAndSeparates(t *testing.T) {
	s, fails, err := run(t, good)
	if err != nil || len(fails) > 0 {
		t.Fatalf("good spec failed: %v %v", err, fails)
	}
	b := color.MustHex(s.Marks[1].Hex)
	for _, g := range []string{"#04080c", "#102230"} {
		if r := color.Contrast(b, color.MustHex(g)); r < 4.5 {
			t.Errorf("derived mark %s is %.2f:1 on %s", s.Marks[1].Hex, r, g)
		}
	}
	if h := color.ToOKLCH(b).H; !(h >= 300 || h <= 20) {
		t.Errorf("derived hue %.0f left its range", h)
	}
	if !strings.Contains(s.CSS(), "--b: "+s.Marks[1].Hex) {
		t.Error("css lacks the derived mark")
	}
}

func TestAuditBlocksBadPalettes(t *testing.T) {
	for name, spec := range map[string]string{
		"dim text token":       strings.Replace(good, `"text":"#cfe6f2"`, `"text":"#33414a"`, 1),
		"collapsed marks":      strings.Replace(good, `"derive":[300,20]`, `"from":"accent"`, 1),
		"two texts one colour": strings.Replace(good, `"focus":"#e6a836"`, `"focus":"#36d2e6"`, 1),
		// coral and green: 64 apart for typical vision, 6 for a deuteranope.
		"cvd-only pair, no cue": strings.NewReplacer(`"focus":"#e6a836"`, `"focus":"#e6a836","r":"#f07178","gr":"#7acc76"`,
			`"from":"accent"`, `"from":"r"`, `"derive":[300,20]`, `"from":"gr"`).Replace(good),
	} {
		_, fails, err := run(t, spec)
		if err == nil && len(fails) == 0 {
			t.Errorf("%s: passed", name)
		} else {
			t.Logf("%s: refused: %v %v", name, err, fails)
		}
	}
	// The same pair passes once the group declares a cue the page draws.
	cued := strings.NewReplacer(`"focus":"#e6a836"`, `"focus":"#e6a836","r":"#f07178","gr":"#7acc76"`,
		`"from":"accent"`, `"from":"r"`, `"derive":[300,20]`, `"from":"gr"`, `"min_cvd_delta":10}`, `"min_cvd_delta":10,"cues":{"g":"shape"}}`).Replace(good)
	if _, fails, err := run(t, cued); err != nil || len(fails) > 0 {
		t.Errorf("cued pair refused: %v %v", err, fails)
	}
	if _, _, err := run(t, strings.Replace(good, `"group":"g","use":"y",`, `"use":"y",`, 1)); err == nil {
		t.Error("mark without a group accepted")
	}
}

// A bar fill needs 3:1 on the grounds (WCAG 1.4.11), not the 4.5:1 of text, so it
// may sit in a lighter tier; whatever is drawn on it (Ink) must still read as text.
func TestFillFloorAndInk(t *testing.T) {
	fill := strings.Replace(good, `{"name":"b","group":"g","use":"y","derive":[300,20]}`,
		`{"name":"b","group":"g","use":"y","derive":[300,20]},{"name":"f","group":"h","use":"bar","derive":[180,200],"chroma":0.1,"lightness":0.2,"min_contrast":3}`, 1)
	s, fails, err := run(t, fill)
	if err != nil || len(fails) > 0 {
		t.Fatalf("fill at 3:1 refused: %v %v", err, fails)
	}
	f, lo := color.MustHex(s.Marks[2].Hex), 99.0
	for _, g := range []string{"#04080c", "#102230"} {
		lo = min(lo, color.Contrast(f, color.MustHex(g)))
	}
	if lo < 3 || lo >= 4.5 {
		t.Errorf("fill %s is %.2f:1 at worst; want the 3:1 tier, below text's 4.5", s.Marks[2].Hex, lo)
	}
	// Without the lower floor the same fill must be lifted to 4.5:1.
	s2, fails, err := run(t, strings.Replace(fill, `,"min_contrast":3`, ``, 1))
	if err != nil || len(fails) > 0 {
		t.Fatalf("text-floor fill refused: %v %v", err, fails)
	}
	if r := color.Contrast(color.MustHex(s2.Marks[2].Hex), color.MustHex("#102230")); r < 4.5 {
		t.Errorf("default floor not applied: %.2f:1", r)
	}
	// Known-good ink: dark page colour on a bright mark.
	if _, fails, err := run(t, strings.Replace(good, `"from":"accent"}`, `"from":"accent","ink":"bg"}`, 1)); err != nil || len(fails) > 0 {
		t.Errorf("good ink refused: %v %v", err, fails)
	}
	for name, spec := range map[string]string{
		"ink too faint on its fill": strings.Replace(fill, `"min_contrast":3}`, `"min_contrast":3,"ink":"raised"}`, 1),
		"ink token undefined":       strings.Replace(fill, `"min_contrast":3}`, `"min_contrast":3,"ink":"nope"}`, 1),
	} {
		_, fails, err := run(t, spec)
		if err == nil && len(fails) == 0 {
			t.Errorf("%s: passed", name)
		} else {
			t.Logf("%s: refused: %v %v", name, err, fails)
		}
	}
}

// Touching marks must differ by MinAdjacent, not by hue alone.
func TestAdjacentPairs(t *testing.T) {
	two := strings.Replace(good, `{"name":"b","group":"g","use":"y","derive":[300,20]}`,
		`{"name":"b","group":"g","use":"y","derive":[300,20]},{"name":"lt","group":"h","use":"l","derive":[180,200],"chroma":0.1,"lightness":0.9},{"name":"dk","group":"h","use":"d","derive":[20,40],"chroma":0.1,"lightness":0.45,"min_contrast":3}`, 1)
	ok := strings.Replace(two, `"min_cvd_delta":10}`, `"min_cvd_delta":10,"adjacent":[["lt","dk"]],"min_adjacent":3}`, 1)
	if _, fails, err := run(t, ok); err != nil || len(fails) > 0 {
		t.Fatalf("light/dark pair refused: %v %v", err, fails)
	}
	for name, spec := range map[string]string{
		"same lightness touching": strings.Replace(ok, `"lightness":0.45,"min_contrast":3`, `"lightness":0.9`, 1),
		"unknown mark in pair":    strings.Replace(ok, `["lt","dk"]`, `["lt","zz"]`, 1),
		"pair without a floor":    strings.Replace(ok, `,"min_adjacent":3`, ``, 1),
	} {
		_, fails, err := run(t, spec)
		if err == nil && len(fails) == 0 {
			t.Errorf("%s: passed", name)
		} else {
			t.Logf("%s: refused: %v %v", name, err, fails)
		}
	}
}
