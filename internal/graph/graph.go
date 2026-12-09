// Package graph is the CAG (context-augmented graph) model: a directed graph of
// mission → pillars → epics → tiers (mvp/t1/t2…) → slices, plus the
// principles, roles, orgs, resources, capabilities and open questions that
// connect to them. Every rankable node may carry an MI-LF estimate.
package graph

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

var NodeTypes = map[string]bool{
	"mission": true, "principle": true, "pillar": true, "epic": true, "tier": true,
	"slice": true, "role": true, "org": true, "resource": true, "capability": true,
	"question": true, "deadline": true, "risk": true,
}

// EdgeRels: direction is always "from does REL to".
var EdgeRels = map[string]string{
	"part_of":        "child → parent in the mission tree",
	"advances":       "work → principle/mission it serves",
	"depends_on":     "x cannot start/finish without y",
	"enables":        "x makes y cheaper/possible",
	"consumes":       "x uses y's output (e.g. zoning consumes maps)",
	"stewarded_by":   "epic/slice → role currently carrying it",
	"led_by":         "epic → external org already doing it",
	"references":     "node → resource",
	"reuses":         "work → existing capability",
	"informs":        "question/resource → work it shapes",
	"blocks":         "question/risk/deadline → work it gates",
	"ally_candidate": "org → mission (potential ally)",
	"aligned_with":   "org → epic/principle (overlap)",
	"conflicts_with": "org/x → principle (tension)",
	"is_a":           "role → role class",
	"next":           "tier → following tier",
}

var idRe = regexp.MustCompile(`^([a-z]+):[a-z0-9][a-z0-9-]*(/[a-z0-9][a-z0-9-]*)*$`)

// Role nodes describe a seat, never a person. These attr keys are refused.
var forbiddenRoleAttrs = []string{"name", "person", "email", "handle", "phone", "holder", "assignee", "owner_name"}

type MILF struct {
	Impact     int     `json:"impact"`     // 1-5: people served × depth × principle fit
	Effort     int     `json:"effort"`     // 1-5: person-weeks, money, coordination
	Confidence string  `json:"confidence"` // low | med | high
	Score      float64 `json:"score"`      // computed: impact/effort (never trusted from input)
	Rationale  string  `json:"rationale,omitempty"`
}

type Node struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Label   string         `json:"label"`
	Summary string         `json:"summary,omitempty"`
	Status  string         `json:"status,omitempty"` // idea | active | blocked | done
	Tier    string         `json:"tier,omitempty"`   // for tiers/slices: mvp | t1 | t2 | t3
	MILF    *MILF          `json:"milf,omitempty"`
	URLs    []string       `json:"urls,omitempty"`
	Sources []string       `json:"sources,omitempty"` // provenance: csv:row-N, seed, research:<slice>, capability:<repo>
	Attrs   map[string]any `json:"attrs,omitempty"`
}

type Edge struct {
	From string `json:"from"`
	Rel  string `json:"rel"`
	To   string `json:"to"`
	Note string `json:"note,omitempty"`
}

type Graph struct {
	Version int    `json:"version"`
	Nodes   []Node `json:"nodes"`
	Edges   []Edge `json:"edges"`
}

func Slug(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

func Load(path string) (*Graph, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var g Graph
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&g); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &g, nil
}

// Save writes deterministically: sorted nodes/edges, no HTML escaping, stable map keys.
func (g *Graph) Save(path string) error {
	b, err := g.Encode()
	if err != nil {
		return err
	}
	// Atomic replace: concurrent readers (agents running check-fragment) never
	// see a half-written graph.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (g *Graph) normalize() {
	if g.Version == 0 {
		g.Version = 1
	}
	for i := range g.Nodes {
		if m := g.Nodes[i].MILF; m != nil && m.Effort > 0 {
			m.Score = math.Round(float64(m.Impact)/float64(m.Effort)*100) / 100
		}
		sort.Strings(g.Nodes[i].Sources)
	}
	sort.Slice(g.Nodes, func(i, j int) bool { return g.Nodes[i].ID < g.Nodes[j].ID })
	sort.Slice(g.Edges, func(i, j int) bool {
		a, b := g.Edges[i], g.Edges[j]
		if a.From != b.From {
			return a.From < b.From
		}
		if a.Rel != b.Rel {
			return a.Rel < b.Rel
		}
		return a.To < b.To
	})
}

