package drivers

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/coder/acp-go-sdk"
)

// RunReplay serves a recorded ACP protocol transcript to a fresh ACP client.
// It does not start the original agent or execute tools.
func (ACP) RunReplay(ctx context.Context, rc *Context) (*core.Outcome, error) {
	if rc.Session == nil {
		return nil, fmt.Errorf("acp replay requires a session")
	}
	records, err := rc.Session.Records()
	if err != nil {
		return nil, err
	}
	items := protocolItems(records, rc.Session.Payloads)
	if len(items) == 0 {
		return nil, fmt.Errorf("acp replay session has no protocol records")
	}

	clientInR, clientInW := io.Pipe()
	agentOutR, agentOutW := io.Pipe()
	clientCtx := *rc
	clientCtx.Session = nil
	clientCtx.Record = nil
	clientCtx.Turn = nil
	client := newACPClient(&clientCtx)
	conn := acp.NewClientSideConnection(client, clientInW, agentOutR)
	go replayProtocol(items, clientInR, agentOutW)

	start := time.Now()
	out := &core.Outcome{}
	if _, err := conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientCapabilities: acp.ClientCapabilities{
			Fs: acp.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true},
		},
		ClientInfo: &acp.Implementation{Name: "agore-eval", Version: "dev"},
	}); err != nil {
		return nil, fmt.Errorf("acp replay initialize: %w", err)
	}
	sess, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: rc.Workspace})
	if err != nil {
		return nil, fmt.Errorf("acp replay session/new: %w", err)
	}
	for i, turn := range rc.Case.CaseTurns() {
		client.beginTurn(i + 1)
		if _, err := conn.Prompt(ctx, acp.PromptRequest{
			SessionId: sess.SessionId,
			Prompt:    []acp.ContentBlock{acp.TextBlock(turn.Input)},
		}); err != nil {
			out.Error = err.Error()
			break
		}
		out.Final = client.finishTurn()
	}
	out.Usage.LatencyMS = time.Since(start).Milliseconds()
	return out, nil
}

type protocolItem struct {
	dir  string
	line []byte
}

func protocolItems(records []session.Record, payloads *session.PayloadStore) []protocolItem {
	var out []protocolItem
	for _, rec := range records {
		if rec.Type != session.TypeProtocol || rec.Payload == "" {
			continue
		}
		b, err := payloads.Get(rec.Payload)
		if err != nil {
			continue
		}
		dir := fmt.Sprint(rec.Attrs[session.AttrProtocolDirection])
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			out = append(out, protocolItem{dir: dir, line: []byte(line)})
		}
	}
	return out
}

func replayProtocol(items []protocolItem, clientIn io.Reader, agentOut io.WriteCloser) {
	defer agentOut.Close()
	reader := bufio.NewReader(clientIn)
	writer := bufio.NewWriter(agentOut)
	defer writer.Flush()
	index := 0
	for {
		if _, err := reader.ReadString('\n'); err != nil {
			return
		}
		for index < len(items) && items[index].dir != "client_to_agent" {
			index++
		}
		if index >= len(items) {
			return
		}
		index++ // consume the matching client message
		for index < len(items) && items[index].dir == "agent_to_client" {
			if _, err := writer.Write(append(items[index].line, '\n')); err != nil {
				return
			}
			index++
		}
		if err := writer.Flush(); err != nil {
			return
		}
	}
}
