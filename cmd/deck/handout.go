package main

import (
	"fmt"
	"html"
	"strings"
	"unicode"
)

// handoutHTML renders a single page: it stands alone, in plain language,
// instead of being a print-out of the slides.
func handoutHTML(d *Doc, title, fontCSS string) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">")
	fmt.Fprintf(&b, "<title>%s</title><style>%s%s</style></head><body>", html.EscapeString(title), fontCSS, handoutCSS)
	b.WriteString("<div class=\"page\">")
	for _, s := range d.Slides {
		b.WriteString(renderBlocks(s))
	}
	if stamp := deckStamp(d); stamp != "" {
		fmt.Fprintf(&b, "<p class=\"stamp\">%s</p>", html.EscapeString(stamp))
	}
	b.WriteString("</div></body></html>\n")
	return b.String()
}

// handoutText flattens the blocks to prose, for the readability check.
func handoutText(d *Doc) string {
	var b strings.Builder
	for _, s := range d.Slides {
		for _, blk := range s.Blocks {
			b.WriteString(plain(blk.Text))
			b.WriteByte(' ')
			for _, it := range blk.Items {
				b.WriteString(plain(it))
				b.WriteString(". ")
			}
			for _, h := range blk.Head {
				b.WriteString(plain(h))
				b.WriteByte(' ')
			}
			for _, r := range blk.Rows {
				for _, c := range r {
					b.WriteString(plain(c))
					b.WriteByte(' ')
				}
			}
		}
	}
	return b.String()
}

// fkGrade estimates the Flesch-Kincaid grade level. An estimate only: it
// counts vowel groups, not real syllables, so treat it as a smell test.
func fkGrade(text string) float64 {
	var words, sentences, syllables int
	for _, tok := range strings.Fields(text) {
		letters := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || r == '\'' || r == '-' {
				return r
			}
			if r == '.' || r == '!' || r == '?' {
				sentences++
			}
			return ' '
		}, tok)
		letters = strings.TrimSpace(letters)
		if letters == "" {
			continue
		}
		words++
		syllables += countSyllables(letters)
	}
	if sentences == 0 {
		sentences = 1
	}
	if words == 0 {
		return 0
	}
	return 0.39*float64(words)/float64(sentences) + 11.8*float64(syllables)/float64(words) - 15.59
}

func countSyllables(w string) int {
	w = strings.ToLower(w)
	count, prevVowel := 0, false
	for _, r := range w {
		v := strings.ContainsRune("aeiouy", r)
		if v && !prevVowel {
			count++
		}
		prevVowel = v
	}
	if strings.HasSuffix(w, "e") && count > 1 {
		count--
	}
	if count == 0 {
		count = 1
	}
	return count
}
