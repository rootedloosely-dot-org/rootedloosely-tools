package polgraph

import (
	"strings"
	"testing"
)

// A synthetic two-section policy in pdftotext shape (not any real city's text).
const fixture = `TOWN OF EXAMPLE
SAMPLE POLICY
1. Purpose ................................................ 1

1. Purpose
This Policy governs sample sensors.

2. Governance and Authority
Town Board. The Town Board receives notice of proposed sensors before final
administrative authorization.
Town Manager
The Town Manager retains final approval authority for high-impact sensor uses.
The Town Manager or designee may revise these rules consistent with the Policy.
                                                                       1
Data Rules
Sensor data must be deleted when no longer needed. Routine upgrades do not
constitute a material change unless they increase risk. See Section 9.
2. Repeated Number
Text under a repeated number.
`

var lex = Lexicon{Actors: []Actor{
	{ID: "actor:board", Label: "Town Board", Patterns: []string{"town board"}, Accountability: "elected"},
	{ID: "actor:manager-designee", Label: "designee", Patterns: []string{"town manager or designee"}, Accountability: "appointed-by-unelected"},
	{ID: "actor:manager", Label: "Town Manager", Patterns: []string{"town manager"}, Accountability: "appointed-by-elected"},
	{ID: "actor:city", Label: "the town", Patterns: []string{"the town"}, Accountability: "unspecified"},
}}

func build(t *testing.T) *Graph {
	t.Helper()
	d := Parse("p", "fixture", fixture)
	return Build([]*Doc{d}, lex, "p")
}

func has(g *Graph, from, rel string) *Edge {
	for i, e := range g.Edges {
		if e.From == from && e.Rel == rel {
			return &g.Edges[i]
		}
	}
	return nil
}

func TestLongestSeatWinsOverGenericCity(t *testing.T) {
	g := build(t)
	if e := has(g, "actor:manager", "final_authority"); e == nil {
		t.Fatalf("final authority not attributed to the manager; edges: %+v", g.Edges)
	}
	if has(g, "actor:city", "final_authority") != nil {
		t.Fatal("'the town' swallowed 'The Town Manager'")
	}
	if has(g, "actor:manager-designee", "may_revise") == nil {
		t.Fatal("'or designee' seat lost to the shorter 'town manager' match")
	}
}

func TestElectedBodyGetsVoiceNotDecision(t *testing.T) {
	g := build(t)
	if has(g, "actor:board", "receives_notice") == nil {
		t.Fatal("board notice edge missing")
	}
	for _, a := range g.Authority() {
		if a.ID == "actor:board" && len(a.Decide) != 0 {
			t.Fatalf("board should hold no decide power in the fixture, got %d", len(a.Decide))
		}
	}
}

func TestPageBreakDoesNotSplitAndCarveOutFound(t *testing.T) {
	g := build(t)
	found := false
	for _, e := range g.Edges {
		if e.Rel == "exempts" && strings.Contains(e.Quote, "Routine upgrades do not constitute a material change") {
			found = true
			if !strings.HasPrefix(e.Anchor, "p:") {
				t.Fatalf("anchor %q", e.Anchor)
			}
		}
	}
	if !found {
		t.Fatal("carve-out sentence not detected")
	}
	if has(g, "", "duty_without_owner") == nil && len(g.Where(func(e Edge) bool { return e.Rel == "duty_without_owner" })) == 0 {
		t.Fatal("ownerless duty ('must be deleted') not flagged")
	}
}

func TestDanglingReferenceAndNumberingDefect(t *testing.T) {
	g := build(t)
	if len(g.Where(func(e Edge) bool { return e.Rel == "dangling_references" })) == 0 {
		t.Fatal("reference to a missing Section 9 not flagged")
	}
	defect := false
	for _, n := range g.Nodes {
		if n.Type == "section" && n.Attrs["defect"] != nil {
			defect = true
		}
	}
	if !defect {
		t.Fatal("repeated section number 2 not flagged")
	}
}

