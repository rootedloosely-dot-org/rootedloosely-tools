package polgraph

import (
	"regexp"
	"sort"
	"strings"
)

// Actor is a seat named by the document. Roles, never people.
type Actor struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Patterns []string `json:"patterns"` // case-insensitive literal phrases; longest match wins
	// Accountability is how the seat answers to residents: "elected",
	// "appointed-by-elected", "appointed-by-unelected", "internal-staff",
	// "private", "public", or "unspecified".
	Accountability string `json:"accountability"`
}

// Lexicon is the actor set for a document family. DefaultLexicon fits a
// council–manager city; a replicating group may pass its own JSON.
type Lexicon struct {
	Actors []Actor `json:"actors"`
}

var DefaultLexicon = Lexicon{Actors: []Actor{
	{ID: "actor:city-council", Label: "City Council", Patterns: []string{"city council", "council"}, Accountability: "elected"},
	{ID: "actor:city-manager-designee", Label: "City Manager's designee", Patterns: []string{"city manager or designee", "city manager or a designee"}, Accountability: "appointed-by-unelected"},
	{ID: "actor:city-manager", Label: "City Manager", Patterns: []string{"city manager"}, Accountability: "appointed-by-elected"},
	{ID: "actor:trb", Label: "Technology Review Board", Patterns: []string{"technology review board", "trb"}, Accountability: "internal-staff"},
	{ID: "actor:sponsoring-department", Label: "Sponsoring department", Patterns: []string{"sponsoring department", "the department", "sponsoring city department"}, Accountability: "internal-staff"},
	{ID: "actor:technology-owner", Label: "Technology / administrative owner", Patterns: []string{"technology owner", "administrative owner", "designated owner", "the owner designated", "designate an owner"}, Accountability: "internal-staff"},
	{ID: "actor:it", Label: "IT", Patterns: []string{"it,", "consult with it", "it regarding"}, Accountability: "internal-staff"},
	{ID: "actor:purchasing", Label: "Purchasing", Patterns: []string{"purchasing,"}, Accountability: "internal-staff"},
	{ID: "actor:city-attorney", Label: "City Attorney's Office", Patterns: []string{"city attorney's office", "city attorney"}, Accountability: "appointed-by-elected"},
	{ID: "actor:vendor", Label: "Vendors / third parties", Patterns: []string{"vendors and third parties", "vendors", "vendor", "third parties", "subcontractors"}, Accountability: "private"},
	{ID: "actor:public", Label: "The public", Patterns: []string{"the public", "public and council feedback", "residents"}, Accountability: "public"},
	{ID: "actor:city", Label: "\"The City\" (no seat named)", Patterns: []string{"the city"}, Accountability: "unspecified"},
}}

// Rule maps a phrase to a directed relation from the acting seat.
type Rule struct {
	Rel   string
	Re    *regexp.Regexp
	Power string // decide | voice | duty | exempt
	// Prefer names the seat that holds this relation whenever it is mentioned
	// in the sentence (e.g. Council "receives" the report the City provides).
	Prefer string
}

func re(s string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + s) }

