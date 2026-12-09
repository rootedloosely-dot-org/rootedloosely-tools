package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fake judges by content: SLOP -> 1, SHORT -> could-not-judge on length unless the body holds
// two SHORT markers (a bundle), BROKEN -> exit 2 with no JSON, anything else clean.
func fake(name string, body []byte) (judgement, error) {
	s := string(body)
	switch {
	case strings.Contains(s, "SLOP"):
		return judgement{code: 1, rep: report{Verdict: "slop", Score: 9}}, nil
	case strings.Contains(s, "BROKEN"):
		return judgement{code: 2, stderr: "isitslop: boom"}, nil
	case strings.Count(s, "SHORT") == 1:
		jd := judgement{code: 2, rep: report{Verdict: "could-not-judge"}}
		jd.rep.Metrics.Words = 40
		return jd, nil
	}
	return judgement{code: 0, rep: report{Verdict: "clean"}}, nil
}

func run(groups map[string][]doc) (int, string) {
	var out, errw bytes.Buffer
	code := gate(groups, fake, &out, &errw)
	return code, out.String() + errw.String()
}

func TestGate(t *testing.T) {
	cases := []struct {
		name   string
		groups map[string][]doc
		want   int
		say    string
	}{
		{"clean passes", map[string][]doc{"docs": {{"README.md", []byte("fine prose")}}}, 0, "ok README.md"},
		{"slop blocks", map[string][]doc{"docs": {{"README.md", []byte("fine")}, {"CHARTER.md", []byte("SLOP")}}}, 1, "FAIL CHARTER.md"},
		{"exit 2 that is not length blocks", map[string][]doc{"docs": {{"README.md", []byte("BROKEN")}}}, 1, "could not judge"},
		{"short files pass inside their surface", map[string][]doc{"mynp": {{"a.html", []byte("SHORT")}, {"b.html", []byte("SHORT")}}}, 0, "read together"},
		{"a short file alone in its surface blocks", map[string][]doc{"mynp": {{"a.html", []byte("SHORT")}}}, 1, "FAIL mynp surface"},
		{"slop in the bundle blocks", map[string][]doc{"mynp": {{"a.html", []byte("SHORT")}, {"b.html", []byte("SHORT SLOP")}}}, 1, "FAIL b.html"},
		{"bundles never mix file types", map[string][]doc{"docs": {{"T.md", []byte("SHORT")}, {"x.html", []byte("SHORT")}}}, 1, "FAIL docs surface"},
		{"nothing matched blocks", map[string][]doc{}, 1, "no public files matched"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, say := run(c.groups)
			if got != c.want || !strings.Contains(say, c.say) {
				t.Fatalf("exit %d want %d; output:\n%s", got, c.want, say)
			}
		})
	}
}

func TestSurfaces(t *testing.T) {
	want := map[string]string{
		"README.md": "docs", "CHARTER.md": "docs", "TRADEMARK.md": "docs", "worker/README.md": "docs",
		"apps/mynp/pages/used.html": "mynp", "templates/deck/sample-handout.md": "handouts",
		"apps/mynp/vendor/sigil-core/README.md": "", "docs/access-model.md": "", "templates/deck/sample.md": "",
	}
	for p, w := range want {
		got := ""
		for _, s := range surfaces {
			if s.match(p) {
				got = s.name
				break
			}
		}
		if got != w {
			t.Errorf("%s: surface %q want %q", p, got, w)
		}
	}
}

// The runner against a stub binary: exit codes and JSON come through, garbage output is an error.
func TestRunner(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "isitslop")
	script := "#!/bin/sh\nf=$2\nif grep -q SLOP \"$f\"; then echo '{\"verdict\":\"slop\",\"score\":7}'; exit 1; fi\n" +
		"if grep -q JUNK \"$f\"; then echo nope; exit 0; fi\necho '{\"verdict\":\"clean\",\"score\":1}'\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	j := runner(stub, dir)
	if jd, err := j("a.md", []byte("SLOP")); err != nil || jd.code != 1 || jd.rep.Verdict != "slop" {
		t.Fatalf("slop: %+v %v", jd, err)
	}
	if jd, err := j("a.md", []byte("ok")); err != nil || jd.code != 0 || jd.rep.Verdict != "clean" {
		t.Fatalf("clean: %+v %v", jd, err)
	}
	if _, err := j("a.md", []byte("JUNK")); err == nil {
		t.Fatal("non-JSON output was accepted")
	}
}
