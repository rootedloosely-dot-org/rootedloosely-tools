// cag — build and query the project's context-augmented graph.
//
//	cag ingest-csv <file.csv> [fragment-name]   CSV → data/fragments/<name>.json
//	cag build [-force]                          templates/seed.json + data/fragments/*.json → data/graph.json
//	                                            (refuses if graph.json was edited since the last build)
//	cag validate [file]                         structural check (default data/graph.json)
//	cag report                                  data/graph.json → data/reports/milf.md
//	cag stats
//
// Data dir: $ROOTEDLOOSELY_DATA_DIR, else $XDG_DATA_HOME/rootedloosely, else
// ~/.local/share/rootedloosely — deliberately OUTSIDE the repo tree, so instance
// data is never one `git add -f` away from a remote.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rootedloosely-dot-org/rootedloosely-tools/internal/graph"
)

func main() {
	if len(os.Args) < 2 {
		die(2, "usage: cag ingest-csv|build|validate|check-fragment|report|stats")
	}
	warnIfGateMissing()
	switch os.Args[1] {
	case "ingest-csv":
		ingest()
	case "build":
		build()
	case "validate":
		p := filepath.Join(dataDir(), "graph.json")
		if len(os.Args) > 2 {
			p = os.Args[2]
		}
		g, err := graph.Load(p)
		if err != nil {
			die(2, err.Error())
		}
		validateOrDie(g, p)
		fmt.Fprintf(os.Stderr, "cag: %s valid (%d nodes, %d edges)\n", p, len(g.Nodes), len(g.Edges))
	case "check-fragment":
		// Validate one fragment against the current built graph, in isolation
		// (other fragments being written concurrently are not read).
		if len(os.Args) < 3 {
			die(2, "usage: cag check-fragment <file>")
		}
		base := mustLoad(filepath.Join(dataDir(), "graph.json"))
		fg, err := graph.Load(os.Args[2])
		if err != nil {
			die(1, "fragment unreadable (unknown field or bad JSON?): "+err.Error())
		}
		base.Merge(fg, filepath.Base(os.Args[2]), func(f string, a ...any) { fmt.Fprintf(os.Stderr, "cag: "+f+"\n", a...) })
		validateOrDie(base, os.Args[2])
		fmt.Fprintf(os.Stderr, "cag: fragment OK (%d nodes, %d edges)\n", len(fg.Nodes), len(fg.Edges))
	case "report":
		g := mustLoad(filepath.Join(dataDir(), "graph.json"))
		dir := filepath.Join(dataDir(), "reports")
		must(os.MkdirAll(dir, 0o700))
		p := filepath.Join(dir, "milf.md")
		must(os.WriteFile(p, []byte(g.Report()), 0o600))
		fmt.Fprintln(os.Stderr, "cag: wrote", p)
	case "stats":
		g := mustLoad(filepath.Join(dataDir(), "graph.json"))
		c := map[string]int{}
		scored := 0
		for _, n := range g.Nodes {
			c[n.Type]++
			if n.MILF != nil {
				scored++
			}
		}
		var ks []string
		for k := range c {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for _, k := range ks {
			fmt.Printf("%-11s %d\n", k, c[k])
		}
		fmt.Printf("edges       %d\nscored      %d\n", len(g.Edges), scored)
	default:
		die(2, "unknown command "+os.Args[1])
	}
}

func die(code int, msg string) {
	fmt.Fprintln(os.Stderr, "cag: ERROR", msg)
	os.Exit(code)
}

func must(err error) {
	if err != nil {
		die(2, err.Error())
	}
}

func mustLoad(p string) *graph.Graph {
	g, err := graph.Load(p)
	if err != nil {
		die(2, err.Error())
	}
	return g
}

func validateOrDie(g *graph.Graph, label string) {
	if errs := g.Validate(); len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "cag: INVALID", label+":", e)
		}
		die(1, fmt.Sprintf("%d validation error(s) in %s", len(errs), label))
	}
}

// warnIfGateMissing: a fresh clone does not run .githooks until configured, so
// a replicating group could commit data unguarded. Say so on every run.
func warnIfGateMissing() {
	if hp, err := exec.Command("git", "config", "--get", "core.hooksPath").Output(); err == nil && strings.TrimSpace(string(hp)) == ".githooks" {
		return
	}
	common, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err == nil {
		ok := true
		for _, h := range []string{"pre-commit", "pre-push"} {
			b, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(common)), "hooks", h))
			if err != nil || !strings.Contains(string(b), ".githooks/"+h) {
				ok = false
			}
		}
		if ok {
			return
		}
	}
	fmt.Fprintln(os.Stderr, "cag: WARNING data-boundary gate NOT installed in this clone — run: .githooks/install")
}

func repoRoot() string {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		die(2, "not in a git checkout: "+err.Error())
	}
	return strings.TrimSpace(string(out))
}

func dataDir() string {
	if d := os.Getenv("ROOTEDLOOSELY_DATA_DIR"); d != "" {
		return d
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			die(2, "cannot resolve home dir (set ROOTEDLOOSELY_DATA_DIR): "+err.Error())
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "rootedloosely")
}

func ingest() {
	if len(os.Args) < 3 {
		die(2, "usage: cag ingest-csv <file.csv> [fragment-name]")
	}
	name := "10-csv-projects"
	if len(os.Args) > 3 {
		name = os.Args[3]
	}
	f, err := os.Open(os.Args[2])
	must(err)
	defer f.Close()
	g, err := graph.IngestProjectsCSV(f, "csv:"+graph.Slug(strings.TrimSuffix(filepath.Base(os.Args[2]), filepath.Ext(os.Args[2]))))
	must(err)
	dir := filepath.Join(dataDir(), "fragments")
	must(os.MkdirAll(dir, 0o700))
	p := filepath.Join(dir, name+".json")
	must(g.Save(p))
	fmt.Fprintf(os.Stderr, "cag: ingested %d nodes, %d edges → %s\n", len(g.Nodes), len(g.Edges), p)
}

func build() {
	seed := filepath.Join(repoRoot(), "templates", "seed.json")
	g := mustLoad(seed)
	frags, err := filepath.Glob(filepath.Join(dataDir(), "fragments", "*.json"))
	must(err)
	sort.Strings(frags)
	logf := func(f string, a ...any) { fmt.Fprintf(os.Stderr, "cag: "+f+"\n", a...) }
	for _, p := range frags {
		fg, err := graph.Load(p)
		if err != nil {
			die(1, "fragment unreadable: "+err.Error())
		}
		g.Merge(fg, filepath.Base(p), logf)
	}
	validateOrDie(g, "merged graph")
	out := filepath.Join(dataDir(), "graph.json")
	b, err := g.Encode()
	must(err)
	force := len(os.Args) > 2 && os.Args[2] == "-force"
	if err := graph.CheckRebuild(out, b); err != nil {
		if !force {
			die(1, err.Error()+". Move those edits into a fragment (diff graph.json against a build into a scratch ROOTEDLOOSELY_DATA_DIR), or run `cag build -force` to discard them.")
		}
		fmt.Fprintf(os.Stderr, "cag: WARNING -force: %v; discarding those edits\n", err)
	}
	must(g.Save(out))
	must(graph.WriteStamp(out, b))
	fmt.Fprintf(os.Stderr, "cag: built %s from seed + %d fragment(s): %d nodes, %d edges\n", out, len(frags), len(g.Nodes), len(g.Edges))
}
