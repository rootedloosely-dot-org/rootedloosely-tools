// deck renders a marp-flavoured markdown source to a self-contained HTML
// slideshow and a one-page printable handout, with no Node and no Python.
//
//	deck -in talk.md [-out-dir DIR] [-handout handout.md] [-title T] [-max-grade 8]
//
// The deck prints one slide per landscape page; the handout prints as a single
// portrait page. Fonts are the system stack, so nothing is fetched at render
// time. An optional -max-grade refuses (exit 1) a handout that reads above the
// given Flesch-Kincaid grade, so a plain-language draft cannot ship as jargon.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// splitList splits a comma-separated flag, dropping blanks.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// forVariant keeps slides that are common (no variant) plus this variant's own.
func forVariant(d *Doc, v string) []Slide {
	var out []Slide
	for _, s := range d.Slides {
		if s.Variant == "" || s.Variant == v {
			out = append(out, s)
		}
	}
	return out
}

func die(code int, msg string) {
	fmt.Fprintln(os.Stderr, "deck: "+msg)
	os.Exit(code)
}

func main() {
	in := flag.String("in", "", "deck markdown (marp-flavoured)")
	outDir := flag.String("out-dir", "", "output directory (default: next to -in)")
	hands := flag.String("handout", "", "one-page handout markdown")
	title := flag.String("title", "", "document title (default: frontmatter title, else file name)")
	maxGrade := flag.Float64("max-grade", 0, "refuse if the handout reads above this grade level (0 = off)")
	variantsFlag := flag.String("variants", "", "comma-separated variant names; writes <out-dir>/<name>/deck.html for each, keeping common slides")
	fonts := flag.String("fonts", os.ExpandEnv("$HOME/AntiGH/car-piggy/web/dist/fonts"), "car-piggy font directory (woff2); 'none' for system fonts")
	flag.Parse()

	if *in == "" {
		die(2, "usage: deck -in talk.md [-out-dir DIR] [-handout handout.md] [-title T] [-max-grade 8]")
	}
	src, err := os.ReadFile(*in)
	if err != nil {
		die(2, "read "+*in+": "+err.Error())
	}
	d := parseDoc(string(src))

	t := *title
	if t == "" {
		t = d.Meta["title"]
	}
	if t == "" {
		t = strings.TrimSuffix(filepath.Base(*in), filepath.Ext(*in))
	}

	dir := *outDir
	if dir == "" {
		dir = filepath.Dir(*in)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		die(2, "mkdir "+dir+": "+err.Error())
	}

	fontCSS, ferr := loadFonts(*fonts)
	if ferr != nil {
		die(2, ferr.Error())
	}

	variants := splitList(*variantsFlag)
	if len(variants) == 0 {
		deckPath := filepath.Join(dir, "deck.html")
		if err := os.WriteFile(deckPath, []byte(deckHTML(d, t, fontCSS)), 0o644); err != nil {
			die(2, "write "+deckPath+": "+err.Error())
		}
		fmt.Fprintf(os.Stderr, "deck: %d slides -> %s\n", len(d.Slides), deckPath)
	} else {
		for _, v := range variants {
			vd := &Doc{Meta: d.Meta, Slides: forVariant(d, v)}
			sub := filepath.Join(dir, v)
			if err := os.MkdirAll(sub, 0o755); err != nil {
				die(2, "mkdir "+sub+": "+err.Error())
			}
			p := filepath.Join(sub, "deck.html")
			if err := os.WriteFile(p, []byte(deckHTML(vd, t, fontCSS)), 0o644); err != nil {
				die(2, "write "+p+": "+err.Error())
			}
			fmt.Fprintf(os.Stderr, "deck: %d slides (variant %s) -> %s\n", len(vd.Slides), v, p)
		}
	}

	if *hands == "" {
		return
	}
	hs, err := os.ReadFile(*hands)
	if err != nil {
		die(2, "read "+*hands+": "+err.Error())
	}
	h := parseDoc(string(hs))
	grade := fkGrade(handoutText(h))
	if *maxGrade > 0 && grade > *maxGrade {
		die(1, fmt.Sprintf("handout reads at grade %.1f, above -max-grade %.1f; handout not written", grade, *maxGrade))
	}
	handPath := filepath.Join(dir, "handout.html")
	if err := os.WriteFile(handPath, []byte(handoutHTML(h, t, fontCSS)), 0o644); err != nil {
		die(2, "write "+handPath+": "+err.Error())
	}
	fmt.Fprintf(os.Stderr, "handout: grade %.1f (est.) -> %s\n", grade, handPath)
}
