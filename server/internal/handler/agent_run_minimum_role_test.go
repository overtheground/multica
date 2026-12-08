package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/middleware"
)

// A task token authenticates as the runtime owner, but its workspace role is
// the lowest of the people behind the run. The fork's own agent settings
// (`multica agent update --fresh-session-per-run`, `--context-cap-tokens`) go
// through the ordinary manage-agent check, so they follow that cap.
func TestAgentRunMinimumRole_ManagesAgentSessionSettings(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	target := createHandlerTestAgent(t, "min-role-target", nil)
	caller := createHandlerTestAgent(t, "min-role-caller", nil)
	taskID := insertHandlerTestTask(t, caller)
	runtimeOwner := parseUUID(testUserID)
	memberUser := parseUUID(createTestUserAndMember(t, "member"))
	adminUser := parseUUID(createTestUserAndMember(t, "admin"))
	var none pgtype.UUID

	update := func(run middleware.TaskRun) int {
		t.Helper()
		req := newRequest(http.MethodPut, "/api/agents/"+target, map[string]any{"fresh_session_per_run": true})
		req = withURLParam(req, "id", target)
		req.Header.Set("X-Actor-Source", "task_token")
		req.Header.Set("X-Agent-ID", caller)
		req.Header.Set("X-Task-ID", taskID)
		req = req.WithContext(middleware.WithTaskRun(req.Context(), run))
		w := httptest.NewRecorder()
		testHandler.UpdateAgent(w, req)
		return w.Code
	}
	callerOwner := parseUUID(testUserID)

	cases := []struct {
		name string
		run  middleware.TaskRun
		want int
	}{
		// Owner's runtime, owner triggered it: everyone behind the run is the owner.
		{"owner triggered its own run", middleware.NewTaskRun(runtimeOwner, callerOwner, runtimeOwner, none), http.StatusOK},
		// The people behind the run include an admin: still enough to manage agents.
		{"admin triggered", middleware.NewTaskRun(runtimeOwner, callerOwner, adminUser, none), http.StatusOK},
		// A member triggered the run on the owner's runtime: capped to member,
		// and the target agent is not theirs.
		{"member triggered", middleware.NewTaskRun(runtimeOwner, callerOwner, memberUser, none), http.StatusForbidden},
		// Nobody triggered it (autopilot, webhook, system): capped to member.
		{"nobody triggered", middleware.NewTaskRun(runtimeOwner, callerOwner, none, none), http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := update(tc.run); got != tc.want {
				t.Fatalf("UpdateAgent status = %d, want %d", got, tc.want)
			}
		})
	}
}