// Negative proof first: the gate must REFUSE a changed word.
func TestCiteRefusesAlteredQuote(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	bad := `The draft says "The Town Manager retains final veto authority for high-impact sensor uses."`
	res := c.Cite(bad)
	if len(res) != 1 || res[0].Found {
		t.Fatalf("altered quote passed the gate: %+v", res)
	}
	good := `The draft says "The Town Manager retains final approval authority for high-impact sensor uses."`
	if r := c.Cite(good); len(r) != 1 || !r[0].Found {
		t.Fatalf("verbatim quote refused: %+v", r)
	}
}

func TestCiteHandlesWrapEllipsisAndCurlyQuotes(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	// spans a line break in the source, uses curly quotes and an ellipsis
	q := "“receives notice of proposed sensors … final administrative authorization”"
	r := c.Cite(q)
	if len(r) != 1 || !r[0].Found {
		t.Fatalf("wrapped/ellipsis quote refused: %+v", r)
	}
	// ellipsis parts out of order must fail
	if r := c.Cite(`"final administrative authorization ... receives notice of proposed"`); len(r) != 1 || r[0].Found {
		t.Fatalf("out-of-order ellipsis parts passed: %+v", r)
	}
}

func TestCiteIgnoresScareQuotes(t *testing.T) {
	if n := len(texts(`it says "reasonably" and "as appropriate"`)); n != 0 {
		t.Fatalf("scare quotes counted as citations: %d", n)
	}
}

func TestCiteLineWrapHyphenBothWays(t *testing.T) {
	var c Corpus
	c.Add("x", "data must be de-\nidentified when the surveil-\nlance ends now")
	for _, q := range []string{`"data must be de-identified when the"`, `"identified when the surveillance ends"`[0:0] + `"when the surveillance ends now"`} {
		if r := c.Cite(q); len(r) != 1 || !r[0].Found {
			t.Fatalf("wrapped hyphen refused: %s", q)
		}
	}
	if r := c.Cite(`"data must be de-identified when the surveillance stops"`); len(r) != 1 || r[0].Found {
		t.Fatal("negative proof: a changed word must fail even across a wrapped hyphen")
	}
}

func TestQuoteSpansIgnoreHTMLAttributes(t *testing.T) {
	got := texts(`<p class="lede">The Manager said <b>"retains final approval authority for uses"</b> today</p><div class="a b c d">x</div>`)
	if len(got) != 1 || got[0] != "retains final approval authority for uses" {
		t.Fatalf("got %q", got)
	}
}

func TestQuoteSpansParityWithShortQuotes(t *testing.T) {
	got := texts(`a "may" b "c d e f g" h "anonymized" i "j k l m n"`)
	if len(got) != 2 || got[0] != "c d e f g" || got[1] != "j k l m n" {
		t.Fatalf("parity broken: %q", got)
	}
}

func TestCiteRefusesFragmentStitching(t *testing.T) {
	var c Corpus
	c.Add("x", "The Town Manager retains final approval authority. "+strings.Repeat("filler words here. ", 60)+"The Town Board has no power at all.")
	// parts exist, in order, but far apart: must fail
	if _, ok := c.Has("The Town Manager retains ... has no power at all"); ok {
		t.Fatal("stitched far-apart fragments passed")
	}
	// tiny ellipsis parts: must fail
	if _, ok := c.Has("The ... Board"); ok {
		t.Fatal("one-word ellipsis parts passed")
	}
	// word boundary: "own" inside "Town" must not match
	if _, ok := c.Has("own Manager retains final"); ok {
		t.Fatal("mid-word match passed")
	}
	// positive control: nearby parts still pass
	if _, ok := c.Has("The Town Manager retains ... final approval authority"); !ok {
		t.Fatal("legitimate ellipsis quote refused")
	}
}

