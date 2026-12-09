// slopgate fails when rootedloosely's public-facing prose does not pass isitslop.
//
//	slopgate -rev <sha>                 tracked public surfaces as they are at that commit (pre-push)
//	slopgate -name site <file>...       files on disk judged as one surface (site/fire.sh, on site/dist)
//
// isitslop exits 0 for clean or borderline, 1 for slop, 2 when it cannot judge. Every 2 fails,
// with one exception: a file too short to judge alone (isitslop's could-not-judge on word count)
// is judged again inside its surface, all same-type files concatenated, and that bundle must
// pass. Short auth pages and a short TRADEMARK.md can never pass alone; read together they can.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type surface struct {
	name  string
	match func(p string) bool
}

// surfaces are the tracked files a reader outside the project sees: the repo's public docs,
// the mynp sign-in pages the Worker serves, and the printed handouts. site/dist is built, not
// tracked, so site/fire.sh gates it with -name.
var surfaces = []surface{
	{"docs", func(p string) bool {
		if strings.HasPrefix(p, "apps/mynp/vendor/") {
			return false
		}
		return p == "CHARTER.md" || p == "TRADEMARK.md" || path.Base(p) == "README.md"
	}},
	{"mynp", func(p string) bool { ok, _ := path.Match("apps/mynp/pages/*.html", p); return ok }},
	{"handouts", func(p string) bool { ok, _ := path.Match("templates/deck/*handout*.md", p); return ok }},
}

type doc struct {
	name string
	body []byte
}

type report struct {
	Verdict string  `json:"verdict"`
	Score   float64 `json:"score"`
	Note    string  `json:"note"`
	Metrics struct {
		Words int `json:"words"`
	} `json:"metrics"`
}

type judgement struct {
	code   int
	rep    report
	stderr string
}

type judge func(name string, body []byte) (judgement, error)

func main() {
	rev := flag.String("rev", "", "judge the tracked public surfaces at this commit")
	name := flag.String("name", "", "judge the files given as arguments as one surface with this name")
	bin := flag.String("isitslop", "isitslop", "isitslop binary")
	flag.Parse()
	if (*rev == "") == (*name == "") {
		fmt.Fprintln(os.Stderr, "slopgate: ERROR give exactly one of -rev or -name")
		os.Exit(2)
	}
	if _, err := exec.LookPath(*bin); err != nil {
		fmt.Fprintf(os.Stderr, "slopgate: ERROR %s is not on PATH (root-roons isitslop) — refusing\n", *bin)
		os.Exit(2)
	}
	tmp, err := os.MkdirTemp("", "slopgate-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "slopgate: ERROR temp dir: "+err.Error())
		os.Exit(2)
	}
	defer os.RemoveAll(tmp)
	j := runner(*bin, tmp)

	groups := map[string][]doc{}
	if *rev != "" {
		groups, err = tracked(*rev)
	} else {
		groups[*name], err = onDisk(flag.Args())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "slopgate: ERROR "+err.Error())
		os.Exit(2)
	}
	os.Exit(gate(groups, j, os.Stdout, os.Stderr))
}

func tracked(rev string) (map[string][]doc, error) {
	out, err := exec.Command("git", "ls-tree", "-r", "--name-only", "-z", rev).Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s: %w", rev, err)
	}
	groups := map[string][]doc{}
	for _, p := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		for _, s := range surfaces {
			if !s.match(p) {
				continue
			}
			body, err := exec.Command("git", "show", rev+":"+p).Output()
			if err != nil {
				return nil, fmt.Errorf("git show %s:%s: %w", rev, p, err)
			}
			groups[s.name] = append(groups[s.name], doc{p, body})
			break
		}
	}
	return groups, nil
}

func onDisk(files []string) ([]doc, error) {
	if len(files) == 0 {
		return nil, errors.New("-name given with no files: an empty surface is a broken build, not a pass")
	}
	var docs []doc
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		docs = append(docs, doc{f, body})
	}
	return docs, nil
}

