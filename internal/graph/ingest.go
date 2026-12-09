package graph

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// Known spelling slips corrected at ingest; every correction is recorded on the
// node (attrs.ingest_corrections) so the raw sheet stays recoverable.
var corrections = []struct{ from, to string }{
	{"Suveillance", "Surveillance"}, {"surviellence", "surveillance"},
	{"gaurantees", "guarantees"}, {"APLR", "ALPR"},
	{"with everyone can access", "that everyone can access"},
}

func correct(s string) (string, []string) {
	var did []string
	for _, c := range corrections {
		if strings.Contains(s, c.from) {
			s = strings.ReplaceAll(s, c.from, c.to)
			did = append(did, c.from+"→"+c.to)
		}
	}
	return strings.TrimSpace(s), did
}

// IngestProjectsCSV turns the projects sheet (Project Name, Category,
// Description, Owner, Resources) into a fragment.
//
// Owner handling (roles, not names): if the owner string matches the host of
// the row's resource URL it is an external ORG and becomes an org node; any
// other non-empty owner is a PERSON — the name is discarded and the epic gets
// a filled steward role instead.
func IngestProjectsCSV(r io.Reader, sourceTag string) (*Graph, error) {
	rows, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("csv has no data rows")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, need := range []string{"project name", "category", "description", "owner", "resources"} {
		if _, ok := col[need]; !ok {
			return nil, fmt.Errorf("csv missing column %q", need)
		}
	}
	g := &Graph{Version: 1}
	have := map[string]bool{}
	addNode := func(n Node) {
		if !have[n.ID] {
			have[n.ID] = true
			g.Nodes = append(g.Nodes, n)
		}
	}
	edge := func(f, rel, t string) { g.Edges = append(g.Edges, Edge{From: f, Rel: rel, To: t}) }

	for i, row := range rows[1:] {
		get := func(k string) string {
			if j := col[k]; j < len(row) {
				return strings.TrimSpace(row[j])
			}
			return ""
		}
		src := fmt.Sprintf("%s:row-%d", sourceTag, i+2)
		name, c1 := correct(get("project name"))
		if name == "" {
			continue
		}
		desc, c2 := correct(get("description"))
		cat := get("category")
		pillar := "pillar:unsorted"
		pillarLabel := "Unsorted (needs triage)"
		if cat != "" {
			pillar = "pillar:" + Slug(cat)
			pillarLabel = cat
		}
		addNode(Node{ID: pillar, Type: "pillar", Label: pillarLabel, Sources: []string{sourceTag}})
		if !have["edge:"+pillar] {
			have["edge:"+pillar] = true
			edge(pillar, "part_of", "mission:root")
		}

		slug := Slug(name)
		eid := "epic:" + slug
		ep := Node{ID: eid, Type: "epic", Label: name, Summary: desc, Status: "idea", Sources: []string{src}, Attrs: map[string]any{}}
		if cs := append(c1, c2...); len(cs) > 0 {
			ep.Attrs["ingest_corrections"] = cs
		}
		edge(eid, "part_of", pillar)

		res := get("resources")
		var host string
		if res != "" {
			ep.URLs = []string{res}
			if u, err := url.Parse(res); err == nil && u.Host != "" {
				host = strings.TrimPrefix(strings.ToLower(u.Host), "www.")
			}
		}
		owner := get("owner")
		ownerKey := Slug(strings.TrimRight(owner, "?"))
		ownerKey = strings.ReplaceAll(ownerKey, "-", "")
		switch {
		case owner == "":
			ep.Attrs["open_roles"] = []string{"steward"}
		case host != "" && ownerKey != "" && strings.Contains(strings.ReplaceAll(host, "-", ""), ownerKey):
			oid := "org:" + Slug(owner)
			addNode(Node{ID: oid, Type: "org", Label: owner, URLs: []string{res}, Sources: []string{src},
				Attrs: map[string]any{"relationship": "already leading this effort"}})
			edge(eid, "led_by", oid)
			ep.Status = "active"
		default:
			rid := "role:" + slug + "-steward"
			addNode(Node{ID: rid, Type: "role", Label: name + " steward", Sources: []string{src},
				Attrs: map[string]any{"filled": true, "tentative": strings.HasSuffix(owner, "?")}})
			edge(eid, "stewarded_by", rid)
			edge(rid, "is_a", "role:steward")
			ep.Status = "active"
		}
		if res != "" && host != "" {
			rid := "resource:" + Slug(host)
			addNode(Node{ID: rid, Type: "resource", Label: host, URLs: []string{res}, Sources: []string{src}})
			edge(eid, "references", rid)
		}
		if len(ep.Attrs) == 0 {
			ep.Attrs = nil
		}
		addNode(ep)
	}
	return g, nil
}