func TestCitePunctuationIsNotWords(t *testing.T) {
	var c Corpus
	c.Add("x", "the City may act as appropriate here.")
	for _, q := range []string{"as , appropriate .", "as - - appropriate", "appropriate here"} {
		if _, ok := c.Has(q); ok {
			t.Fatalf("short quote padded with punctuation verified: %q", q)
		}
	}
	if _, ok := c.Has("may act as appropriate"); !ok {
		t.Fatal("four real words refused")
	}
}

func TestReadabilityOrdersPlainBelowLegalese(t *testing.T) {
	plain := Measure([]string{"The boss decides. The council is told. Then it is done."})
	legal := Measure([]string{"Approval under this Policy does not expand the City's legal authority to conduct surveillance or access information, nor does it replace a warrant, court order, subpoena, consent, or other legal process required by law."})
	if !(plain.Grade < 5 && legal.Grade > 14) {
		t.Fatalf("grades wrong: plain %.1f legal %.1f", plain.Grade, legal.Grade)
	}
	if Syllables("surveillance") != 3 || Syllables("the") != 1 || Syllables("authority") != 4 {
		t.Fatalf("syllables: %d %d %d", Syllables("surveillance"), Syllables("the"), Syllables("authority"))
	}
}

func texts(doc string) []string {
	sp, _ := Spans(doc)
	var out []string
	for _, s := range sp {
		if !s.Hidden {
			out = append(out, s.Text)
		}
	}
	return out
}

func TestSpansSkipCodeCommentsAndLinkTargets(t *testing.T) {
	doc := "Prose \"retains final approval authority for uses\" here.\n\n" +
		"```\nx := \"code is not a quotation at all\"\n```\n\n" +
		"<!-- \"a comment is not a quotation either\" -->\n\n" +
		"inline `\"inline code is not a quotation\"` and [link](https://x.test/\"a b c d\")\n"
	got := texts(doc)
	if len(got) != 1 || got[0] != "retains final approval authority for uses" {
		t.Fatalf("non-prose read as quotations: %q", got)
	}
}

func TestUnclosedQuoteFailsAndDoesNotSwallowNextParagraph(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	doc := "The draft says \"The Town Manager retains final approval authority and never closes.\n\n" +
		"Later: \"The Town Board receives notice of proposed sensors\" is fine."
	res := c.Cite(doc)
	var open, found int
	for _, r := range res {
		if r.Open {
			open++
			if r.Line != 1 {
				t.Fatalf("unclosed quote reported on line %d, want 1", r.Line)
			}
		}
		if r.Found {
			found++
		}
	}
	if open != 1 || found != 1 {
		t.Fatalf("want 1 unclosed + 1 sourced, got %+v", res)
	}
	// positive control: the same quote, closed, has no unclosed result
	for _, r := range c.Cite("The draft says \"The Town Manager retains final approval authority for high-impact sensor uses.\"") {
		if r.Open || !r.Found {
			t.Fatalf("closed verbatim quote refused: %+v", r)
		}
	}
}

func TestSpansLineNumbers(t *testing.T) {
	sp, _ := Spans("one\ntwo\n\nthree \"a b c d e\"\nfour \"f g h i j\"")
	if len(sp) != 2 || sp[0].Line != 4 || sp[1].Line != 5 {
		t.Fatalf("lines: %+v", sp)
	}
}

func TestJSONStringValuesAreParagraphs(t *testing.T) {
	doc := `{"findings":[{"claim":"The Town says \"retains final approval authority for uses\" today","quote":"The Town Board receives notice of proposed sensors"}]}`
	got := texts(doc)
	if len(got) != 2 || got[0] != "retains final approval authority for uses" || got[1] != "The Town Board receives notice of proposed sensors" {
		t.Fatalf("JSON quotes: %q", got)
	}
	// a fix is our proposed wording, even when it is written in quote marks
	if n := len(texts(`[{"claim":"c","fix":"Replace with \"The Town Board alone approves every sensor\""}]`)); n != 0 {
		t.Fatalf("a fix was read as a quotation: %d", n)
	}
	// a claim with no quote marks is not a quotation
	if n := len(texts(`[{"claim":"The Town Manager decides everything here alone"}]`)); n != 0 {
		t.Fatalf("a JSON claim was read as a quotation: %d", n)
	}
}

