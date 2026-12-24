package list

import "example.test/examples/dddcheck/testdata/shop/sales/domain/aggregates/order"

type Query struct{}

func Run(query Query) []order.Line {
	var found order.Order
	return found.Lines()
}
