package gitx

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"goirc/internal/responder/respondertest"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	"github.com/go-git/go-git/v5/plumbing/transport/server"
)

// Pattern as registered in handlers.go.
const gitPattern = `^!git (.+)$`

// These tests mutate the package global GitRepo and go-git's global
// client.Protocols, so they must not run in parallel. setup uses t.Setenv,
// which panics if a test is marked parallel.

// setup isolates the test from the user's environment and git config,
// saves and restores GitRepo, and installs go-git's in-process file
// transport so push/pull to local paths need no git binary.
func setup(t *testing.T) {
	t.Helper()
	t.Setenv("GITHUB_TOKEN", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	oldRepo := GitRepo
	t.Cleanup(func() { GitRepo = oldRepo })

	oldFile, hadFile := client.Protocols["file"]
	client.InstallProtocol("file", server.NewClient(server.DefaultLoader))
	t.Cleanup(func() {
		if hadFile {
			client.InstallProtocol("file", oldFile)
		} else {
			delete(client.Protocols, "file")
		}
	})
}

func run(t *testing.T, msg string) *respondertest.Responder {
	t.Helper()
	return respondertest.Run(t, Handle, "nick", "#chan", msg, gitPattern)
}

var testSig = &object.Signature{
	Name:  "tester",
	Email: "tester@example.com",
	When:  time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
}

// initRepo creates an empty non-bare repo and points GitRepo at it.
func initRepo(t *testing.T) (string, *gogit.Repository) {
	t.Helper()
	dir := t.TempDir()
	repo, err := gogit.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	GitRepo = dir
	return dir, repo
}

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, repo *gogit.Repository, msg string) plumbing.Hash {
	t.Helper()
	w, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.AddGlob("."); err != nil {
		t.Fatalf("add: %v", err)
	}
	h, err := w.Commit(msg, &gogit.CommitOptions{Author: testSig})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	return h
}

func head(t *testing.T, repo *gogit.Repository) *plumbing.Reference {
	t.Helper()
	ref, err := repo.Head()
	if err != nil {
		t.Fatalf("head: %v", err)
	}
	return ref
}

// newRemote creates a bare repo seeded with one commit and returns its path.
func newRemote(t *testing.T) string {
	t.Helper()
	bare := t.TempDir()
	if _, err := gogit.PlainInit(bare, true); err != nil {
		t.Fatalf("init bare: %v", err)
	}
	scratch := t.TempDir()
	repo, err := gogit.PlainInit(scratch, false)
	if err != nil {
		t.Fatalf("init scratch: %v", err)
	}
	writeFile(t, scratch, "seed.txt", "seed\n")
	commitAll(t, repo, "seed")
	if _, err := repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{bare}}); err != nil {
		t.Fatalf("create remote: %v", err)
	}
	if err := repo.Push(&gogit.PushOptions{RemoteName: "origin"}); err != nil {
		t.Fatalf("seed push: %v", err)
	}
	return bare
}

func cloneRemote(t *testing.T, bare string) (string, *gogit.Repository) {
	t.Helper()
	dir := t.TempDir()
	repo, err := gogit.PlainClone(dir, false, &gogit.CloneOptions{URL: bare})
	if err != nil {
		t.Fatalf("clone: %v", err)
	}
	return dir, repo
}

func TestUsage(t *testing.T) {
	setup(t)
	// Two spaces: (.+) matches a space, which Match trims to "".
	run(t, "!git  ").AssertTexts(t, "usage: !git <push|pull|status|commit>")
}

func TestDisallowed(t *testing.T) {
	setup(t)
	for _, tt := range []struct{ msg, want string }{
		{"!git log", "disallowed git command: log"},
		{"!git reset --hard", "disallowed git command: reset"},
	} {
		t.Run(tt.msg, func(t *testing.T) {
			run(t, tt.msg).AssertTexts(t, tt.want)
		})
	}
}

func TestNotARepo(t *testing.T) {
	setup(t)
	GitRepo = t.TempDir()
	run(t, "!git status").AssertTexts(t, "not a git repository: "+gogit.ErrRepositoryNotExists.Error())
}

func TestStatusClean(t *testing.T) {
	setup(t)
	dir, repo := initRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	commitAll(t, repo, "init")
	run(t, "!git status").AssertTexts(t, "working tree clean")
}

