package procgroup

import "bytes"

type Buffer struct {
	buf bytes.Buffer
	max int
}

func NewBuffer(max int) *Buffer { return &Buffer{max: max} }
func (b *Buffer) Write(p []byte) (int, error) {
	if remaining := b.max - b.buf.Len(); remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else { _, _ = b.buf.Write(p) }
	}
	return len(p), nil
}
func (b *Buffer) String() string { return b.buf.String() }
