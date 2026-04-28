// Package code holds the file-editing tools used by the coder profile.
// All path-taking tools share a Workspace value that enforces a root
// boundary — no tool in this package may touch paths outside that root.
package code

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Workspace is a filesystem boundary. All paths handed to a code tool are
// resolved against the root; anything that would resolve outside the root
// (including via symlinks or "..") is refused.
type Workspace struct {
	root string
}

// NewWorkspace returns a Workspace rooted at the given absolute path.
// The root is canonicalized via filepath.EvalSymlinks so symlink-to-outside
// checks compare apples to apples.
func NewWorkspace(root string) (Workspace, error) {
	if root == "" {
		return Workspace{}, errors.New("workspace: root must not be empty")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return Workspace{}, fmt.Errorf("workspace abs %q: %w", root, err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return Workspace{}, fmt.Errorf("workspace eval %q: %w", abs, err)
	}
	return Workspace{root: resolved}, nil
}

// Root returns the canonicalized root path.
func (w Workspace) Root() string { return w.root }

// Resolve returns the cleaned absolute path for p, where p may be relative
// (joined to root) or absolute (must be inside root). Symlinks are followed
// and the final path is re-checked against root.
func (w Workspace) Resolve(p string) (string, error) {
	if p == "" {
		return "", errors.New("workspace: path must not be empty")
	}

	target := p
	if !filepath.IsAbs(target) {
		target = filepath.Join(w.root, target)
	}
	target = filepath.Clean(target)

	// Re-check after joining: a "../" inside p could escape the root.
	if !w.contains(target) {
		return "", fmt.Errorf("workspace: path %q escapes root %q", p, w.root)
	}

	// EvalSymlinks fails on non-existing leaf paths. Walk back to the
	// deepest existing ancestor, evaluate that, and re-join the missing tail.
	resolved, err := evalExisting(target)
	if err != nil {
		return "", fmt.Errorf("workspace: resolve %q: %w", p, err)
	}
	if !w.contains(resolved) {
		return "", fmt.Errorf("workspace: path %q resolves outside root %q", p, w.root)
	}
	return resolved, nil
}

func (w Workspace) contains(p string) bool {
	rel, err := filepath.Rel(w.root, p)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return !strings.HasPrefix(rel, "..")
}

// evalExisting resolves symlinks for the longest existing prefix of p
// and re-joins the missing tail.
func evalExisting(p string) (string, error) {
	parts := []string{}
	cur := p
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			final := filepath.Join(append([]string{real}, reverse(parts)...)...)
			return filepath.Clean(final), nil
		}
		dir, base := filepath.Split(cur)
		if dir == "" || dir == "/" {
			return p, nil
		}
		parts = append(parts, base)
		cur = filepath.Clean(dir)
	}
}

func reverse(s []string) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[len(s)-1-i] = v
	}
	return out
}