// Rules are ordered; every match in a sentence yields an edge.
var Rules = []Rule{
	{"final_authority", re(`retains final approval authority|has authority over|final approval`), "decide", ""},
	{"administers", re(`responsible for (the )?administration`), "decide", ""},
	{"implements", re(`responsible for implementing`), "duty", "actor:technology-owner"},
	{"may_designate", re(`may designate|will designate`), "decide", ""},
	{"may_revise", re(`may (establish or )?revise|may revise or expand`), "decide", ""},
	{"may_modify_suspend", re(`may modify, suspend, or discontinue`), "decide", ""},
	{"may_require_audit", re(`may require an independent`), "decide", ""},
	{"may_authorize_interim", re(`authorizes effective interim protections`), "decide", ""},
	{"exercises_remedies", re(`exercises the city's contractual remedies`), "decide", ""},
	{"may_approve_delegated", re(`approved under delegated authority`), "decide", ""},
	{"may_use_without_review", re(`may temporarily use`), "decide", ""},
	{"determines", re(`(will )?determines? whether`), "decide", ""},
	{"evaluates", re(`will evaluate|evaluate, as applicable|periodically evaluate`), "decide", ""},
	{"recommends", re(`may recommend|provides recommendations`), "voice", ""},
	{"notifies", re(`must notify|will provide notice|provide public notice`), "duty", ""},
	{"receives_notice", re(`receives notice|receives? .{0,40}annual reports|report to city council`), "voice", "actor:city-council"},
	{"provides_direction", re(`strategic policy direction`), "voice", "actor:city-council"},
	{"comments_nonbinding", re(`may provide comment|will inform the review|do not establish a separate public hearing or approval requirement`), "voice", "actor:public"},
	{"must_submit", re(`must submit`), "duty", ""},
	{"must_establish", re(`must establish`), "duty", ""},
	{"monitors", re(`monitors vendor compliance`), "duty", ""},
	{"must_disclose", re(`must disclose`), "duty", ""},
	{"must_not", re(`must not independently sell`), "duty", ""},
	{"develops_procedures", re(`will develop the internal workflows`), "decide", ""},
	{"maintains", re(`is responsible for maintaining`), "duty", ""},
}

// Exemptions: a provision that carves something out of the policy's reach.
var ExemptRe = re(`does not,? (by itself,? )?constitute|do not (by themselves,? )?constitute|does not (by itself )?make|do not require prior approval|does not include|is not prohibited|do not ordinarily constitute|does not automatically establish|do not constitute a material change|does not create additional|does not become|do not become|not personally identifiable surveillance data|do not establish a separate`)

// Passive obligations with no seat attached: nobody is answerable for them.
var PassiveRe = re(`\b(will be reviewed|will be evaluated|must be addressed|may be reported|must be suspended|must be limited|must be deleted|must be collected|must comply|must remain|must undergo|must receive|must be based)\b`)

// Hedges soften a duty into discretion. Counted per provision.
var Hedges = []string{
	"as appropriate", "as applicable", "appropriately", "reasonably", "reasonable",
	"may ", "should ", "when warranted", "when legally permissible", "practicable",
	"materially", "significant", "by itself", "ordinarily", "consider",
	"subject to applicable", "operational limitations", "legitimate", "balance",
	"general nature", "principal safeguards", "periodically", "in the city's interest",
}

var secRefRe = regexp.MustCompile(`(?i)(policy )?section (\d{1,2})`)

func matchActors(lex Lexicon, s string) []struct {
	pos int
	a   *Actor
} {
	low := strings.ToLower(s)
	type hit struct {
		pos, end int
		a        *Actor
	}
	var hits []hit
	for i := range lex.Actors {
		a := &lex.Actors[i]
		for _, p := range a.Patterns {
			for off := 0; ; {
				k := strings.Index(low[off:], p)
				if k < 0 {
					break
				}
				st := off + k
				// word boundary on the left
				if st == 0 || !isWord(low[st-1]) {
					hits = append(hits, hit{st, st + len(p), a})
				}
				off = st + len(p)
			}
		}
	}
	// Longest span wins on overlaps, wherever it starts: "city manager or
	// designee" beats "city manager", which beats "the city" in "The City Manager".
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].end-hits[i].pos > hits[j].end-hits[j].pos })
	var kept []hit
	for _, h := range hits {
		clash := false
		for _, k := range kept {
			if h.pos < k.end && k.pos < h.end {
				clash = true
				break
			}
		}
		if !clash {
			kept = append(kept, h)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].pos < kept[j].pos })
	var out []struct {
		pos int
		a   *Actor
	}
	for _, h := range kept {
		out = append(out, struct {
			pos int
			a   *Actor
		}{h.pos, h.a})
	}
	return out
}

func isWord(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '\''
}

func CountHedges(s string) (int, []string) {
	low := " " + strings.ToLower(s) + " "
	n := 0
	var which []string
	for _, h := range Hedges {
		if c := strings.Count(low, h); c > 0 {
			n += c
			which = append(which, strings.TrimSpace(h))
		}
	}
	return n, which
}
