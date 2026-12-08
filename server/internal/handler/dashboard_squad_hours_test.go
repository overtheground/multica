package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The rolling 24h range sends ?hours=24 (with days=1). The squad rollups are
// upstream endpoints; they must honour the hour window like the rest.
func TestDashboardUsageBySquadHonoursHoursWindow(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()
	runtimeID := createClaimReclaimRuntime(t, ctx, "squad-hours-rt")
	leaderID, _ := createClaimReclaimAgentAndIssue(t, ctx, runtimeID, "squad-hours-leader")
	var squadID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO squad (workspace_id, name, description, leader_id, creator_id)
		VALUES ($1, 'Hours Squad', '', $2, $3) RETURNING id
	`, testWorkspaceID, leaderID, testUserID).Scan(&squadID); err != nil {
		t.Fatalf("create squad: %v", err)
	}
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `DELETE FROM task_usage_hourly WHERE runtime_id = $1`, runtimeID)
		testPool.Exec(context.Background(), `DELETE FROM squad WHERE id = $1`, squadID)
	})

	const provider = "squad-hours-prov"
	seed := func(at time.Time, input int) {
		dbfx.Exec(t, `
			INSERT INTO task_usage_hourly (
				bucket_hour, workspace_id, runtime_id, agent_id, project_id, squad_id,
				provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, task_count, event_count
			) VALUES ($1, $2, $3, $4, NULL, $5, $6, 'claude-sonnet-4-6', $7, 0, 0, 0, 1, 1)
		`, at.UTC().Truncate(time.Hour), testWorkspaceID, runtimeID, leaderID, squadID, provider, input)
	}
	seed(time.Now().Add(-3*time.Hour), 1000)
	seed(time.Now().Add(-72*time.Hour), 5000)

	sum := func(query string) int64 {
		t.Helper()
		w := httptest.NewRecorder()
		testHandler.GetDashboardUsageBySquad(w, newRequest(http.MethodGet, "/api/dashboard/usage/by-squad?"+query, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("by-squad %s: %d %s", query, w.Code, w.Body.String())
		}
		var rows []struct {
			SquadID     string `json:"squad_id"`
			Provider    string `json:"provider"`
			InputTokens int64  `json:"input_tokens"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		var total int64
		for _, r := range rows {
			if r.SquadID == squadID && r.Provider == provider {
				total += r.InputTokens
			}
		}
		return total
	}
	if got := sum("hours=24&days=1&tz=UTC"); got != 1000 {
		t.Fatalf("hours=24 input = %d, want 1000 (the 72h-old row must be outside the window)", got)
	}
	if got := sum("days=7&tz=UTC"); got != 6000 {
		t.Fatalf("days=7 input = %d, want 6000", got)
	}
}
