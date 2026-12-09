package polgraph

import (
	"math"
	"regexp"
	"strings"
)

// Readability is how hard a stretch of text is to read, measured, not judged.
type Readability struct {
	Words, Sentences, Syllables int
	// Grade is the Flesch-Kincaid grade level: 8 means an 8th grader can read it.
	Grade float64
	// LongWords is the share of words with 3+ syllables.
	LongWords float64
	// AvgSentence is words per sentence.
	AvgSentence float64
}

var wordRe = regexp.MustCompile(`[A-Za-z][A-Za-z'’-]*`)
var vowelRun = regexp.MustCompile(`[aeiouy]+`)

// Syllables is the usual heuristic: vowel groups, minus a silent final e,
// minimum one. Good to within a syllable on ordinary English.
func Syllables(w string) int {
	w = strings.ToLower(strings.Trim(w, "'’-"))
	if w == "" {
		return 0
	}
	n := 0
	for _, part := range strings.Split(w, "-") {
		if part == "" {
			continue
		}
		k := len(vowelRun.FindAllString(part, -1))
		if strings.HasSuffix(part, "e") && !strings.HasSuffix(part, "le") && k > 1 {
			k--
		}
		if strings.HasSuffix(part, "ed") && k > 1 && !strings.HasSuffix(part, "ted") && !strings.HasSuffix(part, "ded") {
			k--
		}
		if k < 1 {
			k = 1
		}
		n += k
	}
	return n
}

// Measure computes readability for a list of sentences.
func Measure(sentences []string) Readability {
	var r Readability
	long := 0
	for _, s := range sentences {
		ws := wordRe.FindAllString(s, -1)
		if len(ws) == 0 {
			continue
		}
		r.Sentences++
		for _, w := range ws {
			r.Words++
			sy := Syllables(w)
			r.Syllables += sy
			if sy >= 3 {
				long++
			}
		}
	}
	if r.Words == 0 || r.Sentences == 0 {
		return r
	}
	wps := float64(r.Words) / float64(r.Sentences)
	spw := float64(r.Syllables) / float64(r.Words)
	r.Grade = math.Round((0.39*wps+11.8*spw-15.59)*10) / 10
	r.LongWords = math.Round(float64(long)/float64(r.Words)*1000) / 10
	r.AvgSentence = math.Round(wps*10) / 10
	return r
}

// SectionReadability measures every section of a parsed doc.
func SectionReadability(d *Doc) map[string]Readability {
	out := map[string]Readability{}
	for _, s := range d.Sections {
		var ss []string
		for _, p := range s.Children {
			for _, x := range p.Sentences {
				ss = append(ss, x.Text)
			}
		}
		if len(ss) > 0 {
			out[s.ID] = Measure(ss)
		}
	}
	return out
}
