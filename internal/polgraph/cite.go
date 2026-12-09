package polgraph

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// Citation gate (ported from vestas-warpath quotes.go and pro-kit
// casekit-evidence quote.rs): every quoted span of 4+ words in a findings
// document must appear verbatim in the source corpus after normalisation.
// An ellipsis splits a quote into parts that must appear in order. One changed
// word fails. Short scare-quotes ("reasonably") are not checked.

// Corpus is the normalised text of every source a finding may quote.
type Corpus struct {
	names []string
	texts []string
}

// Add stores two normalised views of the source: a line-wrap hyphen kept as a
// real hyphen ("de-" + "identified" → "de-identified"), and dropped
// ("surveil-" + "lance" → "surveillance"). A quote may match either.
func (c *Corpus) Add(name, raw string) {
	n := Norm(raw)
	for _, v := range []string{hyphenBreakRe.ReplaceAllString(n, "$1-$2"), hyphenBreakRe.ReplaceAllString(n, "$1$2")} {
		c.names = append(c.names, name)
		c.texts = append(c.texts, cnorm(v))
	}
}

var hyphenBreakRe = regexp.MustCompile(`(\w)- (\w)`)

func cnorm(s string) string {
	s = Norm(s)
	s = hyphenBreakRe.ReplaceAllString(s, "$1-$2")
	s = strings.ReplaceAll(s, "*", "")
	return strings.ToLower(s)
}

// MaxGap is how far apart (in normalised characters) consecutive ellipsis
// parts may sit in the source: roughly one provision. Without it, "the City …
// surveillance" would "match" fragments from different pages.
const MaxGap = 400

// MinPartWords is the shortest ellipsis part that is checked at all; shorter
// fragments match almost anywhere, so a quote containing one is refused.
const MinPartWords = 3

// MinQuoteWords is the shortest quote (counted in real words, after
// normalisation) that can verify at all.
const MinQuoteWords = 4

// Words counts tokens that contain a letter or digit; punctuation is not a word.
func Words(s string) int {
	n := 0
	for _, f := range strings.Fields(s) {
		for _, r := range f {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r > 127 {
				n++
				break
			}
		}
	}
	return n
}

// QuoteParts normalises q into its ellipsis parts and refuses quotes too short
// to prove anything. The same parts are what Has matches, so the length check
// and the match can never disagree.
func QuoteParts(q string) ([]string, bool) {
	q = strings.ReplaceAll(q, "…", "...")
	var parts []string
	total := 0
	for _, p := range strings.Split(q, "...") {
		p = strings.Trim(cnorm(p), " .,;:!?'\"-")
		w := Words(p)
		if w == 0 {
			continue
		}
		if w < MinPartWords {
			return nil, false
		}
		total += w
		parts = append(parts, p)
	}
	if len(parts) == 0 || total < MinQuoteWords {
		return nil, false
	}
	return parts, true
}

// Has reports which corpus text holds q: every ellipsis part, in order, on word
// boundaries, each within MaxGap of the previous one. Quotes under
// MinQuoteWords real words, or with a part under MinPartWords, never match.
func (c *Corpus) Has(q string) (string, bool) {
	parts, ok := QuoteParts(q)
	if !ok {
		return "", false
	}
	for i, t := range c.texts {
		if matchParts(t, parts, 0, -1) {
			return c.names[i], true
		}
	}
	return "", false
}

// matchParts tries every occurrence of parts[0] at or after from (and within
// MaxGap of prevEnd, when prevEnd >= 0), backtracking so an early false start
// cannot hide a real match.
func matchParts(t string, parts []string, from, prevEnd int) bool {
	if len(parts) == 0 {
		return true
	}
	p := parts[0]
	for at := from; at <= len(t); {
		k := strings.Index(t[at:], p)
		if k < 0 {
			return false
		}
		st := at + k
		end := st + len(p)
		if prevEnd >= 0 && st-prevEnd > MaxGap {
			return false
		}
		if boundary(t, st-1) && boundary(t, end) && matchParts(t, parts[1:], end, end) {
			return true
		}
		at = st + 1
	}
	return false
}

func boundary(t string, i int) bool {
	if i < 0 || i >= len(t) {
		return true
	}
	b := t[i]
	return !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9')
}

// The rules below are ported from nemain's citation gate (vestas-warpath
// 04_SCRIPTS/warpath-go/quotes.go and cite.go): spans are paired inside one
// paragraph, a quote left open at the end of its paragraph fails, text a
// reader never sees is not prose, a PDF footnote number may be ignored only
// after the exact match fails and only with a review note, and legal
// citations are listed for a primary-source check because no model is a
// citator.

