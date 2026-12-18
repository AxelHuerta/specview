package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestCountTasks(t *testing.T) {
	done, total := CountTasks("- [x] a\r\n  * [X] b\n1. [ ] c\n- [] no\n[x] no\n````\n```\n- [x] code\n````\n~~~\n- [ ] code\n~~~\n- [ ] d")
	if done != 2 || total != 4 {
		t.Fatalf("got %d/%d, want 2/4", done, total)
	}
}

func TestKanban(t *testing.T) {
	root := project(t, map[string]string{
		"openspec/changes/auth-jwt/tasks.md":                 "- [x] 1\n- [x] 2\n- [ ] 3\n- [ ] 4\n",
		"openspec/changes/auth-jwt/proposal.md":              "p",
		"openspec/changes/auth-jwt/specs/auth/spec.md":       "s",
		"openspec/changes/empty/proposal.md":                 "p",
		"openspec/changes/untouched/tasks.md":                "- [ ] 1\n",
		"openspec/changes/finished/tasks.md":                 "- [x] 1\n",
		"openspec/changes/archive/2026-12-01-setup-db/x.txt": "",
	})
	board, err := Kanban(root)
	if err != nil || !board.Exists {
		t.Fatal(board, err)
	}
	got := map[string]Change{}
	for _, c := range board.Changes {
		got[c.Name] = c
	}
	want := map[string]Status{"auth-jwt": InProgress, "empty": Pending, "untouched": Pending, "finished": Completed, "setup-db": Archived}
	if len(got) != len(want) {
		t.Fatalf("got %d changes: %v", len(got), got)
	}
	for name, status := range want {
		if got[name].Status != status {
			t.Errorf("%s: status %q, want %q", name, got[name].Status, status)
		}
	}
	auth := got["auth-jwt"]
	if auth.Done != 2 || auth.Total != 4 || auth.Modified.IsZero() {
		t.Errorf("auth-jwt: %+v", auth)
	}
	if len(auth.Files) != 3 || auth.Files[0] != "proposal.md" || auth.Files[2] != "specs/auth/spec.md" {
		t.Errorf("files: %v", auth.Files)
	}
}

func TestKanbanWithoutOpenSpec(t *testing.T) {
	board, err := Kanban(t.TempDir())
	if err != nil || board.Exists || len(board.Changes) != 0 {
		t.Fatal(board, err)
	}
}

func TestTreeExclusions(t *testing.T) {
	root := project(t, map[string]string{
		"README.md": "", "docs/a.MD": "", "docs/b.txt": "", "empty/c.txt": "",
		"node_modules/x.md": "", "a/vendor/x.md": "", "dist/x.md": "", "build/x.md": "", ".next/x.md": "", ".git/x.md": "",
	})
	tree, err := Tree(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Children) != 2 || tree.Children[0].Path != "docs" || tree.Children[1].Path != "README.md" || len(tree.Children[0].Children) != 1 {
		t.Fatalf("unexpected tree: %+v", tree.Children)
	}
}

func TestResolve(t *testing.T) {
	root := project(t, map[string]string{"docs/a.md": "", "node_modules/x.md": ""})
	outside := project(t, map[string]string{"secret.md": "s"})
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, "leak.md")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "leakdir")); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(root, "docs/../docs/a.md"); err != nil {
		t.Error(err)
	}
	for _, p := range []string{"", ".", "../secret.md", "docs/../../x.md", "/etc/passwd", "leak.md", "leakdir/secret.md", "node_modules/x.md", "a\x00.md"} {
		if _, err := Resolve(root, p); !errors.Is(err, ErrForbidden) {
			t.Errorf("Resolve(%q) = %v, want ErrForbidden", p, err)
		}
	}
	tree, _ := Tree(root)
	for _, n := range tree.Children {
		if n.Name == "leak.md" {
			t.Error("escaping symlink listed")
		}
	}
}
