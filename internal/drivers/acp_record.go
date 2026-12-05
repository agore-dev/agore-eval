package drivers

import (
	"io"

	"github.com/agore-dev/agore-eval/internal/session"
)

// recordingWriter/Reader capture ACP wire bytes before the SDK parses them.
type recordingWriter struct {
	w         io.Writer
	direction string
	rc        *Context
}

func (r recordingWriter) Write(p []byte) (int, error) {
	n, err := r.w.Write(p)
	if n > 0 {
		r.record(p[:n])
	}
	return n, err
}

type recordingReader struct {
	r         io.Reader
	direction string
	rc        *Context
}

func (r recordingReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		r.record(p[:n])
	}
	return n, err
}

func (r recordingWriter) record(b []byte) { recordProtocol(r.rc, r.direction, b) }
func (r recordingReader) record(b []byte) { recordProtocol(r.rc, r.direction, b) }

func recordProtocol(rc *Context, direction string, b []byte) {
	if rc == nil || rc.Session == nil || len(b) == 0 {
		return
	}
	payload := append([]byte(nil), b...)
	rec := session.Record{
		Type:  session.TypeProtocol,
		Attrs: map[string]any{session.AttrProtocolDirection: direction},
	}
	if rc.Turn != nil {
		rec.Turn = rc.Turn()
	}
	_, _ = rc.Session.EmitPayload(rec, payload)
}
