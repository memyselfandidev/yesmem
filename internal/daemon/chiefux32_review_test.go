package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/carsteneu/yesmem/internal/verify"
	"github.com/carsteneu/yesmem/internal/verify/engine"
)

// The base of a pushed branch is derived against the commit the report
// names, never against the checkout's HEAD (CHIEF-UX 32, silent-bob H2):
// seen from the main checkout, HEAD is the mainline tip and the merge base
// of the tip with the integration line is the tip itself, so every file the
// mainline touched since the fork would read as foreign scope.
func TestMergeBaseForHeadUsesTheReportCommit(t *testing.T) {
	fixture := newBaseFixture(t)
	fixture.run(fixture.repo, "git", "checkout", "-q", "master")
	// masterline advanced the main checkout beyond the fork point: its tip
	// carries files the topic branch never planned.
	fixture.run(fixture.repo, "git", "checkout", "-q", "masterline")
	write := func(name, body string) {
		path := filepath.Join(fixture.repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("mainline-advance.txt", "mainline moved on\n")
	fixture.run(fixture.repo, "git", "add", "-A")
	fixture.run(fixture.repo, "git", "commit", "-q", "-m", "mainline advance")
	mainlineTip := fixture.run(fixture.repo, "git", "rev-parse", "HEAD")
	if mainlineTip == fixture.head {
		t.Fatal("fixture did not advance the mainline past the branch head")
	}
	fixture.run(fixture.repo, "git", "checkout", "-q", "masterline")

	// Against the report's own commit the base is the fork point.
	base := verifyMergeBaseForHead(fixture.repo, "", fixture.head)
	if base != fixture.origin {
		t.Fatalf("base against report commit = %s, want fork point %s", short7(base), short7(fixture.origin))
	}
	// And the old behaviour — checkout HEAD — must not be what we ship: it
	// yields the mainline tip itself as its own merge base.
	oldWay := verify.MergeBase(fixture.repo, "integration")
	if oldWay == fixture.origin {
		t.Fatalf("checkout-HEAD derivation unexpectedly already yields the fork point; fixture cannot distinguish")
	}
	// Distance is measured against the same head.
	if distance := engine.DistanceFrom(fixture.repo, fixture.origin, fixture.head); distance != 1 {
		t.Fatalf("distance fork..report-head = %d, want 1", distance)
	}

	// The end-to-end binding the gate uses: the report names exactly one
	// commit, reportBoundCommit pins it, and the base derivation reads that
	// pinned commit — not the checkout HEAD, which a reviewer running in
	// the main checkout would otherwise supply.
	report := "[COMMIT: " + fixture.head + "]\n" +
		"Files in scope: planned.txt\n" +
		"Tests run: go test ./... -> exit 0\n"
	bound := reportBoundCommit(report)
	if bound != fixture.head {
		t.Fatalf("reportBoundCommit = %q, want the report's single commit %q", bound, fixture.head)
	}
	if base := verifyMergeBaseForHead(fixture.repo, "", bound); base != fixture.origin {
		t.Fatalf("base against the bound report commit = %s, want fork point %s", short7(base), short7(fixture.origin))
	}
	// Two distinct commits bind nothing: the derivation then falls back to
	// the checkout HEAD (correct in the branch's own worktree, and visibly
	// different here, where HEAD is the mainline tip).
	twoCommits := "[COMMIT: " + fixture.head + "]\n[COMMIT: " + fixture.origin + "]\n" +
		"Files in scope: planned.txt\n"
	if boundTwo := reportBoundCommit(twoCommits); boundTwo != "" {
		t.Fatalf("two distinct commits bound %q, want nothing bound", boundTwo)
	}
	if fallback := verifyMergeBaseForHead(fixture.repo, "", reportBoundCommit(twoCommits)); fallback == fixture.origin {
		t.Fatalf("unbound derivation fell back to the fork point from the main checkout; HEAD and bound commit must differ here")
	}
	_ = verify.ProfileYesloopDone
}

// A {toolenv:NAME} declaration names exactly one environment variable.
// The exported helper lives in the engine; this test pins the shape the
// daemon relies on when it reads a mount declaration back as a variable.
func TestToolenvNameParsesDeclaration(t *testing.T) {
	for entry, want := range map[string]string{
		"{toolenv:CARGO_HOME}":     "CARGO_HOME",
		"{toolenv:RUSTUP_HOME}":    "RUSTUP_HOME",
		"{toolenv:SOME_VAR_1}":     "SOME_VAR_1",
		"{toolenv:CARGO_HOME}/bin": "",
		"{toolenv:}":               "",
		"/home/x/.cargo":           "",
		"{toolenv:NOT-A-NAME}":     "",
		" {toolenv:CARGO_HOME} ":   "",
	} {
		got, ok := engine.ToolenvName(entry)
		if want == "" {
			if ok {
				t.Errorf("ToolenvName(%q) = %q, true; want rejected", entry, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("ToolenvName(%q) = %q, %v; want %q, true", entry, got, ok, want)
		}
	}
}
