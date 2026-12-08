package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/testutil"
)

// The fork's dashboard cards (top tasks, context size) follow the private
// project rules of MUL-8472: an issue title never reaches a viewer who cannot
// see its project, and a hidden project_id answers like a missing one.
func TestPrivateProjectUsageCardsHideProject(t *testing.T) {
	f := newPrivateProjectFixture(t)
	guest := createPlainMember(t, f.marker+"-guest@multica.test")
	if _, err := testPool.Exec(context.Background(),
		`UPDATE member SET role = 'guest' WHERE workspace_id = $1 AND user_id = $2`, testWorkspaceID, guest); err != nil {
		t.Fatalf("make guest: %v", err)
	}
	agentID := createHandlerTestAgent(t, f.marker+"-cards", []byte("[]"))
	runtimeID := handlerTestRuntimeID(t)
	taskID := dbfx.Task(t, agentID, testutil.Cols{
		"runtime_id": runtimeID, "issue_id": f.secretIssue, "status": "completed",
		"created_at": testutil.Raw("now()"),
	})
	dbfx.Exec(t, `
		INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, created_at)
		VALUES ($1, 'claude', $2, 100, 100, 0, 0, now())
	`, taskID, f.marker)
	dbfx.Exec(t, `
		INSERT INTO task_context_usage (task_id, peak_context_tokens, sum_context_tokens, call_count, last_context_tokens, last_cache_read_tokens)
		VALUES ($1, 5000, 5000, 1, 5000, 0)
	`, taskID)

	// A guest is kept out of workspace dashboards altogether; the answer is
	// an empty body, which is as hidden as it gets.
	get := func(h http.HandlerFunc, path, userID, query string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h(rec, asUser(newRequest(http.MethodGet, path+"?days=7&"+dashboardFixtureTZParam+query, nil), userID))
		if userID == guest && rec.Code == http.StatusForbidden {
			return "[]"
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("%s%s as %s = %d: %s", path, query, userID, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	rows := func(body string) []map[string]any {
		t.Helper()
		var out []map[string]any
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatalf("decode %q: %v", body, err)
		}
		return out
	}
	secret := "&project_id=" + f.projectID

	t.Run("top tasks", func(t *testing.T) {
		const path = "/api/dashboard/usage/by-issue"
		title := f.marker + " secret issue"
		if body := get(testHandler.GetDashboardUsageByIssue, path, f.insider, ""); !strings.Contains(body, title) {
			t.Fatalf("project member: the issue is missing from the ranking: %s", body)
		}
		if body := get(testHandler.GetDashboardUsageByIssue, path, f.insider, secret); !strings.Contains(body, title) {
			t.Fatalf("project member: the project filter lost the issue: %s", body)
		}
		for name, userID := range map[string]string{"outsider": f.outsider, "guest": guest, "workspace admin outside the project": f.outsideAdmin} {
			if body := get(testHandler.GetDashboardUsageByIssue, path, userID, ""); strings.Contains(body, title) {
				t.Fatalf("%s: the private issue title is in the ranking: %s", name, body)
			}
			if got := rows(get(testHandler.GetDashboardUsageByIssue, path, userID, secret)); len(got) != 0 {
				t.Fatalf("%s: hidden project_id returned %d rows, want 0", name, len(got))
			}
		}
	})

	for _, ep := range []struct {
		name, path string
		h          http.HandlerFunc
	}{
		{"context by agent", "/api/dashboard/context/by-agent", testHandler.GetDashboardContextByAgent},
		{"context daily", "/api/dashboard/context/daily", testHandler.GetDashboardContextDaily},
	} {
		t.Run(ep.name, func(t *testing.T) {
			if got := rows(get(ep.h, ep.path, f.insider, secret)); len(got) == 0 {
				t.Fatal("project member: the project rollup is empty")
			}
			for name, userID := range map[string]string{"outsider": f.outsider, "guest": guest, "workspace admin outside the project": f.outsideAdmin} {
				if got := rows(get(ep.h, ep.path, userID, secret)); len(got) != 0 {
					t.Fatalf("%s: hidden project_id returned %d rows, want 0", name, len(got))
				}
				// Workspace totals stay complete: only the filter is refused.
				if userID == guest {
					continue
				}
				if got := rows(get(ep.h, ep.path, userID, "")); len(got) == 0 {
					t.Fatalf("%s: the workspace rollup lost the private project's run", name)
				}
			}
		})
	}
}