// Span is one quotation in a findings document.
type Span struct {
	Line int    // 1-based line in the document; 0 for a JSON string value
	Text string // the words between the quote marks
	Para string // the paragraph it sits in
	// Hidden: found only when the markup is read as text, i.e. inside what
	// StripNonProse blanks. Cite still checks it, so a misjudged region can
	// never hide an unsourced quotation.
	Hidden bool
}

var (
	htmlBlockRe   = regexp.MustCompile(`(?is)<(style|script)\b.*?</(style|script)\s*>`)
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	inlineCodeRe  = regexp.MustCompile("`[^`\n]*`")
	linkTargetRe  = regexp.MustCompile(`\]\([^)\n]*\)`)
	footnoteRe    = regexp.MustCompile(` \d{1,2} `)
)

// blankOut replaces each match with spaces, keeping newlines, so line numbers hold.
func blankOut(re *regexp.Regexp, s string) string {
	return re.ReplaceAllStringFunc(s, func(m string) string {
		return strings.Map(func(r rune) rune {
			if r == '\n' {
				return '\n'
			}
			return ' '
		}, m)
	})
}

// StripNonProse blanks fenced code, <style>/<script> blocks, HTML comments,
// tags with their attributes, inline code and markdown link targets. A fence
// closes only on the same character repeated at least as many times; a fence
// still open at the end is returned as unclosedFence (its 1-based line), so
// the caller fails instead of trusting a document whose rest went unread.
func StripNonProse(md string) (prose string, unclosedFence int) {
	prose, unclosedFence, _ = stripRegions(md)
	return prose, unclosedFence
}

// region is one stretch StripNonProse blanked: a fence body, a code span, a
// comment, a tag or a link target, with the line it starts on.
type region struct {
	line int
	text string
}

func stripRegions(md string) (string, int, []region) {
	lines := strings.Split(md, "\n")
	var regs []region
	var fch byte
	flen, unclosed := 0, 0
	var body []string
	for i, ln := range lines {
		t := strings.TrimRight(ln, " \t")
		if c, n := fenceRun(t); n >= 3 {
			t = strings.TrimLeft(t, " ")
			switch {
			case flen == 0:
				fch, flen, unclosed, body = c, n, i+1, nil
				if info := strings.TrimSpace(t[n:]); info != "" {
					// the info string is blanked too, so it is checked as markup
					regs = append(regs, region{i + 1, info})
				}
				lines[i] = ""
				continue
			case c == fch && n >= flen && strings.TrimSpace(t[n:]) == "":
				regs = append(regs, region{unclosed + 1, strings.Join(body, "\n")})
				flen, unclosed = 0, 0
				lines[i] = ""
				continue
			}
		}
		if flen > 0 {
			body = append(body, lines[i])
			lines[i] = ""
		}
	}
	if flen > 0 {
		regs = append(regs, region{unclosed + 1, strings.Join(body, "\n")})
	}
	prose := strings.Join(lines, "\n")
	// Inline code first, so a "<!--" or "<script>" inside a code span cannot
	// open an HTML region that runs on into prose.
	for _, re := range []*regexp.Regexp{inlineCodeRe, htmlBlockRe, htmlCommentRe, tagRe, linkTargetRe} {
		for _, m := range re.FindAllStringIndex(prose, -1) {
			regs = append(regs, region{strings.Count(prose[:m[0]], "\n") + 1, prose[m[0]:m[1]]})
		}
		prose = blankOut(re, prose)
	}
	return prose, unclosed, regs
}

// fenceRun reports a CommonMark fence line: at most 3 spaces of indent, then
// a run of ` or ~. A backtick run followed by another backtick on the line
// (```x```) is inline code, not a fence, and returns 0.
func fenceRun(ln string) (byte, int) {
	ind := len(ln) - len(strings.TrimLeft(ln, " "))
	t := ln[ind:]
	if ind > 3 || t == "" || t[0] != '`' && t[0] != '~' {
		return 0, 0
	}
	n := 0
	for n < len(t) && t[n] == t[0] {
		n++
	}
	if t[0] == '`' && strings.Contains(t[n:], "`") {
		return 0, 0
	}
	return t[0], n
}

// Tags, inline code and link targets stop at a newline, so a stray "<" or backtick can never
// blank prose (and the quotes in it) in a later line or paragraph.
var tagRe = regexp.MustCompile(`<[A-Za-z/!?][^>\n]*>`)

// quoteKeys are the JSON keys (lowercased) whose string value is itself a
// quotation, marks or not.
var quoteKeys = map[string]bool{"quote": true, "quotes": true, "quotation": true, "quotations": true, "excerpt": true, "excerpts": true, "verbatim": true}

