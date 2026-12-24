package services

import (
	"example.test/examples/dddcheck/testdata/shop/sales/domain/aggregates/order"
	"example.test/examples/dddcheck/testdata/shop/sales/domain/repositories"
)

func Reprice(orders repositories.Orders, current order.Order) error {
	return orders.Save(current)
}