// Merge folds src into g. Conflicts are reported (never silent) via the log func.
func (g *Graph) Merge(src *Graph, origin string, logf func(string, ...any)) {
	idx := map[string]int{}
	for i, n := range g.Nodes {
		idx[n.ID] = i
	}
	for _, n := range src.Nodes {
		i, ok := idx[n.ID]
		if !ok {
			g.Nodes = append(g.Nodes, n)
			idx[n.ID] = len(g.Nodes) - 1
			continue
		}
		cur := &g.Nodes[i]
		if cur.Type != n.Type {
			logf("merge %s: CONFLICT type %q vs %q from %s (kept first)", n.ID, cur.Type, n.Type, origin)
			continue
		}
		if cur.Label == "" {
			cur.Label = n.Label
		}
		if n.Summary != "" && n.Summary != cur.Summary {
			if cur.Summary != "" {
				cur.Summary += " | " + n.Summary
			} else {
				cur.Summary = n.Summary
			}
		}
		if n.Status != "" {
			cur.Status = n.Status
		}
		if n.Tier != "" {
			cur.Tier = n.Tier
		}
		if n.MILF != nil {
			if cur.MILF != nil {
				logf("merge %s: MI-LF refined by %s (%d/%d → %d/%d)", n.ID, origin, cur.MILF.Impact, cur.MILF.Effort, n.MILF.Impact, n.MILF.Effort)
			}
			cur.MILF = n.MILF
		}
		cur.URLs = union(cur.URLs, n.URLs)
		cur.Sources = union(cur.Sources, n.Sources)
		for k, v := range n.Attrs {
			if cur.Attrs == nil {
				cur.Attrs = map[string]any{}
			}
			cur.Attrs[k] = v
		}
	}
	seen := map[Edge]bool{}
	for _, e := range g.Edges {
		seen[Edge{From: e.From, Rel: e.Rel, To: e.To}] = true
	}
	for _, e := range src.Edges {
		k := Edge{From: e.From, Rel: e.Rel, To: e.To}
		if !seen[k] {
			seen[k] = true
			g.Edges = append(g.Edges, e)
		}
	}
}

func union(a, b []string) []string {
	m := map[string]bool{}
	var out []string
	for _, s := range append(append([]string{}, a...), b...) {
		if !m[s] {
			m[s] = true
			out = append(out, s)
		}
	}
	return out
}

// Validate returns every structural problem; an empty slice means publishable-shaped.
func (g *Graph) Validate() []string {
	var errs []string
	add := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }
	byID := map[string]*Node{}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if byID[n.ID] != nil {
			add("duplicate node id %s", n.ID)
		}
		byID[n.ID] = n
		m := idRe.FindStringSubmatch(n.ID)
		if m == nil {
			add("bad id %q (want type:slug[/slug])", n.ID)
		} else if m[1] != n.Type {
			add("%s: id prefix %q != type %q", n.ID, m[1], n.Type)
		}
		if !NodeTypes[n.Type] {
			add("%s: unknown type %q", n.ID, n.Type)
		}
		if strings.TrimSpace(n.Label) == "" {
			add("%s: empty label", n.ID)
		}
		if mm := n.MILF; mm != nil {
			if mm.Impact < 1 || mm.Impact > 5 || mm.Effort < 1 || mm.Effort > 5 {
				add("%s: MI-LF impact/effort must be 1..5 (got %d/%d)", n.ID, mm.Impact, mm.Effort)
			}
			switch mm.Confidence {
			case "low", "med", "high":
			default:
				add("%s: MI-LF confidence must be low|med|high (got %q)", n.ID, mm.Confidence)
			}
		}
		if n.Type == "role" {
			for _, k := range forbiddenRoleAttrs {
				if _, ok := n.Attrs[k]; ok {
					add("%s: role carries %q — roles are seats, never people", n.ID, k)
				}
			}
		}
	}
	parent := map[string][]string{}
	for _, e := range g.Edges {
		if _, ok := EdgeRels[e.Rel]; !ok {
			add("edge %s -%s-> %s: unknown rel", e.From, e.Rel, e.To)
		}
		if byID[e.From] == nil {
			add("edge %s -%s-> %s: missing from-node", e.From, e.Rel, e.To)
		}
		if byID[e.To] == nil {
			add("edge %s -%s-> %s: missing to-node", e.From, e.Rel, e.To)
		}
		if e.From == e.To {
			add("edge %s -%s-> self", e.From, e.Rel)
		}
		if e.Rel == "part_of" {
			parent[e.From] = append(parent[e.From], e.To)
		}
	}
	for _, n := range g.Nodes {
		switch n.Type {
		case "pillar", "epic", "tier", "slice":
			if len(parent[n.ID]) == 0 {
				add("%s: orphan %s (needs a part_of edge)", n.ID, n.Type)
			}
		}
	}
	// part_of must be acyclic
	state := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		if state[id] == 1 {
			return true
		}
		if state[id] == 2 {
			return false
		}
		state[id] = 1
		for _, p := range parent[id] {
			if visit(p) {
				return true
			}
		}
		state[id] = 2
		return false
	}
	for id := range parent {
		if visit(id) {
			add("part_of cycle through %s", id)
			break
		}
	}
	sort.Strings(errs)
	return errs
}
