package daemon

import (
	"testing"

	"github.com/carsteneu/yesmem/internal/verify/engine"
)

// The production evidence policy, not a hand-built copy (reviewer K3): the
// consequence slot accepts silent-bob, and security stays reviewer-only.
// A test that builds its own policy proves neither.
func TestAllowedReviewAgentsPolicy(t *testing.T) {
	policy := phase5EvidencePolicy()
	if !containsAgent(policy.Allowed["consequence"], "silent-bob") {
		t.Fatalf("consequence slot = %v, want silent-bob allowed (CHIEF-UX 32)", policy.Allowed["consequence"])
	}
	for _, want := range []string{"general", "reviewer"} {
		if !containsAgent(policy.Allowed["consequence"], want) {
			t.Errorf("consequence slot = %v, want %q still allowed", policy.Allowed["consequence"], want)
		}
	}
	if got := policy.Allowed["security"]; len(got) != 1 || got[0] != "reviewer" {
		t.Fatalf("security slot = %v, want exactly {reviewer} (never silent-bob, never general)", got)
	}
	if !containsAgent(policy.Allowed["cold-review"], "silent-bob") {
		t.Fatalf("cold-review slot = %v, want silent-bob allowed", policy.Allowed["cold-review"])
	}
	// The gate reads the same map: evidenceFindings must not reject a
	// silent-bob consequence against the production policy.
	recs := map[string]engine.SessionRecord{
		"ses_parent": {ID: "ses_parent", ParentID: ""},
		"ses_cold":   {ID: "ses_cold", ParentID: "ses_parent", AgentType: "reviewer"},
		"ses_cons":   {ID: "ses_cons", ParentID: "ses_parent", AgentType: "silent-bob"},
		"ses_sec":    {ID: "ses_sec", ParentID: "ses_parent", AgentType: "reviewer"},
	}
	store := &fakeEvidenceStore{records: recs}
	errs := evidenceFindings(map[string]string{
		"cold-review": "ses_cold",
		"consequence": "ses_cons",
		"security":    "ses_sec",
	}, "ses_parent", store)
	if len(errs) != 0 {
		t.Fatalf("silent-bob consequence produced production findings: %+v", errs)
	}
}

func containsAgent(list []string, want string) bool {
	for _, got := range list {
		if got == want {
			return true
		}
	}
	return false
}

type fakeEvidenceStore struct {
	records map[string]engine.SessionRecord
}

func (f *fakeEvidenceStore) Session(id string) (engine.SessionRecord, bool, error) {
	record, ok := f.records[id]
	return record, ok, nil
}

func (f *fakeEvidenceStore) Parent(sessionID string) string { return "ses_parent" }
