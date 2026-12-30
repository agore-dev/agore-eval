package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/util"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const Schema = "agore-eval.session/v1"

type Manifest struct {
	Schema          string `json:"schema"`
	SessionID       string `json:"session_id"`
	TraceID         string `json:"trace_id"`
	Protocol        string `json:"protocol"`
	ProtocolVersion string `json:"protocol_version,omitempty"`
	Semconv         string `json:"semconv,omitempty"`
	ConfigHash      string `json:"config_hash,omitempty"`
}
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
type Session struct {
	Dir       string
	Manifest  Manifest
	Payloads  *PayloadStore
	Workspace *Workspace
	mu        sync.Mutex
	f         *os.File
	w         *bufio.Writer
	writable  bool
	seq       uint64
}

func Create(dir string, m Manifest) (*Session, error) {
	if m.Schema == "" { m.Schema = Schema }
	if m.SessionID == "" { m.SessionID = util.NewID("ses") }
	if m.TraceID == "" { m.TraceID = util.NewID("tr") }
	if err := os.MkdirAll(dir, 0o755); err != nil { return nil, err }
	if err := util.WriteJSON(filepath.Join(dir, "manifest.json"), m); err != nil { return nil, err }
	f, err := os.OpenFile(filepath.Join(dir, "session.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil { return nil, err }
	return &Session{Dir: dir, Manifest: m, Payloads: &PayloadStore{dir: filepath.Join(dir, "payloads")},
		Workspace: NewWorkspace(filepath.Join(dir, "workspace")), f: f, w: bufio.NewWriterSize(f, 64*1024), writable: true}, nil
}
func Read(dir string) (*Session, error) {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil { return nil, err }
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil { return nil, err }
	s := &Session{Dir: dir, Manifest: m, Payloads: &PayloadStore{dir: filepath.Join(dir, "payloads")}, Workspace: NewWorkspace(filepath.Join(dir, "workspace"))}
	records, err := readRecords(dir)
	if err != nil { return nil, err }
	if n := len(records); n > 0 { s.seq = records[n-1].Seq }
	return s, nil
}
func Open(dir string) (*Session, error) { return Read(dir) }
func OpenWriter(dir string) (*Session, error) {
	s, err := Read(dir)
	if err != nil { return nil, err }
	f, err := os.OpenFile(filepath.Join(dir, "session.jsonl"), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil { return nil, err }
	s.f, s.w, s.writable = f, bufio.NewWriterSize(f, 64*1024), true
	return s, nil
}
func (s *Session) Emit(rec Record) (Record, error) { return s.Append(rec) }
func (s *Session) EmitPayload(rec Record, payload []byte) (Record, error) {
	if len(payload) > 0 {
		ref, err := s.Payloads.Put(redact.Bytes(payload))
		if err != nil { return rec, err }
		rec.Payload = ref
	}
	return s.Append(rec)
}
func (s *Session) PutPayload(b []byte) (string, error) { return s.Payloads.Put(b) }
func (s *Session) Append(rec Record) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.writable || s.w == nil { return rec, fmt.Errorf("session: read-only") }
	if rec.Seq == 0 {
		s.seq++
		rec.Seq = s.seq
	} else if rec.Seq > s.seq { s.seq = rec.Seq }
	if rec.Time.IsZero() { rec.Time = time.Now().UTC() }
	if rec.Type == "" { return rec, fmt.Errorf("session: record type is required") }
	if len(rec.Attrs) > 0 {
		clean := make(map[string]any, len(rec.Attrs))
		for k, v := range rec.Attrs {
			if k == "url.full" {
				if raw, ok := v.(string); ok {
					clean[k] = redact.SanitizeURL(raw)
					continue
				}
			}
			clean[k] = redact.Value(v)
		}
		rec.Attrs = clean
	}
	b, err := json.Marshal(rec)
	if err != nil { return rec, err }
	if _, err := s.w.Write(append(b, '\n')); err != nil { return rec, err }
	return rec, nil
}
func (s *Session) Records() ([]Record, error) {
	s.mu.Lock()
	if s.w != nil {
		if err := s.w.Flush(); err != nil {
			s.mu.Unlock()
			return nil, err
		}
	}
	s.mu.Unlock()
	return readRecords(s.Dir)
}
func readRecords(dir string) ([]Record, error) {
	b, err := os.ReadFile(filepath.Join(dir, "session.jsonl"))
	if err != nil {
		if os.IsNotExist(err) { return nil, nil }
		return nil, err
	}
	var out []Record
	for _, line := range splitLines(b) {
		if len(line) == 0 { continue }
		var rec Record
		if err := json.Unmarshal(line, &rec); err != nil { return nil, fmt.Errorf("decode session record: %w", err) }
		out = append(out, rec)
	}
	return out, nil
}
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var err error
	if s.w != nil {
		err = s.w.Flush()
		s.w = nil
	}
	if s.f != nil {
		if cerr := s.f.Close(); err == nil { err = cerr }
		s.f = nil
	}
	return err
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
	if start < len(b) { out = append(out, b[start:]) }
	return out
}
func NewID(prefix string) string { return util.NewID(prefix) }
