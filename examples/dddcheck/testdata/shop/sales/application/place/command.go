package place

type Command struct {
	CustomerID string
	Note       string
	Items      []Item
}

type Item struct {
	ID       string
	Quantity int
}

type Receipt struct {
	OrderID string
	Lines   []ReceiptLine
}

type ReceiptLine struct {
	ProductID string
}
