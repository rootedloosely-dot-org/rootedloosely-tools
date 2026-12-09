// Package polgraph turns a policy document (plain text, e.g. `pdftotext -layout`
// output) into a DIRECTED graph of who can do what to whom:
//
//	doc → section → provision (paragraph) → sentence evidence
//	actor -REL-> provision/term   (holds_authority, determines, recommends, notifies, …)
//	provision -exempts-> term     (carve-outs: "does not constitute surveillance")
//	provision -references-> section
//
// Every edge carries the verbatim sentence and its doc:line anchor, so a finding
// built on the graph can be checked against the source (see Cite).
//
// Nothing here is specific to one city: the actor lexicon is data (Lexicon), and
// a replicating group can pass its own.
package polgraph

import (
	"fmt"
	"regexp"
	"strings"
)

// Line is one source line with its 1-based number.
type Line struct {
	N    int
	Text string
}

// Section is a numbered top-level heading ("5. Review, Approval…") or the
// Definitions block.
type Section struct {
	ID       string // sec:<doc>/<num-or-slug>
	Num      string
	Title    string
	StartLn  int
	Children []*Provision
	// Defect is set when the document itself numbers this section wrongly
	// (a repeated or out-of-order number). The ID gets a suffix so nothing collides.
	Defect string
}

// Provision is one paragraph (or bullet), under an optional subheading.
type Provision struct {
	ID         string // prov:<doc>/<sec>/<k>
	Section    *Section
	Subheading string
	StartLn    int
	EndLn      int
	Text       string // whitespace-normalised paragraph text
	Sentences  []Sentence
	Bullet     bool
}

// Sentence is the unit of evidence.
type Sentence struct {
	Text string
	Ln   int // line the sentence starts on
}

// Doc is one parsed document.
type Doc struct {
	Slug     string
	Title    string
	Path     string
	Lines    []Line
	Sections []*Section
}

var (
	pageNumRe  = regexp.MustCompile(`^\s*\d{1,3}\s*$`)
	tocRe      = regexp.MustCompile(`\.{6,}\s*\d+\s*$`)
	sectionRe  = regexp.MustCompile(`^(\d{1,2})\.\s+([A-Z][^.]{2,90})$`)
	bulletRe   = regexp.MustCompile(`^[•\-\*]\s+`)
	numItemRe  = regexp.MustCompile(`^\d\.\s+[A-Z][a-z]+:`) // "1. Compliance: …" is a list item, not a section
	sentenceRe = regexp.MustCompile(`([.;:])\s+([A-Z(“"])`)
	wsRe       = regexp.MustCompile(`\s+`)
)

// Norm collapses whitespace and normalises typographic quotes/dashes so that a
// quote copied from a PDF viewer still matches.
func Norm(s string) string {
	r := strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "–", "-", "—", "-", " ", " ", "­", "")
	return strings.TrimSpace(wsRe.ReplaceAllString(r.Replace(s), " "))
}

