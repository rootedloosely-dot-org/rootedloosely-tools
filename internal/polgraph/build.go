package polgraph

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Node / Edge are the directed-graph output. Separate from internal/graph (the
// CAG of our own efforts): this graph describes THEIR document.
type Node struct {
	ID    string         `json:"id"`
	Type  string         `json:"type"` // doc | section | provision | actor | term
	Label string         `json:"label"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

type Edge struct {
	From   string `json:"from"`
	Rel    string `json:"rel"`
	To     string `json:"to"`
	Power  string `json:"power,omitempty"` // decide | voice | duty | exempt | structure
	Quote  string `json:"quote,omitempty"`
	Anchor string `json:"anchor,omitempty"` // <doc>:<line>
	// Inferred is true when no seat is named in the sentence and the subject was
	// taken from the subheading (or defaulted to "the City").
	Inferred bool `json:"inferred,omitempty"`
}

type Graph struct {
	Version int      `json:"version"`
	Docs    []string `json:"docs"`
	Nodes   []Node   `json:"nodes"`
	Edges   []Edge   `json:"edges"`
}

// Build turns parsed docs into one directed graph. Docs are cross-linked by
// "Policy Section N" references (the guidelines' habit).
func Build(docs []*Doc, lex Lexicon, policySlug string) *Graph {
	g := &Graph{Version: 1}
	seen := map[string]bool{}
	add := func(n Node) {
		if !seen[n.ID] {
			seen[n.ID] = true
			g.Nodes = append(g.Nodes, n)
		}
	}
	edgeSeen := map[string]bool{}
	link := func(e Edge) {
		k := e.From + "|" + e.Rel + "|" + e.To + "|" + e.Anchor
		if !edgeSeen[k] {
			edgeSeen[k] = true
			g.Edges = append(g.Edges, e)
		}
	}
	for _, a := range lex.Actors {
		add(Node{ID: a.ID, Type: "actor", Label: a.Label, Attrs: map[string]any{"accountability": a.Accountability}})
	}
	// Carve-outs that name no defined term exempt something from "the policy's reach".
	add(Node{ID: "term:policy-scope", Type: "term", Label: "the policy's reach (no defined term named)"})

	// Terms come from every Definitions section first, so provisions can link to them.
	type term struct{ id, label, low string }
	var terms []term
	for _, d := range docs {
		for _, s := range d.Sections {
			if s.Num != "defs" {
				continue
			}
			for _, p := range s.Children {
				if p.Subheading == "" {
					continue
				}
				lbl := strings.TrimSpace(strings.Split(p.Subheading, " (")[0])
				id := "term:" + slug(lbl)
				terms = append(terms, term{id, lbl, strings.ToLower(lbl)})
				add(Node{ID: id, Type: "term", Label: lbl, Attrs: map[string]any{"definition": p.Text}})
				link(Edge{From: p.ID, Rel: "defines", To: id, Power: "structure", Quote: first(p.Text, 240), Anchor: fmt.Sprintf("%s:%d", d.Slug, p.StartLn)})
			}
		}
	}
	// longest term first so "high-impact surveillance technology or use" beats "surveillance"
	sort.Slice(terms, func(i, j int) bool { return len(terms[i].low) > len(terms[j].low) })
	termIn := func(s string) string {
		low := strings.ToLower(s)
		for _, t := range terms {
			if strings.Contains(low, t.low) {
				return t.id
			}
		}
		return ""
	}

	for _, d := range docs {
		docID := "doc:" + d.Slug
		add(Node{ID: docID, Type: "doc", Label: d.Title, Attrs: map[string]any{"path": d.Path, "lines": len(d.Lines)}})
		g.Docs = append(g.Docs, d.Slug)
		if d.Slug != policySlug && policySlug != "" {
			link(Edge{From: docID, Rel: "subordinate_to", To: "doc:" + policySlug, Power: "structure"})
		}
		for _, s := range d.Sections {
			if len(s.Children) == 0 {
				continue
			}
			sa := map[string]any{"line": s.StartLn}
			if s.Defect != "" {
				sa["defect"] = s.Defect
			}
			add(Node{ID: s.ID, Type: "section", Label: strings.TrimSpace(s.Num + ". " + s.Title), Attrs: sa})
			link(Edge{From: s.ID, Rel: "part_of", To: docID, Power: "structure"})
			for _, p := range s.Children {
				h, which := CountHedges(p.Text)
				attrs := map[string]any{"text": p.Text, "lines": fmt.Sprintf("%d-%d", p.StartLn, p.EndLn), "hedges": h}
				if len(which) > 0 {
					attrs["hedge_words"] = which
				}
				if p.Subheading != "" {
					attrs["subheading"] = p.Subheading
				}
				lbl := p.Subheading
				if lbl == "" {
					lbl = first(p.Text, 60)
				}
				add(Node{ID: p.ID, Type: "provision", Label: lbl, Attrs: attrs})
				link(Edge{From: p.ID, Rel: "part_of", To: s.ID, Power: "structure"})

				subActor := ""
				if hs := matchActors(lex, p.Subheading); len(hs) > 0 {
					subActor = hs[0].a.ID
				}
				for _, sen := range p.Sentences {
					anchor := fmt.Sprintf("%s:%d", d.Slug, sen.Ln)
					hits := matchActors(lex, sen.Text)
					// The grammatical subject: the first named seat in the sentence
					// that is not the generic "the City"; a rule's preferred seat
					// wins when it is present.
					subjectAt := func(r Rule) (string, bool) {
						for _, h := range hits {
							if r.Prefer != "" && h.a.ID == r.Prefer {
								return h.a.ID, false
							}
						}
						for _, h := range hits {
							if h.a.ID != "actor:city" && h.a.ID != "actor:public" {
								return h.a.ID, false
							}
						}
						for _, h := range hits {
							return h.a.ID, false
						}
						if subActor != "" {
							return subActor, true
						}
						return "actor:city", true
					}
					for _, r := range Rules {
						for range r.Re.FindAllStringIndex(sen.Text, -1) {
							subj, inf := subjectAt(r)
							link(Edge{From: subj, Rel: r.Rel, To: p.ID, Power: r.Power, Quote: sen.Text, Anchor: anchor, Inferred: inf})
						}
					}
					if ExemptRe.MatchString(sen.Text) {
						to := termIn(sen.Text)
						if to == "" {
							to = "term:policy-scope"
						}
						link(Edge{From: p.ID, Rel: "exempts", To: to, Power: "exempt", Quote: sen.Text, Anchor: anchor})
					}
					if PassiveRe.MatchString(sen.Text) && len(nonCity(hits)) == 0 && subActor == "" {
						link(Edge{From: p.ID, Rel: "duty_without_owner", To: "actor:city", Power: "duty", Quote: sen.Text, Anchor: anchor, Inferred: true})
					}
					for _, m := range secRefRe.FindAllStringSubmatch(sen.Text, -1) {
						target := d.Slug
						if strings.EqualFold(strings.TrimSpace(m[1]), "policy") || d.Slug != policySlug && policySlug != "" {
							target = policySlug
						}
						link(Edge{From: p.ID, Rel: "references", To: fmt.Sprintf("sec:%s/%s", target, m[2]), Power: "structure", Quote: sen.Text, Anchor: anchor})
					}
				}
			}
		}
	}
	// drop edges whose endpoints never materialised (e.g. a reference to a section number that does not exist)
	var kept []Edge
	for _, e := range g.Edges {
		if seen[e.From] && seen[e.To] {
			kept = append(kept, e)
		} else {
			e.Rel = "dangling_" + e.Rel
			add(Node{ID: e.To, Type: "missing", Label: "referenced but absent: " + e.To})
			kept = append(kept, e)
		}
	}
	g.Edges = kept
	return g
}

func nonCity(hs []struct {
	pos int
	a   *Actor
}) []string {
	var out []string
	for _, h := range hs {
		if h.a.ID != "actor:city" && h.a.ID != "actor:public" {
			out = append(out, h.a.ID)
		}
	}
	return out
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

func first(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
