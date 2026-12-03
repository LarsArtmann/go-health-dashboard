package dashboard_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// gateReachability runs the path check of scripts/go-tooling-gate.sh in
// isolation: "guarded" means a process of the given uid cannot traverse the
// path, so its buildflow run cannot be rooted there.
func gateReachability(t *testing.T, path string, uid ...string) string {
	t.Helper()

	args := make([]string, 0, 3+len(uid))
	args = append(args, "scripts/go-tooling-gate.sh", "reachability", path)
	args = append(args, uid...)

	out, err := exec.Command("bash", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("reachability(%q, %v): %v\n%s", path, uid, err, out)
	}

	return strings.TrimSpace(string(out))
}

func requireACLTools(t *testing.T) {
	t.Helper()

	for _, tool := range []string{"getfacl", "setfacl"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not on PATH: the gate stays fail-closed without it", tool)
		}
	}
}

func setACL(t *testing.T, path string, spec string) {
	t.Helper()

	if out, err := exec.Command("setfacl", "-m", spec, path).CombinedOutput(); err != nil {
		t.Skipf("filesystem rejected ACL %q on %s: %v\n%s", spec, path, err, out)
	}
}

func neighborUIDs(t *testing.T) (string, string) {
	t.Helper()

	me := os.Getuid()
	if me == 0 {
		return "1", "2"
	}

	return strconv.Itoa(me + 1), strconv.Itoa(me + 2)
}

// openTempDir returns a 0755 scratch directory under a base that a foreign
// uid can traverse: the default temp dir may itself sit behind a 0700
// component (nix devShell TMPDIR), which would make every "open" case
// unreachable regardless of the directory under test.
func openTempDir(t *testing.T, foreign string) string {
	t.Helper()

	for _, base := range []string{os.TempDir(), "/tmp"} {
		if gateReachability(t, base, foreign) != "open" {
			continue
		}

		dir, err := os.MkdirTemp(
			base,
			"gate-reachability-*",
		) //nolint:usetesting // t.TempDir ignores the base dir
		if err != nil {
			t.Fatalf("MkdirTemp under %s: %v", base, err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatalf("chmod: %v", err)
		}

		return dir
	}

	t.Skip("no world-searchable scratch base available")

	return ""
}

func TestGoToolingGate_TreeReachability(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("getfacl"); err != nil {
		t.Skip("getfacl not on PATH: the gate stays fail-closed without it")
	}

	foreign, _ := neighborUIDs(t)
	ownUID := strconv.Itoa(os.Getuid())
	openDir := openTempDir(t, foreign)
	if err := os.Chmod(openDir, 0o755); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	openChild := filepath.Join(openDir, "child")
	if err := os.Mkdir(openChild, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	closedChild := filepath.Join(openDir, "closed")
	if err := os.Mkdir(closedChild, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	guardedParent := t.TempDir()
	guardedChild := filepath.Join(guardedParent, "child")
	if err := os.Mkdir(guardedChild, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	tests := []struct {
		name string
		path string
		uid  []string
		want string
	}{
		{
			name: "closed dir is guarded for a foreign uid",
			path: t.TempDir(),
			uid:  []string{foreign},
			want: "guarded",
		},
		{name: "closed dir is guarded when no uid is given", path: t.TempDir(), want: "guarded"},
		{
			name: "closed dir is open for its owner",
			path: closedChild,
			uid:  []string{ownUID},
			want: "open",
		},
		{name: "world-searchable dir is open", path: openDir, uid: []string{foreign}, want: "open"},
		{
			name: "an open child under a closed parent stays guarded",
			path: guardedChild,
			uid:  []string{foreign},
			want: "guarded",
		},
		{
			name: "a closed child under an open parent is guarded",
			path: closedChild,
			uid:  []string{foreign},
			want: "guarded",
		},
		{
			name: "trailing slash is normalized",
			path: openDir + "/",
			uid:  []string{foreign},
			want: "open",
		},
		{
			name: "doubled separators are normalized",
			path: openDir + "//child/",
			uid:  []string{foreign},
			want: "open",
		},
		{name: "root is open", path: "/", uid: []string{foreign}, want: "open"},
		{
			name: "missing path is open (fail-closed)",
			path: filepath.Join(openDir, "missing", "deeper"),
			uid:  []string{foreign},
			want: "open",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := gateReachability(t, tt.path, tt.uid...); got != tt.want {
				t.Errorf("reachability(%q, %v) = %q, want %q", tt.path, tt.uid, got, tt.want)
			}
		})
	}
}

func TestGoToolingGate_TreeReachabilityNamedACLs(t *testing.T) {
	t.Parallel()

	requireACLTools(t)

	foreign, otherForeign := neighborUIDs(t)
	dir := openTempDir(t, foreign)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("chmod: %v", err)
	}

	setACL(t, dir, "u:"+foreign+":x")
	if got := gateReachability(t, dir, foreign); got != "open" {
		t.Errorf("effective named user grant: reachability = %q, want open", got)
	}
	if got := gateReachability(t, dir, otherForeign); got != "guarded" {
		t.Errorf("grant names another uid: reachability = %q, want guarded", got)
	}
	if got := gateReachability(t, dir); got != "open" {
		t.Errorf("grant with no uid asked: reachability = %q, want open", got)
	}

	setACL(t, dir, "m::---")
	if got := gateReachability(t, dir, foreign); got != "guarded" {
		t.Errorf("named grant masked away: reachability = %q, want guarded", got)
	}

	if out, err := exec.Command("setfacl", "-b", dir).CombinedOutput(); err != nil {
		t.Skipf("filesystem refused to drop ACLs on %s: %v\n%s", dir, err, out)
	}
	setACL(t, dir, "g:"+foreign+":x")
	if got := gateReachability(t, dir, otherForeign); got != "open" {
		t.Errorf("named group grant: reachability = %q, want open (membership unknown)", got)
	}

	setACL(t, dir, "g:"+foreign+":r")
	if got := gateReachability(t, dir, otherForeign); got != "guarded" {
		t.Errorf("named group without execute: reachability = %q, want guarded", got)
	}
}
