// A deliberate markdown subset: enough for a marp-flavoured deck and a
// one-page handout, and nothing more. No external parser, no Node, no Python.
package main

import (
	"html"
	"regexp"
	"strings"
)

// Doc is a parsed source: optional frontmatter plus a list of slides. A
// handout is a Doc with exactly one slide.
type Doc struct {
	Meta   map[string]string
	Slides []Slide
}

// Slide is one panel. Class comes from a <!-- _class: name --> directive and
// Variant from <!-- _variant: name -->, which the -variants build filter uses.
type Slide struct {
	Class   string
	Variant string
	Blocks  []Block
}

// Block kinds: h1..h4, p, ul, quote, table.
type Block struct {
	Kind  string
	Text  string
	Items []string
	Head  []string
	Rows  [][]string
}

// parseDoc reads an optional frontmatter block, then splits slides on lines of
// three dashes.
func parseDoc(src string) *Doc {
	d := &Doc{Meta: map[string]string{}}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	i := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i = 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				i++
				break
			}
			if k, v, ok := strings.Cut(lines[i], ":"); ok {
				d.Meta[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	var cur []string
	for ; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			d.Slides = append(d.Slides, parseSlide(cur))
			cur = nil
			continue
		}
		cur = append(cur, lines[i])
	}
	d.Slides = append(d.Slides, parseSlide(cur))
	return d
}

var dirRe = regexp.MustCompile(`^<!--\s*_([a-z]+):\s*([a-z0-9-]+)\s*-->$`)

// directive reads a slide-level <!-- _key: value --> marker (class, variant).
func directive(line string) (key, val string, ok bool) {
	m := dirRe.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func heading(line string) (kind, text string, ok bool) {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n == 0 || n > 4 || n >= len(line) || line[n] != ' ' {
		return "", "", false
	}
	return "h" + string(rune('0'+n)), strings.TrimSpace(line[n+1:]), true
}

func parseSlide(lines []string) Slide {
	var s Slide
	var kind string
	var text, items []string
	var rows [][]string

	flush := func() {
		switch kind {
		case "p":
			if t := strings.TrimSpace(strings.Join(text, " ")); t != "" {
				s.Blocks = append(s.Blocks, Block{Kind: "p", Text: t})
			}
		case "quote":
			if t := strings.TrimSpace(strings.Join(text, " ")); t != "" {
				s.Blocks = append(s.Blocks, Block{Kind: "quote", Text: t})
			}
		case "ul", "ol":
			if len(items) > 0 {
				s.Blocks = append(s.Blocks, Block{Kind: kind, Items: items})
			}
		case "table":
			if len(rows) > 0 {
				b := Block{Kind: "table", Head: rows[0]}
				rest := rows[1:]
				if len(rest) > 0 && isSepRow(rest[0]) {
					rest = rest[1:]
				}
				b.Rows = rest
				s.Blocks = append(s.Blocks, b)
			}
		}
		kind, text, items, rows = "", nil, nil, nil
	}

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			flush()
			continue
		}
		if k, v, ok := directive(line); ok {
			flush()
			switch k {
			case "class":
				s.Class = v
			case "variant":
				s.Variant = v
			}
			continue
		}
		if h, t, ok := heading(line); ok {
			flush()
			s.Blocks = append(s.Blocks, Block{Kind: h, Text: t})
			continue
		}
		switch {
		case strings.HasPrefix(line, "|"):
			if kind != "table" {
				flush()
				kind = "table"
			}
			rows = append(rows, tableCells(line))
		case strings.HasPrefix(line, ">"):
			if kind != "quote" {
				flush()
				kind = "quote"
			}
			text = append(text, strings.TrimSpace(strings.TrimPrefix(line, ">")))
		case strings.HasPrefix(line, "- "), strings.HasPrefix(line, "* "):
			if kind != "ul" {
				flush()
				kind = "ul"
			}
			items = append(items, strings.TrimSpace(line[2:]))
		case orderedItem(line) != "":
			if kind != "ol" {
				flush()
				kind = "ol"
			}
			items = append(items, orderedItem(line))
		default:
			if kind != "p" {
				flush()
				kind = "p"
			}
			text = append(text, line)
		}
	}
	flush()
	return s
}

var olRe = regexp.MustCompile(`^\d+\.\s+(.*)$`)

// orderedItem returns the text of a "1. item" line, or "".
func orderedItem(line string) string {
	if m := olRe.FindStringSubmatch(line); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func tableCells(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func isSepRow(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if strings.Trim(c, "-: ") != "" {
			return false
		}
	}
	return true
}

var (
	strongRe = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	emRe     = regexp.MustCompile(`\*([^*]+)\*`)
)

// inline renders a line of markdown to HTML: code spans, **strong**, *em*.
func inline(s string) string {
	parts := strings.Split(s, "`")
	var b strings.Builder
	for i, p := range parts {
		if i%2 == 1 {
			b.WriteString("<code>" + html.EscapeString(p) + "</code>")
			continue
		}
		e := html.EscapeString(p)
		e = strongRe.ReplaceAllString(e, "<strong>$1</strong>")
		e = emRe.ReplaceAllString(e, "<em>$1</em>")
		b.WriteString(e)
	}
	return b.String()
}

// plain strips inline markers, for readability scoring and meta.
func plain(s string) string {
	s = strings.ReplaceAll(s, "`", "")
	s = strongRe.ReplaceAllString(s, "$1")
	s = emRe.ReplaceAllString(s, "$1")
	return s
}
