package storage

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestStoppedAgentHasNoPhase_UX36 pins the CHIEF-UX 36 contract: a stopped
// agent must not carry a frozen phase in list_agents/get_agent output, while a
// running agent keeps its phase. The defect: stop writers set status='stopped'
// but left the phase column untouched, and the Agent JSON tag had no omitempty,
// so every stopped row showed its last phase forever.
//
// The test drives the real stop seam (AgentFinalizeStop) and then checks both
// the stored value and the JSON wire shape.
func TestStoppedAgentHasNoPhase_UX36(t *testing.T) {
	s := mustOpen(t)

	// Running agent with a live phase.
	if err := s.AgentCreate(Agent{
		ID: "agent-ux36-run", Project: "p", Section: "live",
		Status: "running", PID: 4242,
	}); err != nil {
		t.Fatalf("AgentCreate(running): %v", err)
	}
	if err := s.AgentUpdate("agent-ux36-run", map[string]any{"phase": "Phase 3/7 EXECUTE"}); err != nil {
		t.Fatalf("AgentUpdate(phase): %v", err)
	}

	// Agent that will be stopped through the daemon's finalize seam.
	if err := s.AgentCreate(Agent{
		ID: "agent-ux36-stop", Project: "p", Section: "done",
		Status: "running", PID: 4343,
	}); err != nil {
		t.Fatalf("AgentCreate(stopped): %v", err)
	}
	if err := s.AgentUpdate("agent-ux36-stop", map[string]any{"phase": "Phase 5/7 REVIEW"}); err != nil {
		t.Fatalf("AgentUpdate(phase): %v", err)
	}
	written, err := s.AgentFinalizeStop("agent-ux36-stop", 4343, "2026-12-16T12:00:00+01:00", "stopped")
	if err != nil {
		t.Fatalf("AgentFinalizeStop: %v", err)
	}
	if !written {
		t.Fatal("AgentFinalizeStop reported no write")
	}

	stopped, err := s.AgentGet("agent-ux36-stop")
	if err != nil {
		t.Fatalf("AgentGet(stopped): %v", err)
	}
	if stopped.Status != "stopped" {
		t.Fatalf("status = %q, want %q", stopped.Status, "stopped")
	}
	if stopped.Phase != "" {
		t.Errorf("stopped agent phase = %q, want %q (frozen phase defect)", stopped.Phase, "")
	}
	raw, err := json.Marshal(stopped)
	if err != nil {
		t.Fatalf("Marshal(stopped): %v", err)
	}
	if strings.Contains(string(raw), `"phase"`) {
		t.Errorf("stopped agent JSON carries a phase key: %s", raw)
	}
	if !strings.Contains(string(raw), `"status":"stopped"`) {
		t.Errorf("stopped agent JSON lost its status key: %s", raw)
	}

	running, err := s.AgentGet("agent-ux36-run")
	if err != nil {
		t.Fatalf("AgentGet(running): %v", err)
	}
	if running.Phase != "Phase 3/7 EXECUTE" {
		t.Errorf("running agent phase = %q, want %q", running.Phase, "Phase 3/7 EXECUTE")
	}
	rawRun, err := json.Marshal(running)
	if err != nil {
		t.Fatalf("Marshal(running): %v", err)
	}
	if !strings.Contains(string(rawRun), `"phase":"Phase 3/7 EXECUTE"`) {
		t.Errorf("running agent JSON missing its phase: %s", rawRun)
	}
}
