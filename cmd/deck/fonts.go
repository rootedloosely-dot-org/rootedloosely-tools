package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// loadFonts inlines car-piggy's own woff2 files (EB Garamond, Karla, JetBrains
// Mono, SIL OFL 1.1) as @font-face data URIs, so the deck is self-contained and
// fetches nothing at render time. Mirrors cmd/explainer: the repo carries no
// binaries and the fonts stay the design system's. dir == "" or "none" skips
// the fonts and falls back to the CSS system stack.
func loadFonts(dir string) (string, error) {
	if dir == "" || dir == "none" {
		return "", nil
	}
	var b strings.Builder
	for _, f := range []struct{ fam, file, weight, fallback string }{
		{"EB Garamond", "eb-garamond-latin", "400", "src:local('Georgia');size-adjust:118.6629%;ascent-override:84.8623%;descent-override:25.1132%;line-gap-override:0%"},
		{"EB Garamond", "eb-garamond-latin-700", "700", ""},
		{"EB Garamond", "eb-garamond-latin-italic", "400;font-style:italic", ""},
		{"Karla", "karla-latin", "400", "src:local('Arial');size-adjust:118.3264%;ascent-override:77.4975%;descent-override:21.2970%;line-gap-override:0%"},
		{"Karla", "karla-latin-700", "700", ""},
		{"Karla", "karla-latin-italic", "400;font-style:italic", ""},
		{"JetBrains Mono", "jetbrains-mono-latin", "400", "src:local('Courier New');size-adjust:99.9837%;ascent-override:102.0166%;descent-override:30.0049%;line-gap-override:0%"},
		{"JetBrains Mono", "jetbrains-mono-latin-700", "700", ""},
	} {
		raw, err := os.ReadFile(filepath.Join(dir, f.file+".woff2"))
		if err != nil {
			return "", fmt.Errorf("font %s: %w (pass -fonts <car-piggy>/web/dist/fonts, or -fonts none)", f.file, err)
		}
		fmt.Fprintf(&b, "@font-face{font-family:'%s';font-weight:%s;font-display:swap;src:url(data:font/woff2;base64,%s) format('woff2')}\n",
			f.fam, f.weight, base64.StdEncoding.EncodeToString(raw))
		if f.fallback != "" {
			fmt.Fprintf(&b, "@font-face{font-family:'%s Fallback';%s}\n", f.fam, f.fallback)
		}
	}
	return b.String(), nil
}