func TestStatusDirty(t *testing.T) {
	setup(t)
	dir, repo := initRepo(t)
	writeFile(t, dir, "b.txt", "b\n")
	writeFile(t, dir, "d/e.txt", "e\n")
	commitAll(t, repo, "init")

	writeFile(t, dir, "b.txt", "b changed\n")
	writeFile(t, dir, "a.txt", "a\n")
	writeFile(t, dir, "c.txt", "c\n")

	run(t, "!git status").AssertTexts(t,
		"  ? a.txt",
		"  M b.txt",
		"  ? c.txt",
	)
}

func TestCommitNothing(t *testing.T) {
	setup(t)
	dir, repo := initRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	commitAll(t, repo, "init")
	run(t, "!git commit").AssertTexts(t, "nothing to commit")
}

func TestCommitWithMessage(t *testing.T) {
	setup(t)
	dir, repo := initRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	commitAll(t, repo, "init")

	writeFile(t, dir, "a.txt", "a changed\n")
	writeFile(t, dir, "new.txt", "new\n")

	run(t, "!git commit fix the thing").AssertTexts(t, "committed: fix the thing")

	c, err := repo.CommitObject(head(t, repo).Hash())
	if err != nil {
		t.Fatal(err)
	}
	if c.Message != "fix the thing" {
		t.Errorf("message = %q, want %q", c.Message, "fix the thing")
	}
	if c.Author.Name != "annnie" || c.Author.Email != "annnie@ryanyeske.com" {
		t.Errorf("author = %q <%q>, want annnie <annnie@ryanyeske.com>", c.Author.Name, c.Author.Email)
	}
	for name, want := range map[string]string{"a.txt": "a changed\n", "new.txt": "new\n"} {
		f, err := c.File(name)
		if err != nil {
			t.Errorf("file %s: %v", name, err)
			continue
		}
		got, err := f.Contents()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	w, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	st, err := w.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !st.IsClean() {
		t.Errorf("tree not clean after commit:\n%s", st)
	}
}

func TestCommitDefaultMessage(t *testing.T) {
	setup(t)
	dir, repo := initRepo(t)
	writeFile(t, dir, "a.txt", "a\n")

	run(t, "!git commit").AssertTexts(t, "committed: update")

	c, err := repo.CommitObject(head(t, repo).Hash())
	if err != nil {
		t.Fatal(err)
	}
	if c.Message != "update" {
		t.Errorf("message = %q, want %q", c.Message, "update")
	}
}

func TestPushNoOrigin(t *testing.T) {
	setup(t)
	dir, repo := initRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	commitAll(t, repo, "init")
	run(t, "!git push").AssertTexts(t, "push failed: "+gogit.ErrRemoteNotFound.Error())
}

func TestPullNoOrigin(t *testing.T) {
	setup(t)
	dir, repo := initRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	commitAll(t, repo, "init")
	run(t, "!git pull").AssertTexts(t, "pull failed: "+gogit.ErrRemoteNotFound.Error())
}

func TestPushOK(t *testing.T) {
	setup(t)
	bare := newRemote(t)
	dir, repo := cloneRemote(t, bare)
	GitRepo = dir
	writeFile(t, dir, "pushed.txt", "pushed\n")
	local := commitAll(t, repo, "to push")

	run(t, "!git push").AssertTexts(t, "push ok")

	remote, err := gogit.PlainOpen(bare)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := remote.Reference(head(t, repo).Name(), true)
	if err != nil {
		t.Fatalf("remote ref: %v", err)
	}
	if ref.Hash() != local {
		t.Errorf("remote %s = %s, want %s", ref.Name(), ref.Hash(), local)
	}
}

func TestPullAlreadyUpToDate(t *testing.T) {
	setup(t)
	bare := newRemote(t)
	dir, _ := cloneRemote(t, bare)
	GitRepo = dir
	run(t, "!git pull").AssertTexts(t, "already up to date")
}

func TestPullOK(t *testing.T) {
	setup(t)
	bare := newRemote(t)
	dirA, repoA := cloneRemote(t, bare)
	GitRepo = dirA

	dirB, repoB := cloneRemote(t, bare)
	writeFile(t, dirB, "fromb.txt", "from b\n")
	hashB := commitAll(t, repoB, "from b")
	if err := repoB.Push(&gogit.PushOptions{RemoteName: "origin"}); err != nil {
		t.Fatalf("push from B: %v", err)
	}

	run(t, "!git pull").AssertTexts(t, "pull ok")

	if got := head(t, repoA).Hash(); got != hashB {
		t.Errorf("A HEAD = %s, want %s", got, hashB)
	}
	if b, err := os.ReadFile(filepath.Join(dirA, "fromb.txt")); err != nil || string(b) != "from b\n" {
		t.Errorf("fromb.txt = %q, %v; want %q", b, err, "from b\n")
	}
}