func TestFootnoteNumberNeedsReview(t *testing.T) {
	var c Corpus
	c.Add("pdf", "The Town Manager may approve material changes 1 without notice to the Board.")
	r := c.Cite(`"may approve material changes without notice to the Board"`)
	if len(r) != 1 || !r[0].Found || r[0].Review == "" {
		t.Fatalf("footnote fallback: %+v", r)
	}
	// Has itself stays strict, so a finding's Verified bit is not loosened.
	if _, ok := c.Has("may approve material changes without notice to the Board"); ok {
		t.Fatal("strict Has ignored a footnote number")
	}
	// negative: a changed word still fails even with the fallback
	if r := c.Cite(`"may approve minor changes without notice to the Board"`); len(r) != 1 || r[0].Found {
		t.Fatalf("changed word passed via footnote fallback: %+v", r)
	}
	// an exact match carries no review note
	if r := c.Cite(`"may approve material changes 1 without notice"`); len(r) != 1 || !r[0].Found || r[0].Review != "" {
		t.Fatalf("exact match flagged for review: %+v", r)
	}
}

func TestCitationsListedNotCertified(t *testing.T) {
	got := Citations("Under C.R.S. 24-72-204 and 5 U.S.C. 552, see Carpenter v. United States, 585 U.S. 296, and 28 CFR Part 23. `C.R.S. 1-2-3` in code is not prose.")
	want := []string{"28 CFR Part 23", "5 U.S.C. 552", "585 U.S. 296", "C.R.S. 24-72-204", "Carpenter v. United"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("citations\n got %q\nwant %q", got, want)
	}
	if n := len(Citations("The Town Board meets on Tuesday.")); n != 0 {
		t.Fatalf("prose without citations listed %d", n)
	}
}

func TestStrayMarkupCannotHideLaterQuotes(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	for name, doc := range map[string]string{
		"stray backtick": "A ` stray tick.\n\nThe draft says \"The Town Manager retains final veto authority\" here. And ` another.",
		"stray angle":    "if a < b then.\n\nThe draft says \"The Town Manager retains final veto authority\" here > there.",
		"unclosed link":  "see [x](http://a.test/ broken\n\nThe draft says \"The Town Manager retains final veto authority\" here (and) more.",
	} {
		res := c.Cite(doc)
		if len(res) != 1 || res[0].Found || res[0].Hidden {
			t.Fatalf("%s hid an unsourced quote: %+v", name, res)
		}
	}
	// positive control: real inline code and tags are still not prose
	if got := texts("`\"code is not a quotation here\"` and <a title=\"attr is not a quote\">x</a>"); len(got) != 0 {
		t.Fatalf("inline code/tag read as quotation: %q", got)
	}
}

func TestUnclosedFenceFails(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	res := c.Cite("Intro.\n\n```\nsome code\n\nThe draft says \"The Town Manager retains final veto authority\" here.")
	if len(res) != 2 || !res[0].Open || res[0].Line != 3 || !res[1].Hidden || res[1].Found {
		t.Fatalf("unclosed fence passed: %+v", res)
	}
	// a shorter or different fence does not close a longer one
	res = c.Cite("````\ncode\n```\n~~~\nstill code\n````\n\n\"The Town Manager retains final veto authority\"")
	if len(res) != 1 || res[0].Open || res[0].Found {
		t.Fatalf("fence matching: %+v", res)
	}
	// a ``` inside a ```` fence is code, so the quote after it stays blanked
	// (it is still checked as a hidden quotation, and fails as unsourced)
	res = c.Cite("````\n```\n\"The Town Manager retains final veto authority\"\n````\n\n\"The Town Board receives notice of proposed sensors\"")
	if len(res) != 2 || !res[0].Found || res[0].Hidden || !res[1].Hidden || res[1].Found {
		t.Fatalf("a shorter fence closed a longer one: %+v", res)
	}
	// positive control: a closed fence is blanked and nothing fails
	if r := c.Cite("```\nx\n```\n\n\"The Town Board receives notice of proposed sensors\""); len(r) != 1 || !r[0].Found || r[0].Open {
		t.Fatalf("closed fence: %+v", r)
	}
}

