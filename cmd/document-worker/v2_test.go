package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProtocolV2SessionAndReports(t *testing.T) {
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Version int `json:"protocol_version"`
		}
		if !strings.HasPrefix(r.URL.Path, "/worker/v1/") || json.NewDecoder(r.Body).Decode(&req) != nil || req.Version != 2 {
			t.Errorf("invalid %s %s version %d", r.Method, r.URL.Path, req.Version)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"protocol_version": 2, "session_id": "session", "session_token": "token",
			"lease_expires_at": time.Now().Add(time.Minute), "assignments": []any{},
		})
	}), nil)
	ctx := context.Background()
	asgn := assignmentJSON{AttemptID: "test", AttemptToken: "attempt"}
	if _, err := c.hello(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.postHeartbeat(ctx, protocolOnlyBody()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.pull(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.renew(ctx, asgn); err != nil {
		t.Fatal(err)
	}
	if err := c.postProgress(ctx, asgn, 99); err != nil {
		t.Fatal(err)
	}
	if err := c.postStopped(ctx, asgn, "cancel"); err != nil {
		t.Fatal(err)
	}
	if err := c.fail(ctx, asgn, "engine_error", "test"); err != nil {
		t.Fatal(err)
	}
	if err := c.deleteSession(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestRejectOldHello(t *testing.T) {
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"protocol_version":1,"session_id":"old","session_token":"token"}`))
	}), nil)
	if _, err := c.hello(context.Background()); err == nil || c.sessionID != "" {
		t.Fatal("accepted a v1 session")
	}
}

func TestInvalidV2AssignmentFailsBeforeFileAccess(t *testing.T) {
	for _, tc := range []struct {
		capability     string
		version        int
		params, reason string
	}{
		{"octoconv.render.document", 1, "{}", "capability"},
		{"octoconv.convert.document", 2, "{}", "capability"},
		{"octoconv.convert.document", 1, "null", "parameters"},
		{"octoconv.convert.document", 1, "[]", "parameters"},
		{"octoconv.convert.document", 1, `{"pdf_profile":"pdf/a-2b"}`, "parameters"},
	} {
		t.Run(tc.capability+tc.params, func(t *testing.T) {
			var reports atomic.Int32
			c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body failJSON
				if r.Method != "POST" || r.URL.Path != "/worker/v1/attempts/id/fail" || json.NewDecoder(r.Body).Decode(&body) != nil || body.ProtocolVersion != 2 || body.Message != tc.reason {
					t.Errorf("unexpected %s %s, message %q", r.Method, r.URL.Path, body.Message)
				}
				reports.Add(1)
				w.WriteHeader(http.StatusNoContent)
			}), nil)
			c.operation = "convert"
			a := assignmentJSON{AttemptID: "id", AttemptToken: "attempt", CapabilityID: tc.capability, CapabilityVersion: tc.version, Parameters: json.RawMessage(tc.params)}
			if err := c.runAssignment(t.Context(), a, controlJSON{}); err != nil || reports.Load() != 1 {
				t.Fatalf("report count %d, error %v", reports.Load(), err)
			}
		})
	}
}
