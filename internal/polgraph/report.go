package polgraph

import (
	"fmt"
	"sort"
	"strings"
)

// ActorPower summarises what one seat can do under the documents.
type ActorPower struct {
	ID, Label, Accountability string
	Decide, Voice, Duty       []Edge
}

// Authority groups actor-sourced edges by power class.
func (g *Graph) Authority() []ActorPower {
	byID := map[string]*ActorPower{}
	var order []string
	for _, n := range g.Nodes {
		if n.Type == "actor" {
			acc, _ := n.Attrs["accountability"].(string)
			byID[n.ID] = &ActorPower{ID: n.ID, Label: n.Label, Accountability: acc}
			order = append(order, n.ID)
		}
	}
	for _, e := range g.Edges {
		ap := byID[e.From]
		if ap == nil {
			continue
		}
		switch e.Power {
		case "decide":
			ap.Decide = append(ap.Decide, e)
		case "voice":
			ap.Voice = append(ap.Voice, e)
		case "duty":
			ap.Duty = append(ap.Duty, e)
		}
	}
	var out []ActorPower
	for _, id := range order {
		if ap := byID[id]; len(ap.Decide)+len(ap.Voice)+len(ap.Duty) > 0 {
			out = append(out, *ap)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].Decide) > len(out[j].Decide) })
	return out
}

// Edges with a given power or rel prefix.
func (g *Graph) Where(pred func(Edge) bool) []Edge {
	var out []Edge
	for _, e := range g.Edges {
		if pred(e) {
			out = append(out, e)
		}
	}
	return out
}

// HedgeBySection: total hedges and words per section, highest density first.
type SectionHedge struct {
	ID, Label       string
	Hedges, Words   int
	PerHundredWords float64
}

func (g *Graph) HedgeBySection() []SectionHedge {
	sec := map[string]*SectionHedge{}
	for _, n := range g.Nodes {
		if n.Type == "section" {
			sec[n.ID] = &SectionHedge{ID: n.ID, Label: n.Label}
		}
	}
	parent := map[string]string{}
	for _, e := range g.Edges {
		if e.Rel == "part_of" && strings.HasPrefix(e.From, "prov:") {
			parent[e.From] = e.To
		}
	}
	for _, n := range g.Nodes {
		if n.Type != "provision" {
			continue
		}
		s := sec[parent[n.ID]]
		if s == nil {
			continue
		}
		h, _ := n.Attrs["hedges"].(int)
		t, _ := n.Attrs["text"].(string)
		s.Hedges += h
		s.Words += len(strings.Fields(t))
	}
	var out []SectionHedge
	for _, s := range sec {
		if s.Words > 0 {
			s.PerHundredWords = float64(s.Hedges) * 100 / float64(s.Words)
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PerHundredWords > out[j].PerHundredWords })
	return out
}

// Markdown renders the authority map: the "who decides" answer, with every
// claim anchored to a line of the source.
func (g *Graph) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Authority map (%s)\n\n", strings.Join(g.Docs, " + "))
	fmt.Fprintf(&b, "Directed graph: %d nodes, %d edges. Every row quotes the sentence it came from (doc:line).\n\n", len(g.Nodes), len(g.Edges))
	b.WriteString("## Who holds which power\n\n| seat | accountability | decide | voice | duty |\n|---|---|---:|---:|---:|\n")
	auth := g.Authority()
	for _, a := range auth {
		fmt.Fprintf(&b, "| %s | %s | %d | %d | %d |\n", a.Label, a.Accountability, len(a.Decide), len(a.Voice), len(a.Duty))
	}
	for _, a := range auth {
		fmt.Fprintf(&b, "\n### %s (%s)\n\n", a.Label, a.Accountability)
		for _, grp := range []struct {
			name string
			es   []Edge
		}{{"decide", a.Decide}, {"voice", a.Voice}, {"duty", a.Duty}} {
			for _, e := range grp.es {
				inf := ""
				if e.Inferred {
					inf = " *(seat inferred)*"
				}
				fmt.Fprintf(&b, "- **%s** `%s` %s — \"%s\"%s\n", grp.name, e.Rel, e.Anchor, e.Quote, inf)
			}
		}
	}
	b.WriteString("\n## Carve-outs (provision -exempts-> term)\n\n")
	for _, e := range g.Where(func(e Edge) bool { return e.Rel == "exempts" }) {
		fmt.Fprintf(&b, "- `%s` → `%s` %s — \"%s\"\n", e.From, e.To, e.Anchor, e.Quote)
	}
	b.WriteString("\n## Duties with no seat named\n\n")
	for _, e := range g.Where(func(e Edge) bool { return e.Rel == "duty_without_owner" }) {
		fmt.Fprintf(&b, "- %s — \"%s\"\n", e.Anchor, e.Quote)
	}
	b.WriteString("\n## Hedge density by section (hedges per 100 words)\n\n| section | hedges | words | per 100 |\n|---|---:|---:|---:|\n")
	for _, s := range g.HedgeBySection() {
		fmt.Fprintf(&b, "| %s | %d | %d | %.1f |\n", s.Label, s.Hedges, s.Words, s.PerHundredWords)
	}
	var defects []string
	for _, n := range g.Nodes {
		if d, ok := n.Attrs["defect"].(string); ok && n.Type == "section" {
			defects = append(defects, fmt.Sprintf("- `%s` \"%s\" (line %v): %s", n.ID, n.Label, n.Attrs["line"], d))
		}
	}
	if len(defects) > 0 {
		b.WriteString("\n## Numbering defects in the source\n\n" + strings.Join(defects, "\n") + "\n")
	}
	if d := g.Where(func(e Edge) bool { return strings.HasPrefix(e.Rel, "dangling_") }); len(d) > 0 {
		b.WriteString("\n## Broken references\n\n")
		for _, e := range d {
			fmt.Fprintf(&b, "- %s → `%s` (does not exist) — \"%s\"\n", e.Anchor, e.To, e.Quote)
		}
	}
	return b.String()
}

// DOT renders the actor→provision power edges (not structure) for graphviz.
func (g *Graph) DOT() string {
	var b strings.Builder
	b.WriteString("digraph authority {\n  rankdir=LR; node [shape=box,fontname=Helvetica];\n")
	for _, n := range g.Nodes {
		if n.Type == "actor" {
			fmt.Fprintf(&b, "  %q [shape=ellipse,label=%q];\n", n.ID, n.Label)
		}
	}
	for _, e := range g.Edges {
		if e.Power == "decide" || e.Power == "voice" || e.Power == "duty" {
			fmt.Fprintf(&b, "  %q -> %q [label=%q];\n", e.From, e.To, e.Rel)
		}
	}
	b.WriteString("}\n")
	return b.String()
}