// Spans returns every checkable quotation (MinQuoteWords+ words) and every
// quotation opened but never closed in its paragraph. A JSON document is read
// as its string values, each value its own paragraph, so JSON syntax is never
// mistaken for quote marks. The value of a quotation key (quoteKeys; "quote" is
// the field nemain findings carry it in) is itself a quotation. Only a "fix"
// beside a "claim" (a finding's proposed wording) is skipped; any other string
// is scanned for quote marks.
func Spans(doc string) (spans, open []Span) {
	if t := strings.TrimSpace(doc); (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && json.Valid([]byte(t)) {
		var v any
		_ = json.Unmarshal([]byte(t), &v)
		var walk func(string, any, map[string]any)
		walk = func(key string, x any, parent map[string]any) {
			switch x := x.(type) {
			case string:
				k := strings.ToLower(key)
				if _, finding := parent["claim"]; k == "fix" && finding {
					// a finding's proposed replacement language: our draft, never a quotation
					return
				}
				if quoteKeys[k] {
					// a findings file's quote field is the quotation itself
					if q := strings.TrimSpace(Norm(x)); Words(q) >= MinQuoteWords {
						spans = append(spans, Span{Text: q, Para: q})
					}
					return
				}
				s, o := paraSpans(x, 0)
				spans, open = append(spans, s...), append(open, o...)
			case []any:
				for _, e := range x {
					walk(key, e, parent)
				}
			case map[string]any:
				ks := make([]string, 0, len(x))
				for k := range x {
					ks = append(ks, k)
				}
				sort.Strings(ks)
				for _, k := range ks {
					walk(k, x[k], x)
				}
			}
		}
		walk("", v, nil)
		return dedupe(spans), open
	}
	if t := strings.TrimSpace(doc); strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[{") {
		// Looks like JSON but does not parse. Pairing marks in broken JSON
		// is meaningless, so every stretch of 4+ words between marks (escaped
		// ones included) is checked as a quotation: noisy, but it fails closed.
		for _, seg := range strings.FieldsFunc(strings.ReplaceAll(doc, `\"`, `"`), func(r rune) bool { return r == '"' || r == '“' || r == '”' }) {
			if q := strings.TrimSpace(Norm(seg)); Words(q) >= MinQuoteWords {
				spans = append(spans, Span{Text: q, Para: q})
			}
		}
		return dedupe(spans), nil
	}
	prose, fence := StripNonProse(doc)
	if fence > 0 {
		open = append(open, Span{Line: fence, Text: "code fence opened here is never closed; the rest of the document was not read"})
	}
	lines := strings.Split(prose, "\n")
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		start := i
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			i++
		}
		s, o := paraSpans(strings.Join(lines[start:i], "\n"), start+1)
		spans, open = append(spans, s...), append(open, o...)
	}
	spans = dedupe(spans)
	seen := map[string]bool{}
	for _, x := range spans {
		seen[x.Text] = true
	}
	// Each blanked region is paired on its own, so a stray quote mark in one
	// code span or tag cannot shift the pairing of any other text.
	_, _, regs := stripRegions(doc)
	for _, rg := range regs {
		s, o := paragraphs(rg.text, rg.line)
		for _, x := range s {
			if !seen[x.Text] {
				seen[x.Text] = true
				x.Hidden = true
				spans = append(spans, x)
			}
		}
		for _, x := range o {
			// a stray mark before a word or two is markup; an open quotation of
			// MinQuoteWords+ words is a claim nobody closed, and fails
			if Words(x.Text) >= MinQuoteWords {
				x.Hidden = true
				open = append(open, x)
			}
		}
		for _, x := range o {
			seen[x.Text] = true
		}
		if len(o) > 0 {
			// An unpaired mark may have shifted the pairing, so every stretch
			// between marks is checked as a candidate quotation.
			for _, seg := range strings.FieldsFunc(rg.text, func(r rune) bool { return r == '"' || r == '“' || r == '”' }) {
				q := strings.TrimSpace(Norm(seg))
				if Words(q) >= MinQuoteWords && !seen[q] {
					seen[q] = true
					spans = append(spans, Span{Line: rg.line, Text: q, Para: rg.text, Hidden: true})
				}
			}
		}
	}
	return spans, open
}

// paragraphs pairs quote marks paragraph by paragraph in text whose first
// line is line base.
func paragraphs(text string, base int) (spans, open []Span) {
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		start := i
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			i++
		}
		s, o := paraSpans(strings.Join(lines[start:i], "\n"), base+start)
		spans, open = append(spans, s...), append(open, o...)
	}
	return spans, open
}