func runner(bin, tmp string) judge {
	n := 0
	return func(name string, body []byte) (judgement, error) {
		n++
		f := filepath.Join(tmp, fmt.Sprintf("%d%s", n, filepath.Ext(name)))
		if err := os.WriteFile(f, body, 0o600); err != nil {
			return judgement{}, err
		}
		cmd := exec.Command(bin, "--json", f)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else if err != nil {
			return judgement{}, err
		}
		jd := judgement{code: code, stderr: strings.TrimSpace(stderr.String())}
		if stdout.Len() > 0 {
			if err := json.Unmarshal(stdout.Bytes(), &jd.rep); err != nil {
				return judgement{}, fmt.Errorf("isitslop output for %s is not JSON: %w", name, err)
			}
		}
		return jd, nil
	}
}

// tooShort is isitslop's word-count refusal, the only exit 2 a bundle may answer.
func tooShort(jd judgement) bool {
	return jd.code == 2 && jd.rep.Verdict == "could-not-judge" && jd.rep.Metrics.Words > 0 && jd.rep.Metrics.Words < 150
}

func gate(groups map[string][]doc, j judge, out, errw io.Writer) int {
	names := make([]string, 0, len(groups))
	for n := range groups {
		names = append(names, n)
	}
	sort.Strings(names)
	failed, judged := 0, 0
	fail := func(format string, a ...any) {
		failed++
		fmt.Fprintf(errw, "slopgate: FAIL "+format+"\n", a...)
	}
	for _, sname := range names {
		short := map[string][]doc{}
		for _, d := range groups[sname] {
			judged++
			jd, err := j(d.name, d.body)
			switch {
			case err != nil:
				fail("%s: %v", d.name, err)
			case jd.code == 0:
				fmt.Fprintf(out, "slopgate: ok %s (%s, %.1f)\n", d.name, jd.rep.Verdict, jd.rep.Score)
			case jd.code == 1:
				fail("%s: %s (score %.1f) — run `isitslop %s` for the findings", d.name, jd.rep.Verdict, jd.rep.Score, d.name)
			case tooShort(jd):
				ext := filepath.Ext(d.name)
				short[ext] = append(short[ext], d)
			default:
				fail("%s: isitslop could not judge it (exit %d): %s%s", d.name, jd.code, jd.rep.Note, jd.stderr)
			}
		}
		exts := make([]string, 0, len(short))
		for e := range short {
			exts = append(exts, e)
		}
		sort.Strings(exts)
		for _, ext := range exts {
			var bundle bytes.Buffer
			var members []string
			for _, d := range groups[sname] {
				if filepath.Ext(d.name) != ext {
					continue
				}
				bundle.Write(d.body)
				bundle.WriteString("\n\n")
				members = append(members, d.name)
			}
			label := fmt.Sprintf("%s surface (%d %s files, read together: too short to judge alone: %s)", sname, len(members), ext, names0(short[ext]))
			jd, err := j(sname+ext, bundle.Bytes())
			switch {
			case err != nil:
				fail("%s: %v", label, err)
			case jd.code == 0:
				fmt.Fprintf(out, "slopgate: ok %s (%s, %.1f)\n", label, jd.rep.Verdict, jd.rep.Score)
			case jd.code == 1:
				fail("%s: %s (score %.1f)", label, jd.rep.Verdict, jd.rep.Score)
			default:
				fail("%s: isitslop could not judge it (exit %d): %s%s", label, jd.code, jd.rep.Note, jd.stderr)
			}
		}
	}
	if judged == 0 {
		fail("no public files matched: a surface list that matches nothing is a broken gate")
	}
	if failed > 0 {
		fmt.Fprintf(errw, "slopgate: %d public text(s) failed isitslop — refusing\n", failed)
		return 1
	}
	return 0
}

func names0(ds []doc) string {
	n := make([]string, len(ds))
	for i, d := range ds {
		n[i] = d.name
	}
	return strings.Join(n, ", ")
}
