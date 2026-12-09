package graph

import (
	"strings"
	"testing"
)

func base() *Graph {
	return &Graph{Version: 1, Nodes: []Node{
		{ID: "mission:root", Type: "mission", Label: "m"},
		{ID: "pillar:p", Type: "pillar", Label: "p"},
		{ID: "epic:e", Type: "epic", Label: "e", MILF: &MILF{Impact: 4, Effort: 2, Confidence: "med"}},
	}, Edges: []Edge{
		{From: "pillar:p", Rel: "part_of", To: "mission:root"},
		{From: "epic:e", Rel: "part_of", To: "pillar:p"},
	}}
}

func hasErr(errs []string, sub string) bool {
	for _, e := range errs {
		if strings.Contains(e, sub) {
			return true
		}
	}
	return false
}

func TestValidBaseline(t *testing.T) {
	if errs := base().Validate(); len(errs) != 0 {
		t.Fatalf("baseline should be valid: %v", errs)
	}
}

func TestRoleCarryingNameRefused(t *testing.T) {
	g := base()
	g.Nodes = append(g.Nodes, Node{ID: "role:r", Type: "role", Label: "r", Attrs: map[string]any{"name": "x"}})
	if !hasErr(g.Validate(), "roles are seats") {
		t.Fatal("role with a name attr must be refused")
	}
}

func TestStructuralFailures(t *testing.T) {
	cases := map[string]func(g *Graph){
		"orphan":         func(g *Graph) { g.Nodes = append(g.Nodes, Node{ID: "slice:e/s", Type: "slice", Label: "s"}) },
		"missing to":     func(g *Graph) { g.Edges = append(g.Edges, Edge{From: "epic:e", Rel: "enables", To: "epic:nope"}) },
		"unknown rel":    func(g *Graph) { g.Edges = append(g.Edges, Edge{From: "epic:e", Rel: "likes", To: "pillar:p"}) },
		"id prefix":      func(g *Graph) { g.Nodes = append(g.Nodes, Node{ID: "epic:x", Type: "org", Label: "x"}) },
		"impact/effort":  func(g *Graph) { g.Nodes[2].MILF.Impact = 9 },
		"confidence":     func(g *Graph) { g.Nodes[2].MILF.Confidence = "sure" },
		"cycle":          func(g *Graph) { g.Edges = append(g.Edges, Edge{From: "pillar:p", Rel: "part_of", To: "epic:e"}) },
		"duplicate node": func(g *Graph) { g.Nodes = append(g.Nodes, g.Nodes[1]) },
	}
	for want, mut := range cases {
		g := base()
		mut(g)
		if errs := g.Validate(); !hasErr(errs, want) {
			t.Errorf("%s: expected error, got %v", want, errs)
		}
	}
}

func TestScoreComputedNotTrusted(t *testing.T) {
	g := base()
	g.Nodes[2].MILF.Score = 99
	g.normalize()
	for _, n := range g.Nodes {
		if n.ID == "epic:e" && n.MILF.Score != 2 {
			t.Fatalf("score must be impact/effort = 2, got %+v", n.MILF)
		}
	}
}

func TestIngestDropsPersonNamesKeepsOrgs(t *testing.T) {
	csv := "Project Name,Category,Description,Owner,Resources\n" +
		"Alpha,Local Power,Desc,Zelda?,https://alpha.example\n" +
		"Beta,Regulation,Desc,Beta Org,https://www.betaorg.example/\n" +
		"Gamma,,Suveillance stuff,,\n"
	g, err := IngestProjectsCSV(strings.NewReader(csv), "csv:t")
	if err != nil {
		t.Fatal(err)
	}
	blob := ""
	for _, n := range g.Nodes {
		blob += n.ID + n.Label + n.Summary + "|"
		for k, v := range n.Attrs {
			blob += k + "=" + strings.Trim(strings.ReplaceAll(strings.TrimSpace(strings.ToLower(toS(v))), " ", ""), "") + "|"
		}
	}
	if strings.Contains(strings.ToLower(blob), "zelda") {
		t.Fatal("person name leaked into graph")
	}
	for _, id := range []string{"role:alpha-steward", "org:beta-org", "epic:gamma", "pillar:unsorted"} {
		if !strings.Contains(blob, id) {
			t.Errorf("expected %s", id)
		}
	}
	if !strings.Contains(blob, "Surveillance stuff") {
		t.Error("spelling correction not applied")
	}
}

func toS(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []string:
		return strings.Join(x, ",")
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	return ""
}
