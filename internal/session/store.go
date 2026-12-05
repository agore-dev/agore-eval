// Package session stores a complete, replayable agent session.
//
// A session is a directory:
//
//	manifest.json
//	session.jsonl
//	payloads/<sha256>
//	workspace/trees/<sha256>.json
//	workspace/blobs/<sha256>
//
// Protocol messages and semantic events live in the same append-only log.
// Semantic events may reference protocol records with src instead of copying
// their payloads.
package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const Schema = "agore-eval.session/v1"

// Manifest identifies one session and pins the formats needed to read it.
type Manifest struct {
	Schema          string `json:"schema"`
	SessionID       string `json:"session_id"`
	TraceID         string `json:"trace_id"`
	Protocol        string `json:"protocol"`
	ProtocolVersion string `json:"protocol_version,omitempty"`
	Semconv         string `json:"semconv,omitempty"`
	ConfigHash      string `json:"config_hash,omitempty"`
}

// Type is a record type in session.jsonl.
type Type string

const (
	TypeSessionStart      Type = "session.start"
	TypeProtocol          Type = "protocol"
	TypeMessage           Type = "message"
	TypeModel             Type = "model"
	TypeToolCall          Type = "tool.call"
	TypeToolResult        Type = "tool.result"
	TypeUsage             Type = "usage"
	TypeWorkspaceChange   Type = "workspace.change"
	TypeWorkspaceSnapshot Type = "workspace.snapshot"
	TypeError             Type = "error"
)

// Attribute keys used by the session record contract.
const (
	AttrProtocolDirection = "eval.protocol.direction"
	AttrMessageRole       = "eval.message.role"
	AttrMessageID         = "eval.message.id"
	AttrWorkspaceOp       = "eval.workspace.op"
	AttrWorkspacePath     = "eval.workspace.path"
	AttrWorkspaceFrom     = "eval.workspace.from"
	AttrWorkspaceTo       = "eval.workspace.to"
	AttrWorkspaceBlob     = "eval.workspace.blob"
	AttrWorkspaceMode     = "eval.workspace.mode"
	AttrWorkspaceType     = "eval.workspace.type"
	AttrWorkspaceTarget   = "eval.workspace.target"
	AttrWorkspaceTree     = "eval.workspace.tree"
)

// Record is one line in session.jsonl.
type Record struct {
	Seq     uint64         `json:"seq"`
	Time    time.Time      `json:"ts"`
	DurMS   int64          `json:"dur_ms,omitempty"`
	Turn    int            `json:"turn,omitempty"`
	Type    Type           `json:"type"`
	Span    string         `json:"span,omitempty"`
	Parent  string         `json:"parent,omitempty"`
	Status  string         `json:"status,omitempty"`
	Src     []uint64       `json:"src,omitempty"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Payload string         `json:"payload,omitempty"`
}

// Session is an open append-only session log.
type Session struct {
	Dir       string
	Manifest  Manifest
	Payloads  *PayloadStore
	Workspace *Workspace

	mu  sync.Mutex
	f   *os.File
	seq uint64
}

// Create initializes a session directory and writes its manifest.
func Create(dir string, m Manifest) (*Session, error) {
	if m.Schema == "" {
		m.Schema = Schema
	}
	if m.SessionID == "" {
		m.SessionID = NewID("ses")
	}
	if m.TraceID == "" {
		m.TraceID = NewID("tr")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := writeJSON(filepath.Join(dir, "manifest.json"), m); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "session.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, err
	}
	return &Session{
		Dir:       dir,
		Manifest:  m,
		Payloads:  &PayloadStore{dir: filepath.Join(dir, "payloads")},
		Workspace: NewWorkspace(filepath.Join(dir, "workspace")),
		f:         f,
	}, nil
}

// Open reads a session directory.
func Open(dir string) (*Session, error) {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "session.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	s := &Session{
		Dir:       dir,
		Manifest:  m,
		Payloads:  &PayloadStore{dir: filepath.Join(dir, "payloads")},
		Workspace: NewWorkspace(filepath.Join(dir, "workspace")),
		f:         f,
	}
	records, err := s.Records()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if n := len(records); n > 0 {
		s.seq = records[n-1].Seq
	}
	return s, nil
}

// Emit appends a record. Payload, when set, is an existing CAS reference.
func (s *Session) Emit(rec Record) (Record, error) {
	return s.Append(rec)
}

// EmitPayload stores payload bytes and appends a record referencing them.
func (s *Session) EmitPayload(rec Record, payload []byte) (Record, error) {
	if len(payload) > 0 {
		ref, err := s.Payloads.Put(payload)
		if err != nil {
			return rec, err
		}
		rec.Payload = ref
	}
	return s.Append(rec)
}

// PutPayload stores bytes in the session payload CAS.
func (s *Session) PutPayload(b []byte) (string, error) {
	return s.Payloads.Put(b)
}

// Append assigns sequence/time and writes one JSON line.
func (s *Session) Append(rec Record) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.Seq == 0 {
		s.seq++
		rec.Seq = s.seq
	} else if rec.Seq > s.seq {
		s.seq = rec.Seq
	}
	if rec.Time.IsZero() {
		rec.Time = time.Now().UTC()
	}
	if rec.Type == "" {
		return rec, fmt.Errorf("session: record type is required")
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return rec, err
	}
	if _, err := s.f.Write(append(b, '\n')); err != nil {
		return rec, err
	}
	if err := s.f.Sync(); err != nil {
		return rec, err
	}
	return rec, nil
}

// Records reads all records in order.
func (s *Session) Records() ([]Record, error) {
	b, err := os.ReadFile(filepath.Join(s.Dir, "session.jsonl"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Record
	for _, line := range splitLines(b) {
		if len(line) == 0 {
			continue
		}
		var rec Record
		if err := json.Unmarshal(line, &rec); err != nil {
			return nil, fmt.Errorf("decode session record: %w", err)
		}
		out = append(out, rec)
	}
	return out, nil
}

// Close flushes and closes the log.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f == nil {
		return nil
	}
	err := s.f.Close()
	s.f = nil
	return err
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func splitLines(b []byte) [][]byte {
	var out [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			out = append(out, b[start:i])
			start = i + 1
		}
	}
	if start < len(b) {
		out = append(out, b[start:])
	}
	return out
}

// NewID returns a time-sortable id.
func NewID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return fmt.Sprintf("%s_%s%s", prefix, time.Now().UTC().Format("20060102T150405"), hex.EncodeToString(b)[:8])
}
