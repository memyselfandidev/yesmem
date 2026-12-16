package claimtypes

import (
	"strings"
	"testing"

	"github.com/carsteneu/yesmem/internal/verify/engine"
)

// RED (CHIEF-UX 32 C3): a consequence run by silent-bob must be accepted.
//
// The 5.3 slot is the consequence assessment; silent-bob is the dedicated
// consequence agent type in this harness. The old policy {general, reviewer}
// rejected every silent-bob consequence as a defect, although the run itself
// was valid. The slot now allows silent-bob; security stays reviewer-only.
func TestConsequenceSilentBobIsAccepted(t *testing.T) {
	sessions := threeReviewers()
	sessions["ses_cons"] = engine.SessionRecord{ID: "ses_cons", ParentID: "ses_parent", AgentType: "silent-bob"}
	policy := engine.EvidencePolicy{
		Order: []string{"cold-review", "consequence", "security"},
		Allowed: map[string][]string{
			"cold-review": {"reviewer", "silent-bob"},
			"consequence": {"general", "reviewer", "silent-bob"},
			"security":    {"reviewer"},
		},
	}
	findings := EvidenceFindings(threeRefs(), "ses_parent", sessions, policy)
	if len(findings) != 0 {
		t.Fatalf("silent-bob consequence produced findings: %+v", findings)
	}
}

// RED (CHIEF-UX 32 C3): exit 77 from a wrapper script is an environment gap.
//
// scripts/test-ui.sh exits 77 when node_modules is missing and npm ci cannot
// run offline. The old classifier keyed on argv[0] basename tokens
// (go/cargo/npm/...), which a repository script never matches, so 77 fell
// through to Refuted and blocked an honest report. 77 is the conventional
// "skip / not runnable here" code; it must classify as environment, never
// refuted, for any command.
func TestExit77IsAnEnvironmentGap(t *testing.T) {
	claim := engine.Claim{Kind: "tests_green", Command: "scripts/test-ui.sh", ClaimedExit: 0}
	outcome := &engine.RunOutcome{
		Code:      77,
		RawOutput: "test-ui: node_modules fehlt und npm ci ist nicht moeglich (kein Netz/Cache).\n",
	}
	verdict := testsVerdict(claim, outcome, []string{"scripts/test-ui.sh"})
	if verdict.Status == engine.StatusRefuted {
		t.Fatalf("exit 77 was refuted: %q", verdict.Reason)
	}
	if verdict.Class != engine.ClassEnvironment {
		t.Fatalf("exit 77 class = %q, want %q (reason=%q)", verdict.Class, engine.ClassEnvironment, verdict.Reason)
	}
	if !strings.Contains(verdict.Reason, "77") {
		t.Errorf("reason does not name the exit code: %q", verdict.Reason)
	}
}

// RED (CHIEF-UX 32 C3): a genuine test failure (exit 1 with FAIL output) must
// stay refuted — the exit-77 widening must not soften real failures.
func TestRealFailureStaysRefuted(t *testing.T) {
	claim := engine.Claim{Kind: "tests_green", Command: "go test ./...", ClaimedExit: 0}
	outcome := &engine.RunOutcome{
		Code:      1,
		RawOutput: "--- FAIL: TestThing (0.00s)\nFAIL\t./...\n",
	}
	verdict := testsVerdict(claim, outcome, []string{"go", "test", "./..."})
	if verdict.Status != engine.StatusRefuted {
		t.Fatalf("status = %s, want refuted (reason=%q)", verdict.Status, verdict.Reason)
	}
}

// RED (CHIEF-UX 32 C3): an empty head is an environment gap, not a defect.
//
// Reports written before the commit exists carry no head yet; booking that as
// a defect of the work sent agents waiting on a wrongly posed question. A
// present-but-unresolvable head (typo) stays unverifiable either way.
func TestEmptyHeadIsAnEnvironmentGap(t *testing.T) {
	repo, baseCommit, _ := makeMutationRepo(t, "diffscope-emptyhead",
		map[string]string{"a.toy": "one\n"}, map[string]string{"a.toy": "two\n"})
	claim := engine.Claim{Kind: "diff_scope", Commit: "", Files: []string{"a.toy"}}
	ctx := &engine.Ctx{Repo: repo, Base: baseCommit}
	verdict := CheckDiffScope(claim, ctx)
	if verdict.Class == engine.ClassDefect {
		t.Fatalf("empty head booked as defect: %q", verdict.Reason)
	}
	if verdict.Class != engine.ClassEnvironment {
		t.Fatalf("empty head class = %q, want %q (reason=%q)", verdict.Class, engine.ClassEnvironment, verdict.Reason)
	}
}