// Parse splits raw text into sections and provisions.
func Parse(slug, path, raw string) *Doc {
	d := &Doc{Slug: slug, Path: path}
	for i, t := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		d.Lines = append(d.Lines, Line{N: i + 1, Text: strings.TrimRight(t, " \t\f")})
	}
	cur := &Section{ID: fmt.Sprintf("sec:%s/front", slug), Num: "0", Title: "Front matter", StartLn: 1}
	d.Sections = append(d.Sections, cur)
	var para []Line
	sub := ""
	inDefs := false

	flush := func(bullet bool) {
		if len(para) == 0 {
			return
		}
		p := &Provision{Section: cur, Subheading: sub, StartLn: para[0].N, EndLn: para[len(para)-1].N, Bullet: bullet}
		var parts []string
		for _, l := range para {
			parts = append(parts, strings.TrimSpace(l.Text))
		}
		p.Text = Norm(strings.Join(parts, " "))
		p.Sentences = splitSentences(para)
		p.ID = fmt.Sprintf("prov:%s/%s/%d", slug, strings.TrimPrefix(cur.ID, "sec:"+slug+"/"), len(cur.Children)+1)
		cur.Children = append(cur.Children, p)
		para = nil
	}

	lines := d.Lines
	for i := 0; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i].Text)
		if t == "" || pageNumRe.MatchString(t) || tocRe.MatchString(t) {
			// Page breaks split paragraphs in pdftotext output; only a blank
			// line that is NOT followed by a lower-case continuation ends one.
			if t == "" && len(para) > 0 {
				if nx := nextNonBlank(lines, i); nx >= 0 && startsLower(lines[nx].Text) {
					continue
				}
				flush(false)
			}
			continue
		}
		if d.Title == "" && i < 6 && strings.ToUpper(t) == t {
			d.Title = strings.TrimSpace(d.Title + " " + t)
		}
		if m := sectionRe.FindStringSubmatch(t); m != nil && !numItemRe.MatchString(t) {
			flush(false)
			cur = &Section{Num: m[1], Title: strings.TrimSpace(m[2]), StartLn: lines[i].N}
			cur.ID = fmt.Sprintf("sec:%s/%s", slug, m[1])
			prevNum := 0
			for _, s := range d.Sections {
				if s.Num == m[1] {
					cur.Defect = "repeated section number " + m[1]
					cur.ID = fmt.Sprintf("sec:%s/%s-at-%d", slug, m[1], lines[i].N)
				}
				fmt.Sscanf(s.Num, "%d", &prevNum)
			}
			var n int
			fmt.Sscanf(m[1], "%d", &n)
			if cur.Defect == "" && prevNum > 0 && n != prevNum+1 {
				cur.Defect = fmt.Sprintf("out of order: %d follows %d", n, prevNum)
			}
			d.Sections = append(d.Sections, cur)
			sub, inDefs = "", false
			continue
		}
		if t == "Definitions" {
			flush(false)
			cur = &Section{Num: "defs", Title: "Definitions", StartLn: lines[i].N, ID: fmt.Sprintf("sec:%s/defs", slug)}
			d.Sections = append(d.Sections, cur)
			sub, inDefs = "", true
			continue
		}
		if bulletRe.MatchString(t) {
			flush(false)
			para = []Line{{N: lines[i].N, Text: bulletRe.ReplaceAllString(t, "")}}
			// bullet continuation lines are indented
			for i+1 < len(lines) && strings.HasPrefix(lines[i+1].Text, "    ") && !bulletRe.MatchString(strings.TrimSpace(lines[i+1].Text)) && strings.TrimSpace(lines[i+1].Text) != "" {
				i++
				para = append(para, Line{N: lines[i].N, Text: strings.TrimSpace(lines[i].Text)})
			}
			flush(true)
			continue
		}
		if isSubheading(t, para, inDefs) {
			flush(false)
			sub = strings.TrimSuffix(t, ".")
			continue
		}
		// "City Council. The City Council provides…" — inline subheading.
		if len(para) == 0 && sub == "" {
			if k := strings.Index(t, ". "); k > 0 && k < 40 && isTitle(t[:k]) {
				sub = t[:k]
			}
		}
		para = append(para, Line{N: lines[i].N, Text: t})
		if strings.HasSuffix(t, ":") && !inDefs {
			// a lead-in to bullets ends its own provision
			flush(false)
		}
	}
	flush(false)
	return d
}

func nextNonBlank(ls []Line, i int) int {
	for j := i + 1; j < len(ls); j++ {
		t := strings.TrimSpace(ls[j].Text)
		if t != "" && !pageNumRe.MatchString(t) {
			return j
		}
	}
	return -1
}

func startsLower(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && s[0] >= 'a' && s[0] <= 'z'
}

func isTitle(s string) bool {
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for _, w := range strings.Fields(s) {
		if len(w) > 3 && w[0] >= 'a' && w[0] <= 'z' {
			return false
		}
	}
	return true
}

// A subheading is a short, unpunctuated, title-ish line that starts a block.
func isSubheading(t string, para []Line, inDefs bool) bool {
	if len(t) > 70 || strings.HasSuffix(t, ".") && !inDefs || strings.HasSuffix(t, ",") || strings.HasSuffix(t, ";") {
		return false
	}
	if len(para) > 0 {
		last := strings.TrimSpace(para[len(para)-1].Text)
		if !strings.HasSuffix(last, ".") && !strings.HasSuffix(last, ":") {
			return false
		}
	}
	if inDefs {
		return isTitle(strings.Trim(t, `"“”()`)) || strings.Contains(t, "(“PII”)")
	}
	return isTitle(t)
}

func splitSentences(para []Line) []Sentence {
	// Build the joined text while remembering which line each byte came from.
	var b strings.Builder
	var lnAt []int
	for _, l := range para {
		s := strings.TrimSpace(l.Text) + " "
		for range s {
			lnAt = append(lnAt, l.N)
		}
		b.WriteString(s)
	}
	text := []rune(b.String())
	var out []Sentence
	start := 0
	str := string(text)
	locs := sentenceRe.FindAllStringSubmatchIndex(str, -1)
	runeIdx := func(byteOff int) int { return len([]rune(str[:byteOff])) }
	for _, m := range locs {
		end := runeIdx(m[3]) // include the punctuation
		if seg := Norm(string(text[start:end])); seg != "" {
			out = append(out, Sentence{Text: seg, Ln: lnAt[min(start, len(lnAt)-1)]})
		}
		start = runeIdx(m[4])
	}
	if seg := Norm(string(text[start:])); seg != "" {
		out = append(out, Sentence{Text: seg, Ln: lnAt[min(start, len(lnAt)-1)]})
	}
	return out
}
