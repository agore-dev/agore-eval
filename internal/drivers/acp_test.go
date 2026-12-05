package drivers

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/coder/acp-go-sdk"
)

func TestACP(t *testing.T) {
	ws := t.TempDir()
	sess, err := session.Create(filepath.Join(t.TempDir(), "session"), session.Manifest{Protocol: "acp"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := (ACP{}).Run(context.Background(), &Context{
		RunID: "run-1",
		Case: core.CaseSpec{ID: "case-1", Turns: []core.TurnSpec{
			{Input: "one"}, {Input: "two"},
		}},
		Workspace: ws,
		Command:   []string{os.Args[0], "-test.run=TestACPHelperProcess"},
		Env:       map[string]string{"GO_WANT_ACP_HELPER": "1"},
		Session:   sess,
		Timeout:   10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Final != "done 2" {
		t.Fatalf("final = %q", out.Final)
	}
	if out.SessionID != "session-1" {
		t.Fatalf("session = %q", out.SessionID)
	}
	records, err := sess.Records()
	if err != nil {
		t.Fatal(err)
	}
	var protocol, messages, toolCall, toolResult bool
	for _, rec := range records {
		switch rec.Type {
		case session.TypeProtocol:
			protocol = true
		case session.TypeMessage:
			messages = true
		case session.TypeToolCall:
			toolCall = rec.Attrs["gen_ai.tool.name"] == "list_dir"
		case session.TypeToolResult:
			toolResult = rec.Attrs["gen_ai.tool.call.id"] == "call-1"
		}
	}
	if !protocol || !messages || !toolCall || !toolResult {
		t.Fatalf("records = %+v", records)
	}
	replayed, err := (ACP{}).RunReplay(context.Background(), &Context{
		Case: core.CaseSpec{ID: "case-1", Turns: []core.TurnSpec{
			{Input: "one"}, {Input: "two"},
		}},
		Workspace: ws,
		Session:   sess,
		Timeout:   10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Final != "done 2" {
		t.Fatalf("replayed = %+v", replayed)
	}
}

type helperAgent struct {
	conn    *acp.AgentSideConnection
	prompts int
}

func TestACPHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_ACP_HELPER") != "1" {
		return
	}
	agent := &helperAgent{}
	agent.conn = acp.NewAgentSideConnection(agent, os.Stdout, os.Stdin)
	<-agent.conn.Done()
	os.Exit(0)
}

func (a *helperAgent) Initialize(context.Context, acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{ProtocolVersion: acp.ProtocolVersionNumber}, nil
}
func (a *helperAgent) Authenticate(context.Context, acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, nil
}
func (a *helperAgent) Logout(context.Context, acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, nil
}
func (a *helperAgent) Cancel(context.Context, acp.CancelNotification) error { return nil }
func (a *helperAgent) CloseSession(context.Context, acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	return acp.CloseSessionResponse{}, nil
}
func (a *helperAgent) DeleteSession(context.Context, acp.DeleteSessionRequest) (acp.DeleteSessionResponse, error) {
	return acp.DeleteSessionResponse{}, nil
}
func (a *helperAgent) ListSessions(context.Context, acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	return acp.ListSessionsResponse{}, nil
}
func (a *helperAgent) ResumeSession(context.Context, acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	return acp.ResumeSessionResponse{}, nil
}
func (a *helperAgent) SetSessionConfigOption(context.Context, acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	return acp.SetSessionConfigOptionResponse{}, nil
}
func (a *helperAgent) SetSessionMode(context.Context, acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	return acp.SetSessionModeResponse{}, nil
}
func (a *helperAgent) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	return acp.NewSessionResponse{SessionId: "session-1"}, nil
}
func (a *helperAgent) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	a.prompts++
	if a.prompts > 1 {
		if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
			SessionId: params.SessionId,
			Update: acp.SessionUpdate{AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
				SessionUpdate: "agent_message_chunk",
				Content:       acp.TextBlock("done 2"),
			}},
		}); err != nil {
			return acp.PromptResponse{}, err
		}
		return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
	}
	name := "list_dir"
	raw := json.RawMessage(`{"path":"."}`)
	if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: params.SessionId,
		Update: acp.SessionUpdate{ToolCall: &acp.SessionUpdateToolCall{
			SessionUpdate: "tool_call",
			ToolCallId:    "call-1",
			Title:         "list_dir",
			Name:          &name,
			RawInput:      raw,
			Status:        acp.ToolCallStatusPending,
		}},
	}); err != nil {
		return acp.PromptResponse{}, err
	}
	if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: params.SessionId,
		Update: acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
			SessionUpdate: "tool_call_update",
			ToolCallId:    "call-1",
			Status:        acp.PatchSet(acp.ToolCallStatusCompleted),
			RawOutput:     acp.PatchSet(json.RawMessage(`{"ok":true}`)),
		}},
	}); err != nil {
		return acp.PromptResponse{}, err
	}
	if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: params.SessionId,
		Update: acp.SessionUpdate{AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
			SessionUpdate: "agent_message_chunk",
			Content:       acp.TextBlock("done 1"),
		}},
	}); err != nil {
		return acp.PromptResponse{}, err
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

func TestACPPermissionPolicy(t *testing.T) {
	params := acp.RequestPermissionRequest{Options: []acp.PermissionOption{
		{Kind: acp.PermissionOptionKindAllowOnce, OptionId: "allow"},
		{Kind: acp.PermissionOptionKindRejectOnce, OptionId: "reject"},
	}}
	for _, tc := range []struct {
		policy string
		want   acp.PermissionOptionId
	}{
		{"allow", "allow"},
		{"deny", "reject"},
	} {
		client := newACPClient(&Context{Permissions: tc.policy})
		resp, err := client.RequestPermission(context.Background(), params)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Outcome.Selected == nil || resp.Outcome.Selected.OptionId != tc.want {
			t.Fatalf("policy %s outcome = %+v", tc.policy, resp.Outcome)
		}
	}
}
