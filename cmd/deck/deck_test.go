package main

import (
	"strings"
	"testing"
)

func TestParseDocSplitsSlidesAndReadsFrontmatter(t *testing.T) {
	src := "---\ntitle: A talk\nauthor: someone\n---\n\n# One\n\n---\n\n## Two\n"
	d := parseDoc(src)
	if got := d.Meta["title"]; got != "A talk" {
		t.Fatalf("frontmatter title = %q, want %q", got, "A talk")
	}
	if len(d.Slides) != 2 {
		t.Fatalf("slides = %d, want 2", len(d.Slides))
	}
	if d.Slides[0].Blocks[0].Kind != "h1" || d.Slides[0].Blocks[0].Text != "One" {
		t.Fatalf("first block = %+v, want h1 One", d.Slides[0].Blocks[0])
	}
}

func TestSlideDirectivesSetClassAndVariant(t *testing.T) {
	src := "<!-- _class: title -->\n<!-- _variant: poudre -->\n\n# Hi\n"
	d := parseDoc(src)
	s := d.Slides[0]
	if s.Class != "title" {
		t.Errorf("class = %q, want title", s.Class)
	}
	if s.Variant != "poudre" {
		t.Errorf("variant = %q, want poudre", s.Variant)
	}
	if len(s.Blocks) != 1 || s.Blocks[0].Text != "Hi" {
		t.Errorf("blocks = %+v, want single heading Hi", s.Blocks)
	}
}

func TestForVariantKeepsCommonAndOwnOnly(t *testing.T) {
	src := "# Common\n\n---\n\n<!-- _variant: a -->\n\n# A\n\n---\n\n<!-- _variant: b -->\n\n# B\n"
	d := parseDoc(src)
	a := forVariant(d, "a")
	if len(a) != 2 {
		t.Fatalf("variant a = %d slides, want 2 (common + a)", len(a))
	}
	var texts []string
	for _, s := range a {
		for _, b := range s.Blocks {
			texts = append(texts, b.Text)
		}
	}
	joined := strings.Join(texts, ",")
	if !strings.Contains(joined, "Common") || !strings.Contains(joined, "A") {
		t.Errorf("variant a kept %q, want Common and A", joined)
	}
	if strings.Contains(joined, "B") {
		t.Errorf("variant a leaked B: %q", joined)
	}
}

func TestOrderedListIsNotAParagraph(t *testing.T) {
	d := parseDoc("1. first\n2. second\n")
	if len(d.Slides[0].Blocks) != 1 || d.Slides[0].Blocks[0].Kind != "ol" {
		t.Fatalf("blocks = %+v, want one ol", d.Slides[0].Blocks)
	}
	if len(d.Slides[0].Blocks[0].Items) != 2 {
		t.Errorf("items = %v, want 2", d.Slides[0].Blocks[0].Items)
	}
}

func TestTableDropsSeparatorRow(t *testing.T) {
	d := parseDoc("| a | b |\n|---|---|\n| 1 | 2 |\n")
	tb := d.Slides[0].Blocks[0]
	if tb.Kind != "table" {
		t.Fatalf("kind = %q, want table", tb.Kind)
	}
	if len(tb.Head) != 2 || len(tb.Rows) != 1 {
		t.Fatalf("head=%v rows=%v, want 2 head and 1 row", tb.Head, tb.Rows)
	}
}

func TestInlineEscapesThenAppliesMarkup(t *testing.T) {
	got := inline("a **b** & *c* `d<e>`")
	for _, want := range []string{"<strong>b</strong>", "&amp;", "<em>c</em>", "<code>d&lt;e&gt;</code>"} {
		if !strings.Contains(got, want) {
			t.Errorf("inline(%q) = %q, missing %q", "a **b** & *c* `d<e>`", got, want)
		}
	}
}

func TestDeckHTMLEmitsOneSectionPerSlideAndAetherTokens(t *testing.T) {
	d := parseDoc("# One\n\n---\n\n# Two\n\n---\n\n# Three\n")
	out := deckHTML(d, "T", "")
	if n := strings.Count(out, "<section"); n != 3 {
		t.Errorf("sections = %d, want 3", n)
	}
	for _, want := range []string{"#F5A623", "#12100C", "@page{size:33.867cm 19.05cm", "scale(", "print-color-adjust"} {
		if !strings.Contains(out, want) {
			t.Errorf("deck HTML missing %q", want)
		}
	}
}

func TestHandoutIsOnePageAndUsesTheLightTokens(t *testing.T) {
	d := parseDoc("## Section\n\nbody\n")
	out := handoutHTML(d, "T", "")
	if n := strings.Count(out, `class="page"`); n != 1 {
		t.Errorf("page divs = %d, want 1", n)
	}
	if !strings.Contains(out, "#6c4202") {
		t.Error("handout missing the Aether light accent")
	}
	if !strings.Contains(out, "@page{size:letter portrait") {
		t.Error("handout missing the portrait print page")
	}
}

func TestDeckStampShowsVersionAndDate(t *testing.T) {
	d := parseDoc("---\nversion: v3\ndate: 2026-11-14\n---\n\n# One\n")
	out := deckHTML(d, "T", "")
	if !strings.Contains(out, `id="stamp"`) {
		t.Fatal("deck has no stamp element")
	}
	if !strings.Contains(out, "v3") || !strings.Contains(out, "2026-11-14") {
		t.Errorf("stamp missing version or date: %s", out[strings.Index(out, `id="stamp"`):][:80])
	}
	plain := deckHTML(parseDoc("# One\n"), "T", "")
	if strings.Contains(plain, `id="stamp"`) {
		t.Error("deck with no version/date should carry no stamp")
	}
}

func TestGradeSeparatesPlainFromJargon(t *testing.T) {
	plain := "AI writes what fits. It does not know what is true. That is the whole thing."
	jargon := "The governance framework necessitates comprehensive stakeholder consultation regarding algorithmic accountability mechanisms."
	if fkGrade(plain) >= fkGrade(jargon) {
		t.Errorf("plain grade %.1f should be below jargon grade %.1f", fkGrade(plain), fkGrade(jargon))
	}
	if g := fkGrade(plain); g > 8 {
		t.Errorf("plain handout reads at grade %.1f, want below 8", g)
	}
}