// paraSpans pairs quote marks inside one paragraph. line is the paragraph's
// first line (0 means unnumbered).
func paraSpans(para string, line int) (spans, open []Span) {
	in, qLine := false, 0
	var cur strings.Builder
	for _, r := range para {
		if r == '\n' && line > 0 {
			line++
		}
		// Every double-quote glyph toggles, as Norm treats them all alike: a
		// quotation written ”…” is paired and checked like “…” or "…".
		mark := r == '“' || r == '”' || r == '"'
		isOpen := mark && !in
		isClose := mark && in
		switch {
		case in && isClose:
			q := strings.TrimSpace(Norm(cur.String()))
			cur.Reset()
			in = false
			if Words(q) >= MinQuoteWords {
				spans = append(spans, Span{Line: qLine, Text: q, Para: para})
			}
		case !in && isOpen:
			in, qLine = true, line
		case in:
			cur.WriteRune(r)
		}
	}
	if in {
		open = append(open, Span{Line: qLine, Text: strings.TrimSpace(Norm(cur.String())), Para: para})
	}
	return spans, open
}

func dedupe(s []Span) []Span {
	seen := map[string]bool{}
	var out []Span
	for _, x := range s {
		if !seen[x.Text] {
			seen[x.Text] = true
			out = append(out, x)
		}
	}
	return out
}

// CiteResult is one checked quotation.
type CiteResult struct {
	Quote  string
	Line   int
	Found  bool
	Open   bool   // opened and never closed in its paragraph: always a failure
	Where  string // corpus name it was found in
	Review string // non-empty when it matched only after a footnote number was ignored
	Hidden bool   // inside markup the gate does not read as prose
}

// hasLoose is Has against each source with bare one- or two-digit numbers
// between words removed, the way PDF extraction leaves footnote markers. It is
// tried only after Has fails, and never by Has itself, so a finding's
// Verified bit keeps the strict rule.
func (c *Corpus) hasLoose(q string) (string, bool) {
	parts, ok := QuoteParts(q)
	if !ok {
		return "", false
	}
	for i, t := range c.texts {
		l := t
		for footnoteRe.MatchString(l) {
			l = footnoteRe.ReplaceAllString(l, " ")
		}
		if l != t && matchParts(l, parts, 0, -1) {
			return c.names[i], true
		}
	}
	return "", false
}

// Cite checks every quotation in doc against the corpus.
func (c *Corpus) Cite(doc string) []CiteResult {
	spans, open := Spans(doc)
	var res []CiteResult
	for _, u := range open {
		res = append(res, CiteResult{Quote: u.Text, Line: u.Line, Open: true, Hidden: u.Hidden})
	}
	for _, s := range spans {
		w, ok := c.Has(s.Text)
		r := CiteResult{Quote: s.Text, Line: s.Line, Found: ok, Where: w, Hidden: s.Hidden}
		if !ok {
			if w, ok := c.hasLoose(s.Text); ok {
				r.Found, r.Where, r.Review = true, w, "a footnote number in the source text was ignored; review it"
			}
		}
		if s.Hidden && r.Found && r.Review == "" {
			// a sourced quotation inside markup is harmless; only a failure is reported
			continue
		}
		res = append(res, r)
	}
	return res
}

var citeRes = []*regexp.Regexp{
	regexp.MustCompile(`\b\d{1,4}\s+[A-Z][A-Za-z.]{1,12}\s+\d{1,4}\b`),             // reporter: 123 F.3d 456
	regexp.MustCompile(`C\.?\s?R\.?\s?S\.?\s*§?\s*[\d\-.]+\d`),                     // Colorado Revised Statutes
	regexp.MustCompile(`\b\d+\s+U\.?\s?S\.?\s?C\.?\s*§?\s*[\d\-]+`),                // U.S. Code
	regexp.MustCompile(`\b\d+\s+C\.?\s?F\.?\s?R\.?\s*(?:§|[Pp]art)?\s*[\d.\-]+\d`), // Code of Federal Regulations
	regexp.MustCompile(`\b[A-Z][A-Za-z'.\-]+\s+v\.\s+[A-Z][A-Za-z'.\-]+`),          // case name
}

// Citations lists the legal citations in doc's prose. They are never
// certified: each needs a check against the primary source.
func Citations(doc string) []string {
	prose, _ := StripNonProse(doc)
	seen := map[string]bool{}
	var out []string
	for _, re := range citeRes {
		for _, m := range re.FindAllString(prose, -1) {
			if m = strings.TrimSpace(m); !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	sort.Strings(out)
	return out
}
