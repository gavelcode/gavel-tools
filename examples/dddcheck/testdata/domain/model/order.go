package model

type Total int

type Order struct {
	total Total
}

func NewOrder(total Total) Order {
	return Order{total: total}
}

func (order Order) Total() Total {
	return order.total
}
