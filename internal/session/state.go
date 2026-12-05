package session

import (
	"fmt"
	"strconv"
)

// Message is one reconstructed user or assistant message.
type Message struct {
	Turn int
	Role string
	Text string
}

// ToolCall is one reconstructed tool call and optional result.
type ToolCall struct {
	Turn   int
	ID     string
	Name   string
	Args   map[string]any
	Result map[string]any
	Status string
}

// State is the reconstructed session state at a sequence number.
type State struct {
	Seq       uint64
	Messages  []Message
	ToolCalls []ToolCall
	Workspace Tree
}

// StateAt reconstructs conversation and workspace state at seq. Workspace is
// the latest tree at or before seq plus any workspace.change records after it.
func (s *Session) StateAt(seq uint64) (State, error) {
	records, err := s.Records()
	if err != nil {
		return State{}, err
	}
	state := State{Seq: seq, Workspace: Tree{Entries: map[string]Entry{}}}
	var snapshotAt uint64
	for _, rec := range records {
		if rec.Seq > seq {
			break
		}
		switch rec.Type {
		case TypeWorkspaceSnapshot:
			ref, _ := rec.Attrs[AttrWorkspaceTree].(string)
			if ref == "" {
				continue
			}
			tree, err := s.Workspace.LoadTree(ref)
			if err != nil {
				return State{}, err
			}
			state.Workspace = tree
			snapshotAt = rec.Seq
		case TypeWorkspaceChange:
			if rec.Seq > snapshotAt {
				applyChange(&state.Workspace, rec.Attrs)
			}
		case TypeMessage:
			text := ""
			if rec.Payload != "" {
				if b, err := s.Payloads.Get(rec.Payload); err == nil {
					text = string(b)
				}
			}
			state.Messages = append(state.Messages, Message{
				Turn: rec.Turn,
				Role: fmt.Sprint(rec.Attrs[AttrMessageRole]),
				Text: text,
			})
		case TypeToolCall, TypeToolResult:
			id := fmt.Sprint(rec.Attrs["gen_ai.tool.call.id"])
			name := fmt.Sprint(rec.Attrs["gen_ai.tool.name"])
			idx := -1
			for i := range state.ToolCalls {
				if state.ToolCalls[i].ID == id && id != "" {
					idx = i
					break
				}
			}
			if rec.Type == TypeToolCall {
				state.ToolCalls = append(state.ToolCalls, ToolCall{
					Turn: rec.Turn, ID: id, Name: name,
					Args:   mapValue(rec.Attrs["gen_ai.tool.call.arguments"]),
					Status: rec.Status,
				})
				continue
			}
			if idx < 0 {
				continue
			}
			state.ToolCalls[idx].Result = mapValue(rec.Attrs["gen_ai.tool.call.result"])
			state.ToolCalls[idx].Status = rec.Status
		}
	}
	return state, nil
}

func applyChange(tree *Tree, attrs map[string]any) {
	op := fmt.Sprint(attrs[AttrWorkspaceOp])
	path := fmt.Sprint(attrs[AttrWorkspacePath])
	if path == "" {
		return
	}
	switch op {
	case "delete":
		delete(tree.Entries, path)
	case "rename":
		from := fmt.Sprint(attrs[AttrWorkspaceFrom])
		to := fmt.Sprint(attrs[AttrWorkspaceTo])
		if e, ok := tree.Entries[from]; ok {
			delete(tree.Entries, from)
			tree.Entries[to] = e
		}
	case "mkdir", "write":
		entry := Entry{
			Type:   attrString(attrs, AttrWorkspaceType),
			Blob:   attrString(attrs, AttrWorkspaceBlob),
			Target: attrString(attrs, AttrWorkspaceTarget),
		}
		if n, err := strconv.Atoi(fmt.Sprint(attrs[AttrWorkspaceMode])); err == nil {
			entry.Mode = uint32(n)
		}
		tree.Entries[path] = entry
	}
}

func attrString(attrs map[string]any, key string) string {
	if v, ok := attrs[key]; ok {
		return fmt.Sprint(v)
	}
	return ""
}

func mapValue(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}
