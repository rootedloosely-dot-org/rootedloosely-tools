// palette — derive and audit a page's colour tokens from a design system.
//
//	palette -spec templates/palette/aether.json -spec templates/palette/aether-paper.json -o cmd/explainer/web/tokens.css
//	palette -spec … -o … -check   # exit 1 if the file is stale or the audit fails
//
// See internal/palette for how missing colours are derived.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/rootedloosely-dot-org/rootedloosely-tools/internal/palette"
)

func main() {
	var specs multi
	flag.Var(&specs, "spec", "palette spec json (repeatable; later specs usually scope to a theme selector)")
	out := flag.String("o", "", "css output")
	check := flag.Bool("check", false, "verify -o is current instead of writing it")
	flag.Parse()
	if len(specs) == 0 || *out == "" {
		die(2, "need -spec and -o")
	}
	css, err := palette.Build(specs, os.Stderr)
	if err != nil {
		die(1, err.Error())
	}
	if *check {
		cur, err := os.ReadFile(*out)
		if err != nil || string(cur) != css {
			die(1, *out+" is stale; rerun without -check")
		}
		fmt.Fprintln(os.Stderr, "palette: "+*out+" is current")
		return
	}
	if err := os.WriteFile(*out, []byte(css), 0o644); err != nil {
		die(2, err.Error())
	}
	fmt.Fprintln(os.Stderr, "palette: wrote "+*out)
	fmt.Print(css)
}

type multi []string

func (m *multi) String() string     { return fmt.Sprint(*m) }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func die(code int, msg string) {
	fmt.Fprintln(os.Stderr, "palette: ERROR "+msg)
	os.Exit(code)
}
