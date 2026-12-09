package graph

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Encode renders the graph exactly as Save writes it.
func (g *Graph) Encode() ([]byte, error) {
	g.normalize()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// StampPath records the sha256 of the graph.json the last build wrote.
func StampPath(graphPath string) string { return graphPath + ".built-sha256" }

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// ErrHandEdited means graph.json no longer matches what the last build wrote,
// so rebuilding from fragments would silently discard those edits.
var ErrHandEdited = errors.New("graph.json was edited after the last build")

// CheckRebuild reports ErrHandEdited when overwriting graphPath with next
// would discard edits no fragment carries. A missing graph.json is fine. With
// no stamp yet, the current file must equal next byte for byte.
func CheckRebuild(graphPath string, next []byte) error {
	cur, err := os.ReadFile(graphPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if bytes.Equal(cur, next) {
		return nil
	}
	st, err := os.ReadFile(StampPath(graphPath))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: no build stamp and graph.json differs from the fragments' build", ErrHandEdited)
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(st)) != sum(cur) {
		return fmt.Errorf("%w: sha256 %s, last build wrote %s", ErrHandEdited, sum(cur)[:12], strings.TrimSpace(string(st))[:min(12, len(strings.TrimSpace(string(st))))])
	}
	return nil
}

// WriteStamp records b as the bytes the build wrote to graphPath.
func WriteStamp(graphPath string, b []byte) error {
	return os.WriteFile(StampPath(graphPath), []byte(sum(b)+"\n"), 0o600)
}
