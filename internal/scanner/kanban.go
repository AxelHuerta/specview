package scanner

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Status is the Kanban column of a change.
type Status string

const (
	Pending    Status = "pending"
	InProgress Status = "in_progress"
	Completed  Status = "completed"
	Archived   Status = "archived"
)

// Change is one directory under openspec/changes.
type Change struct {
	ID       string    `json:"id"`   // directory name
	Name     string    `json:"name"` // ID without the archive date prefix
	Path     string    `json:"path"` // relative to the root
	Status   Status    `json:"status"`
	Done     int       `json:"done"`
	Total    int       `json:"total"`
	Modified time.Time `json:"modified"`
	Files    []string  `json:"files"` // Markdown files, relative to Path
	Error    string    `json:"error,omitempty"`
}

// Board is the content of the Kanban view.
type Board struct {
	Exists  bool     `json:"exists"` // whether openspec/changes is present
	Changes []Change `json:"changes"`
}

var (
	taskLine   = regexp.MustCompile(`^\s*(?:>\s*)*(?:[-*+]|\d+[.)])\s+\[([ xX])\](?:\s|$)`)
	fenceLine  = regexp.MustCompile("^\\s*(`{3,}|~{3,})(.*)$")
	datePrefix = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)
)

// CountTasks counts Markdown checkboxes, ignoring those inside code fences.
func CountTasks(content string) (done, total int) {
	fence := ""
	for line := range strings.Lines(content) {
		line = strings.TrimRight(line, "\r\n")
		if m := fenceLine.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "":
				fence = m[1]
				continue
			case strings.HasPrefix(m[1], fence) && strings.TrimSpace(m[2]) == "":
				fence = ""
				continue
			}
		}
		if fence != "" {
			continue
		}
		if m := taskLine.FindStringSubmatch(line); m != nil {
			total++
			if m[1] != " " {
				done++
			}
		}
	}
	return done, total
}

func statusFor(done, total int) Status {
	switch {
	case done == 0:
		return Pending
	case done == total:
		return Completed
	default:
		return InProgress
	}
}

// Kanban scans openspec/changes and openspec/changes/archive under root.
func Kanban(root string) (Board, error) {
	board := Board{Changes: []Change{}}
	for _, group := range []struct {
		dir      string
		archived bool
	}{
		{"openspec/changes", false},
		{"openspec/changes/archive", true},
	} {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(group.dir)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return board, err
		}
		board.Exists = true
		for _, e := range entries {
			name := e.Name()
			if !e.IsDir() || strings.HasPrefix(name, ".") || IsExcludedDir(name) || (!group.archived && name == "archive") {
				continue
			}
			board.Changes = append(board.Changes, readChange(root, group.dir+"/"+name, name, group.archived))
		}
	}
	slices.SortStableFunc(board.Changes, func(a, b Change) int {
		return b.Modified.Compare(a.Modified)
	})
	return board, nil
}

func readChange(root, rel, id string, archived bool) Change {
	c := Change{ID: id, Name: id, Path: rel, Files: []string{}}
	if archived {
		if short := datePrefix.ReplaceAllString(id, ""); short != "" {
			c.Name = short
		}
	}
	dir := filepath.Join(root, filepath.FromSlash(rel))

	var dirTime time.Time
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			c.Error = "no se pudo leer parte del cambio"
			return nil
		}
		if d.IsDir() {
			if path != dir && IsExcludedDir(d.Name()) {
				return fs.SkipDir
			}
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path == dir {
				dirTime = info.ModTime()
			}
			return nil
		}
		if info.ModTime().After(c.Modified) {
			c.Modified = info.ModTime()
		}
		if IsMarkdown(d.Name()) {
			if file, err := filepath.Rel(dir, path); err == nil {
				c.Files = append(c.Files, filepath.ToSlash(file))
			}
		}
		return nil
	})
	if err != nil {
		c.Error = "no se pudo leer el cambio"
	}
	if c.Modified.IsZero() {
		c.Modified = dirTime
	}
	slices.SortFunc(c.Files, func(a, b string) int {
		if d := fileRank(a) - fileRank(b); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})

	if slices.Contains(c.Files, "tasks.md") {
		full, err := Resolve(root, rel+"/tasks.md")
		var data []byte
		if err == nil {
			data, err = os.ReadFile(full)
		}
		if err != nil {
			c.Error = "no se pudo leer tasks.md"
		}
		c.Done, c.Total = CountTasks(string(data))
	}

	c.Status = statusFor(c.Done, c.Total)
	if archived {
		c.Status = Archived
	}
	return c
}

func fileRank(name string) int {
	switch {
	case name == "proposal.md":
		return 0
	case name == "design.md":
		return 1
	case name == "tasks.md":
		return 2
	case strings.HasPrefix(name, "specs/"):
		return 3
	default:
		return 4
	}
}
