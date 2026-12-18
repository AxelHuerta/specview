// Package server exposes the read-only HTTP API and the user interface.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"specview/internal/scanner"
	"specview/internal/watcher"
)

const maxDocSize = 5 << 20

var imageExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".webp": true, ".svg": true, ".avif": true,
}

type server struct {
	root  string
	watch *watcher.Watcher
}

// New returns the application handler. root must be absolute with symlinks
// resolved. watch may be nil, which disables live reload.
func New(root string, watch *watcher.Watcher) http.Handler {
	s := &server{root: root, watch: watch}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/kanban", s.kanban)
	mux.HandleFunc("GET /api/tree", s.tree)
	mux.HandleFunc("GET /api/doc", s.doc)
	mux.HandleFunc("GET /api/raw", s.raw)
	mux.HandleFunc("GET /api/events", s.events)
	mux.Handle("GET /", staticHandler())
	return secure(mux)
}

// secure rejects foreign Host headers (DNS rebinding) and sets safety headers.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if ip := net.ParseIP(strings.Trim(host, "[]")); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "host not allowed", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeFileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, scanner.ErrForbidden):
		writeError(w, http.StatusForbidden, "ruta no permitida")
	case errors.Is(err, fs.ErrNotExist):
		writeError(w, http.StatusNotFound, "el archivo no existe")
	default:
		log.Print(err)
		writeError(w, http.StatusInternalServerError, "no se pudo leer el archivo")
	}
}

func (s *server) kanban(w http.ResponseWriter, _ *http.Request) {
	board, err := scanner.Kanban(s.root)
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, board)
}

func (s *server) tree(w http.ResponseWriter, _ *http.Request) {
	tree, err := scanner.Tree(s.root)
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tree)
}

// open resolves rel and checks the extension of both the requested name and
// the symlink target.
func (s *server) open(rel string, ok func(name string) bool) (*os.File, os.FileInfo, error) {
	full, err := scanner.Resolve(s.root, rel)
	if err != nil {
		return nil, nil, err
	}
	if !ok(rel) || !ok(full) {
		return nil, nil, scanner.ErrForbidden
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

func (s *server) doc(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("path")
	f, info, err := s.open(rel, scanner.IsMarkdown)
	if err != nil {
		writeFileError(w, err)
		return
	}
	defer f.Close()
	if info.Size() > maxDocSize {
		writeError(w, http.StatusRequestEntityTooLarge, "el archivo supera 5 MB")
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, maxDocSize))
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":     rel,
		"content":  string(data),
		"modified": info.ModTime(),
	})
}

// raw serves the images referenced by documents.
func (s *server) raw(w http.ResponseWriter, r *http.Request) {
	f, info, err := s.open(r.URL.Query().Get("path"), func(name string) bool {
		return imageExt[strings.ToLower(filepath.Ext(name))]
	})
	if err != nil {
		writeFileError(w, err)
		return
	}
	defer f.Close()
	// An SVG opened directly must not run scripts.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// events streams file changes as Server-Sent Events.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok || s.watch == nil {
		writeError(w, http.StatusServiceUnavailable, "recarga en vivo no disponible")
		return
	}
	changes, cancel := s.watch.Subscribe()
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "retry: 1000\n\n")
	flusher.Flush()

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case paths, open := <-changes:
			if !open {
				return
			}
			data, err := json.Marshal(map[string][]string{"paths": paths})
			if err != nil {
				return
			}
			fmt.Fprintf(w, "event: change\ndata: %s\n\n", data)
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		}
		flusher.Flush()
	}
}