func TestJSONQuoteKeysFailClosed(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	for _, doc := range []string{
		`[{"claim":"c","Quote":"The Town Manager retains final veto authority"}]`,
		`[{"claim":"c","excerpt":"The Town Manager retains final veto authority"}]`,
		`[{"claim":"c","quotes":["The Town Manager retains final veto authority"]}]`,
		`{"fix":"The Town Manager retains final veto authority"}`,
	} {
		sp, _ := Spans(doc)
		if doc[1] == '"' { // the bare fix with no claim beside it: scanned for marks, so no span
			if len(sp) != 0 {
				t.Fatalf("%s: %+v", doc, sp)
			}
			continue
		}
		res := c.Cite(doc)
		if len(res) != 1 || res[0].Found {
			t.Fatalf("%s: unsourced quote not checked: %+v", doc, res)
		}
	}
	// a fix outside a finding is scanned for quotation marks like any string
	res := c.Cite(`{"fix":"use \"The Town Manager retains final veto authority\" here"}`)
	if len(res) != 1 || res[0].Found {
		t.Fatalf("fix outside a finding skipped: %+v", res)
	}
}

func TestFenceLookalikesDoNotHideQuotes(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	for name, doc := range map[string]string{
		"inline triple backticks": "```x``` then \"The Town Manager retains final veto authority\" here\n\n```\n",
		"indented 4 spaces":       "    ```\n\n\"The Town Manager retains final veto authority\"\n\n    ```",
	} {
		var unsourced int
		for _, r := range c.Cite(doc) {
			if !r.Found && !r.Open && !r.Hidden {
				unsourced++
			}
		}
		if unsourced != 1 {
			t.Fatalf("%s: quote after a fence lookalike not checked: %+v", name, c.Cite(doc))
		}
	}
	// positive control: a fence indented 3 spaces is still a fence
	if r := c.Cite("   ```\nx \"The Town Manager retains final approval authority\" y\n   ```\n\n\"The Town Board receives notice of proposed sensors\""); len(r) != 1 || !r[0].Found || r[0].Hidden {
		t.Fatalf("3-space fence: %+v", r)
	}
}

func TestMarkupNeverHidesAnUnsourcedQuote(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	for name, doc := range map[string]string{
		"code fence":      "```\nThe draft says \"The Town Manager retains final veto authority\"\n```",
		"html comment":    "<!-- \"The Town Manager retains final veto authority\" -->",
		"inline code":     "`\"The Town Manager retains final veto authority\"`",
		"tag attribute":   `<a title="The Town Manager retains final veto authority">x</a>`,
		"code span opens": "`<!--` then \"The Town Manager retains final veto authority\" then -->",
	} {
		res := c.Cite(doc)
		if len(res) != 1 || res[0].Found {
			t.Fatalf("%s hid an unsourced quote: %+v", name, res)
		}
	}
	// a code span holding "<!--" does not open a comment: the quote after it is prose
	if r := c.Cite("`<!--` then \"The Town Manager retains final veto authority\" then -->"); len(r) != 1 || r[0].Found || r[0].Hidden {
		t.Fatalf("code span opened an HTML comment: %+v", r)
	}
	// positive control: a sourced quotation inside markup adds no result
	if r := c.Cite("```\n\"The Town Manager retains final approval authority\"\n```\n\n\"The Town Board receives notice of proposed sensors\""); len(r) != 1 || !r[0].Found || r[0].Hidden {
		t.Fatalf("sourced quote in markup reported: %+v", r)
	}
}

