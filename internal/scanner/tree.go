// Package scanner reads Markdown documentation and OpenSpec changes from disk.
package scanner

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var excludedDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	".next":        true,
}

// IsExcludedDir reports whether a directory name is never scanned.
func IsExcludedDir(name string) bool { return excludedDirs[name] }

// IsMarkdown reports whether the file name has a Markdown extension.
func IsMarkdown(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".md")
}

// Node is a directory or Markdown file in the navigation tree.
type Node struct {
	Name     string  `json:"name"`
	Path     string  `json:"path"` // slash-separated, relative to the root
	Dir      bool    `json:"dir"`
	Children []*Node `json:"children,omitempty"`
}

// Tree returns the Markdown files under root. Directories without any
// Markdown file are omitted, and unreadable entries are skipped.
func Tree(root string) (*Node, error) {
	if _, err := os.ReadDir(root); err != nil {
		return nil, err
	}
	top := &Node{Name: filepath.Base(root), Dir: true}
	top.Children = readTree(root, "")
	return top, nil
}

func readTree(root, rel string) []*Node {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil
	}
	var nodes []*Node
	for _, e := range entries {
		name := e.Name()
		p := name
		if rel != "" {
			p = rel + "/" + name
		}
		switch {
		case e.IsDir():
			if IsExcludedDir(name) {
				continue
			}
			if children := readTree(root, p); len(children) > 0 {
				nodes = append(nodes, &Node{Name: name, Path: p, Dir: true, Children: children})
			}
		case IsMarkdown(name):
			// Symlinks are listed only when they resolve to a servable file.
			if e.Type()&fs.ModeSymlink != 0 {
				if _, err := Resolve(root, p); err != nil {
					continue
				}
			}
			nodes = append(nodes, &Node{Name: name, Path: p})
		}
	}
	slices.SortStableFunc(nodes, func(a, b *Node) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return nodes
}
