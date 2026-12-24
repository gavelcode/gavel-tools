package order

type Line struct{ sku string }

func (line Line) SKU() string {
	return line.sku
}

type Order struct {
	note  string
	lines []Line
}

func (order *Order) SetNote(note string) {
	order.note = note
}

func (order Order) Lines() []Line {
	return order.lines
}