func TestMarkupRegionsPairOnTheirOwn(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	// a stray mark in one code span must not shift pairing in the next
	res := c.Cite("`x\"` and `\"The Town Manager retains final veto authority\"`")
	var bad int
	for _, r := range res {
		if !r.Found {
			bad++
		}
	}
	if bad != 1 {
		t.Fatalf("stray mark in one span hid the next span's quote: %+v", res)
	}
	// an open quotation of 4+ words inside markup fails
	res = c.Cite("```\n\"The Town Manager retains final veto authority and so on\n```")
	if len(res) != 1 || !res[0].Open || !res[0].Hidden {
		t.Fatalf("open quotation in a fence passed: %+v", res)
	}
	// positive control: a lone stray mark in code is markup, not a failure
	if r := c.Cite("`\"` then \"The Town Board receives notice of proposed sensors\""); len(r) != 1 || !r[0].Found {
		t.Fatalf("stray mark in code failed: %+v", r)
	}
}

func TestLongQuotesAreChecked(t *testing.T) {
	var c Corpus
	long := strings.Repeat("the sensor data rules apply here ", 30)
	c.Add("x", long)
	q := strings.TrimSpace(strings.Repeat("the sensor data rules apply here ", 25))
	if r := c.Cite(`"` + q + `"`); len(r) != 1 || !r[0].Found {
		t.Fatalf("long sourced quote: %+v", r)
	}
	bad := q + " and nowhere else"
	if r := c.Cite(`"` + bad + `"`); len(r) != 1 || r[0].Found {
		t.Fatalf("long unsourced quote skipped: %d results", len(r))
	}
}

func TestFenceInfoStringIsChecked(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	res := c.Cite("```text \"The Town Manager retains final veto authority\"\ncode\n```")
	if len(res) != 1 || res[0].Found || !res[0].Hidden {
		t.Fatalf("quote in a fence info string skipped: %+v", res)
	}
	// positive control: a plain info string is not a failure
	if r := c.Cite("```go\nx\n```\n\n\"The Town Board receives notice of proposed sensors\""); len(r) != 1 || !r[0].Found {
		t.Fatalf("plain info string: %+v", r)
	}
}

func TestHiddenLooseMatchStillReported(t *testing.T) {
	var c Corpus
	c.Add("pdf", "The Town Manager may approve material changes 1 without notice to the Board.")
	res := c.Cite("`\"may approve material changes without notice to the Board\"`")
	if len(res) != 1 || res[0].Review == "" || !res[0].Hidden {
		t.Fatalf("hidden loose match passed silently: %+v", res)
	}
}

func TestRightQuoteGlyphsPair(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	if r := c.Cite("The draft says ”The Town Manager retains final veto authority” here."); len(r) != 1 || r[0].Found {
		t.Fatalf("”…” quotation not checked: %+v", r)
	}
	if r := c.Cite("The draft says “The Town Board receives notice of proposed sensors” here."); len(r) != 1 || !r[0].Found {
		t.Fatalf("curly quotation refused: %+v", r)
	}
}

func TestMalformedJSONReadsEscapedQuotes(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	res := c.Cite(`[{"claim":"says \"The Town Manager retains final veto authority\" here",}`)
	var bad int
	for _, r := range res {
		if !r.Found && r.Quote == "The Town Manager retains final veto authority" {
			bad++
		}
	}
	if bad != 1 {
		t.Fatalf("escaped quote in malformed JSON not checked: %+v", res)
	}
}

func TestShiftedPairingInMarkupChecksSegments(t *testing.T) {
	var c Corpus
	c.Add("fixture", fixture)
	// odd marks in one comment: the 4+ word stretch must still be checked
	// x" opens, the mark before The closes, so the quotation sits between pairs
	res := c.Cite("<!-- x\" y \"The Town Manager retains final veto authority\" z -->")
	var bad int
	for _, r := range res {
		if !r.Found && strings.Contains(r.Quote, "final veto authority") {
			bad++
		}
	}
	if bad == 0 {
		t.Fatalf("shifted pairing hid a quotation: %+v", res)
	}
}
