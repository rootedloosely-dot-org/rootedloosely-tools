// polgraph — ingest policy documents into a directed authority graph, and gate
// findings that quote them.
//
//	polgraph build -o <graph.json> [-md <authority.md>] [-dot <file.dot>] [-lexicon lex.json] [-policy <slug>] <slug>=<file.txt> ...
//	polgraph cite [-allow-review] <findings.md|json> <corpus-file> [<corpus-file> ...]
//
// Exit codes: 0 ok, 1 refused (cite found an unsourced or unclosed quote), 2
// could not run. cite also prints REVIEW lines (matched only once a PDF
// footnote number was ignored; these fail unless -allow-review) and the legal
// citations to check by hand.
// A cite run that checked zero quotes exits 2: a gate that measured nothing
// never passes.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rootedloosely-dot-org/rootedloosely-tools/internal/polgraph"
)

func main() {
	if len(os.Args) < 2 {
		die(2, "usage: polgraph build|cite ...")
	}
	switch os.Args[1] {
	case "build":
		build(os.Args[2:])
	case "cite":
		cite(os.Args[2:])
	default:
		die(2, "unknown command "+os.Args[1])
	}
}

func build(args []string) {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	out := fs.String("o", "", "graph json output (required)")
	md := fs.String("md", "", "authority map markdown output")
	dot := fs.String("dot", "", "graphviz output")
	lexPath := fs.String("lexicon", "", "actor lexicon json (default: council-manager city)")
	pol := fs.String("policy", "", "slug of the controlling policy (others are subordinate to it)")
	must(fs.Parse(args))
	if *out == "" || fs.NArg() == 0 {
		die(2, "build: -o and at least one <slug>=<file> required")
	}
	lex := polgraph.DefaultLexicon
	if *lexPath != "" {
		raw, err := os.ReadFile(*lexPath)
		must(err)
		lex = polgraph.Lexicon{}
		must(json.Unmarshal(raw, &lex))
	}
	var docs []*polgraph.Doc
	for _, a := range fs.Args() {
		slug, path, ok := strings.Cut(a, "=")
		if !ok {
			die(2, "build: expected <slug>=<file>, got "+a)
		}
		raw, err := os.ReadFile(path)
		must(err)
		d := polgraph.Parse(slug, path, string(raw))
		if len(d.Sections) < 2 {
			die(2, fmt.Sprintf("build: %s parsed into %d section(s); refusing to emit an empty graph", path, len(d.Sections)))
		}
		docs = append(docs, d)
	}
	if *pol == "" {
		*pol = docs[0].Slug
	}
	g := polgraph.Build(docs, lex, *pol)
	writeJSON(*out, g)
	if *md != "" {
		must(os.WriteFile(*md, []byte(g.Markdown()), 0o644))
	}
	if *dot != "" {
		must(os.WriteFile(*dot, []byte(g.DOT()), 0o644))
	}
	n := map[string]int{}
	for _, x := range g.Nodes {
		n[x.Type]++
	}
	fmt.Fprintf(os.Stderr, "polgraph: %d nodes %v, %d edges → %s\n", len(g.Nodes), n, len(g.Edges), *out)
}

func cite(args []string) {
	allowReview := false
	if len(args) > 0 && args[0] == "-allow-review" {
		allowReview, args = true, args[1:]
	}
	if len(args) < 2 {
		die(2, "usage: polgraph cite [-allow-review] <findings> <corpus-file>...")
	}
	doc, err := os.ReadFile(args[0])
	must(err)
	if strings.HasSuffix(strings.ToLower(args[0]), ".json") && !json.Valid(doc) {
		die(2, "cite: "+args[0]+" is not valid JSON; a findings file that does not parse is never read as prose")
	}
	var c polgraph.Corpus
	for _, p := range args[1:] {
		raw, err := os.ReadFile(p)
		must(err)
		c.Add(filepath.Base(p), string(raw))
	}
	res := c.Cite(string(doc))
	if len(res) == 0 {
		die(2, "cite: no 4+ word quotes found in "+args[0]+" — measured nothing, not a pass")
	}
	bad, review := 0, 0
	for _, r := range res {
		switch {
		case r.Open && r.Hidden:
			bad++
			fmt.Printf("UNCLOSED   %s  \"%s\"  (inside markup; opened and never closed in its region)\n", at(r.Line), clip(r.Quote, 70))
		case r.Open:
			bad++
			fmt.Printf("UNCLOSED   %s  \"%s\"  (opened and never closed in its paragraph)\n", at(r.Line), clip(r.Quote, 70))
		case !r.Found && r.Hidden:
			bad++
			fmt.Printf("UNSOURCED  %s  \"%s\"  (inside markup the gate does not read as prose; unsourced, so it fails anyway)\n", at(r.Line), r.Quote)
		case !r.Found:
			bad++
			fmt.Printf("UNSOURCED  %s  \"%s\"\n", at(r.Line), r.Quote)
		case r.Review != "":
			review++
			fmt.Printf("REVIEW     %s  \"%s\"  %s: %s\n", at(r.Line), r.Quote, r.Where, r.Review)
		}
	}
	if cs := polgraph.Citations(string(doc)); len(cs) > 0 {
		fmt.Printf("CITATIONS (%d) need a primary-source check (not counted as failures):\n", len(cs))
		for _, x := range cs {
			fmt.Printf("  - %s\n", x)
		}
	}
	fmt.Fprintf(os.Stderr, "cite: %d quote(s), %d sourced (%d need review), %d unsourced or unclosed\n", len(res), len(res)-bad, review, bad)
	if bad > 0 {
		os.Exit(1)
	}
	// A REVIEW match differs from the source by a dropped number ("within
	// days" against "within 14 days" would match), so it fails unless a person
	// has read each one and passes -allow-review.
	if review > 0 && !allowReview {
		fmt.Fprintf(os.Stderr, "cite: %d quote(s) matched only with a number ignored; check each REVIEW line against the source, then rerun with -allow-review\n", review)
		os.Exit(1)
	}
}

// at names where a quotation sits: a line, or "json" for a JSON string value.
func at(line int) string {
	if line == 0 {
		return "json"
	}
	return fmt.Sprintf("line %d", line)
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func writeJSON(p string, v any) {
	b, err := json.MarshalIndent(v, "", " ")
	must(err)
	must(os.MkdirAll(filepath.Dir(p), 0o755))
	must(os.WriteFile(p, append(b, '\n'), 0o644))
}

func must(err error) {
	if err != nil {
		die(2, err.Error())
	}
}

func die(code int, msg string) {
	fmt.Fprintln(os.Stderr, "polgraph: ERROR "+msg)
	os.Exit(code)
}
