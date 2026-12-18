// Package watcher watches the project directory and broadcasts changes.
package watcher

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"specview/internal/scanner"
)

const debounce = 150 * time.Millisecond

// Watcher recursively watches a directory tree. Each event sent to
// subscribers is the list of changed paths, relative to the root.
type Watcher struct {
	root string
	fsw  *fsnotify.Watcher
	dirs map[string]bool // owned by New and then by run

	mu     sync.Mutex
	subs   map[chan []string]struct{}
	closed bool
}

// New starts watching root.
func New(root string) (*Watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{root: root, fsw: fsw, dirs: map[string]bool{}, subs: map[chan []string]struct{}{}}
	if err := fsw.Add(root); err != nil {
		fsw.Close()
		return nil, err
	}
	w.dirs[root] = true
	w.addTree(root)
	go w.run()
	return w, nil
}

// addTree watches dir and its subdirectories, skipping excluded ones.
func (w *Watcher) addTree(dir string) {
	failed := 0
	var first error
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if path != w.root && scanner.IsExcludedDir(d.Name()) {
			return fs.SkipDir
		}
		if err := w.fsw.Add(path); err != nil {
			failed++
			if first == nil {
				first = err
			}
			return nil
		}
		w.dirs[path] = true
		return nil
	})
	if failed > 0 {
		log.Printf("watcher: %d directorios sin vigilar (%v); revise fs.inotify.max_user_watches", failed, first)
	}
}

// forget drops the watches of a removed or renamed directory.
func (w *Watcher) forget(dir string) {
	prefix := dir + string(filepath.Separator)
	for d := range w.dirs {
		if d == dir || len(d) > len(prefix) && d[:len(prefix)] == prefix {
			_ = w.fsw.Remove(d) // already gone if the directory was deleted
			delete(w.dirs, d)
		}
	}
}

// relevant updates the watch list and returns the path to report, if any.
func (w *Watcher) relevant(ev fsnotify.Event) (string, bool) {
	if ev.Op == fsnotify.Chmod {
		return "", false
	}
	rel, err := filepath.Rel(w.root, ev.Name)
	if err != nil {
		return "", false
	}
	isDir := false
	if ev.Has(fsnotify.Create) {
		if info, err := os.Lstat(ev.Name); err == nil && info.IsDir() {
			if scanner.IsExcludedDir(info.Name()) {
				return "", false
			}
			w.addTree(ev.Name)
			isDir = true
		}
	}
	if ev.Has(fsnotify.Remove|fsnotify.Rename) && w.dirs[ev.Name] {
		w.forget(ev.Name)
		isDir = true
	}
	if !isDir && !scanner.IsMarkdown(ev.Name) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func (w *Watcher) run() {
	pending := map[string]bool{}
	timer := time.NewTimer(debounce)
	timer.Stop()
	for {
		select {
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			if rel, ok := w.relevant(ev); ok {
				if len(pending) == 0 {
					timer.Reset(debounce)
				}
				pending[rel] = true
			}
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			log.Printf("watcher: %v", err)
			// Events were lost: ask clients to refresh everything.
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				w.addTree(w.root)
				w.broadcast([]string{})
			}
		case <-timer.C:
			paths := make([]string, 0, len(pending))
			for p := range pending {
				paths = append(paths, p)
			}
			slices.Sort(paths)
			clear(pending)
			w.broadcast(paths)
		}
	}
}

// Subscribe returns a channel of change batches and a function to unsubscribe.
// The channel is closed when the watcher is closed.
func (w *Watcher) Subscribe() (<-chan []string, func()) {
	ch := make(chan []string, 8)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		close(ch)
		return ch, func() {}
	}
	w.subs[ch] = struct{}{}
	return ch, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		delete(w.subs, ch)
	}
}

func (w *Watcher) broadcast(paths []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for ch := range w.subs {
		select {
		case ch <- paths:
		default:
			// The client is behind; it will refresh with the queued events.
		}
	}
}

// Close stops watching and ends all subscriptions.
func (w *Watcher) Close() error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		for ch := range w.subs {
			close(ch)
		}
		clear(w.subs)
	}
	w.mu.Unlock()
	return w.fsw.Close()
}
