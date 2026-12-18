package server

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specview/internal/watcher"
)

func TestHandlers(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	os.WriteFile(filepath.Join(root, "a.md"), []byte("# hi"), 0o644)
	os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET"), 0o644)
	os.Symlink(".env", filepath.Join(root, "env.md"))
	h := New(root, nil)

	for url, want := range map[string]int{
		"/":                                    200,
		"/app.js":                              200,
		"/vendor/mermaid.min.js":               200,
		"/api/tree":                            200,
		"/api/kanban":                          200,
		"/api/doc?path=a.md":                   200,
		"/api/doc?path=no.md":                  404,
		"/api/doc?path=.env":                   403,
		"/api/doc?path=env.md":                 403,
		"/api/doc?path=..%2F..%2Fetc%2Fpasswd": 403,
		"/api/raw?path=.env":                   403,
	} {
		req := httptest.NewRequest("GET", url, nil)
		req.Host = "localhost:3100"
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != want {
			t.Errorf("GET %s = %d, want %d", url, res.Code, want)
		}
	}

	for host, want := range map[string]int{"127.0.0.1:3100": 200, "[::1]:3100": 200, "evil.example": 403} {
		req := httptest.NewRequest("GET", "/api/tree", nil)
		req.Host = host
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != want {
			t.Errorf("host %s = %d, want %d", host, res.Code, want)
		}
	}
}

func TestLiveReload(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	watch, err := watcher.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer watch.Close()
	srv := httptest.NewServer(New(root, watch))
	defer srv.Close()

	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	expect := func(path string) {
		t.Helper()
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "data: ") && strings.Contains(lines.Text(), `"`+path+`"`) {
				return
			}
		}
		t.Fatalf("no event for %s: %v", path, lines.Err())
	}
	lines.Scan() // retry: the subscription is active

	// A directory created after startup must be watched too.
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	expect("docs")
	doc := filepath.Join(root, "docs", "arquitectura.md")
	os.WriteFile(doc, []byte("v1"), 0o644)
	expect("docs/arquitectura.md")
	// Atomic save, as many editors do.
	os.WriteFile(doc+".tmp", []byte("v2"), 0o644)
	os.Rename(doc+".tmp", doc)
	expect("docs/arquitectura.md")
	os.Rename(filepath.Join(root, "docs"), filepath.Join(root, "guides"))
	expect("guides")
	os.WriteFile(filepath.Join(root, "guides", "b.md"), []byte("v1"), 0o644)
	expect("guides/b.md")
}
