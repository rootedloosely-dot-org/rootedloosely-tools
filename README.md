# rootedloosely tools

The tooling half of the [rootedloosely](https://rootedloosely.org) framework, extracted
so other groups can use it without the instance's content. Every command is plain Go
with no third-party modules; each builds with `go build ./cmd/<name>`.

## What is here

| command | job |
|---|---|
| `cmd/cag` | builds the context-augmented graph of an effort (mission, pillars, epics, tiers, slices, roles, resources, risks) and ranks every node by maximum impact for least effort. A CSV of projects becomes a graph; owner cells that name a person become steward roles and the name is dropped. `templates/seed.json` is a generic starting point. |
| `cmd/polgraph` | ingests policy text into a directed authority graph — who decides, who is only notified, what is carved out — and gates quotations against the source: quotes paired within a paragraph, an unclosed quote fails, code, comments and link targets are not prose. |
| `cmd/palette` | derives a page's colour tokens from a design-system spec, choosing chart colours at the palette's own neon lightness and chroma at the hue farthest from the marks already used (for typical and colour-blind vision), and auditing text contrast and mark separation. `templates/palette/` carries two worked specs. |
| `cmd/slopgate` | fails a push when public-facing prose does not pass `isitslop`. The binary is external: install it and put it on `PATH`. The surface list in `main.go` names this framework's layout — adjust it for your own. |
| `cmd/deck` | renders marp-flavoured markdown to one self-contained HTML deck. Fonts are optional (`-fonts none` falls back to the system stack). |

## Build

```sh
go build ./cmd/cag ./cmd/polgraph ./cmd/palette ./cmd/slopgate ./cmd/deck
```

## Licence

AGPL-3.0. The text templates in this repository are CC BY-SA 4.0.

This is a copy, kept in step with the private framework repository; issues and changes
belong upstream there.
