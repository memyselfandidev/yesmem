package daemon

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/carsteneu/yesmem/internal/storage"
)

// TestListAgentsStoppedHasNoPhase_UX36 drives the real list_agents handler:
// a stopped agent (whose row still carries a stale phase, as legacy rows do)
// must expose no phase key; a running agent keeps its phase. The storage
// writers clear the column on close; this guards the read projection that
// list_agents and get_agent share (agentToMap).
func TestListAgentsStoppedHasNoPhase_UX36(t *testing.T) {
	h, s := mustHandler(t)

	if err := s.AgentCreate(storage.Agent{
		ID: "agent-ux36-live", Project: "proj-ux36", Section: "live",
		Status: "running", PID: 4242,
	}); err != nil {
		t.Fatalf("AgentCreate(running): %v", err)
	}
	if err := s.AgentUpdate("agent-ux36-live", map[string]any{"phase": "Phase 3/7 EXECUTE"}); err != nil {
		t.Fatalf("AgentUpdate(phase): %v", err)
	}
	// Legacy stopped row: status stopped, phase column still populated.
	if err := s.AgentCreate(storage.Agent{
		ID: "agent-ux36-dead", Project: "proj-ux36", Section: "dead",
		Status: "stopped", PID: 0,
	}); err != nil {
		t.Fatalf("AgentCreate(stopped): %v", err)
	}
	if err := s.AgentUpdate("agent-ux36-dead", map[string]any{"phase": "Phase 5/7 REVIEW"}); err != nil {
		t.Fatalf("AgentUpdate(phase): %v", err)
	}

	resp := h.handleListAgents(map[string]any{"project": "proj-ux36"})
	if resp.Error != "" {
		t.Fatalf("handleListAgents: %s", resp.Error)
	}
	m := resultMap(t, resp)
	rowsRaw, ok := m["agents"].([]any)
	if !ok {
		t.Fatalf("agents not []any: %T", m["agents"])
	}
	byID := map[string]map[string]any{}
	for _, item := range rowsRaw {
		row, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("agent row not map[string]any: %T", item)
		}
		byID[row["id"].(string)] = row
	}
	dead, ok := byID["agent-ux36-dead"]
	if !ok {
		t.Fatal("stopped agent missing from list_agents")
	}
	if v, present := dead["phase"]; present {
		t.Errorf("stopped agent carries phase=%v in list_agents, want key absent", v)
	}
	if dead["status"] != "stopped" {
		t.Errorf("stopped agent status = %v, want stopped", dead["status"])
	}
	raw, err := json.Marshal(dead)
	if err != nil {
		t.Fatalf("Marshal(dead): %v", err)
	}
	if strings.Contains(string(raw), `"phase"`) {
		t.Errorf("stopped agent JSON carries a phase key: %s", raw)
	}
	if !strings.Contains(string(raw), `"status":"stopped"`) {
		t.Errorf("stopped agent JSON lost its status key: %s", raw)
	}

	live, ok := byID["agent-ux36-live"]
	if !ok {
		t.Fatal("running agent missing from list_agents")
	}
	if live["phase"] != "Phase 3/7 EXECUTE" {
		t.Errorf("running agent phase = %v, want Phase 3/7 EXECUTE", live["phase"])
	}
}
