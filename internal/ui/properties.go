package ui

// Properties renders an aligned key/value block. Keys are left-aligned and
// share the same width; values are left-aligned unless RightValues is used.
type Properties struct {
	table *Table
}

func NewProperties() *Properties {
	return &Properties{table: NewTable("PROPERTY", "VALUE")}
}

func (p *Properties) Row(key, value string) *Properties {
	p.table.Row(key, value)
	return p
}

func (p *Properties) RightValues() *Properties {
	p.table.Right(1)
	return p
}

func (p *Properties) Render() string {
	return p.table.Render()
}
