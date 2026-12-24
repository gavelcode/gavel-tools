package repositories

import "example.test/examples/dddcheck/testdata/shop/sales/domain/aggregates/order"

type Orders interface {
	Save(placed order.Order) error
}
