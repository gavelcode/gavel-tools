package ledger

import (
	"example.test/examples/dddcheck/testdata/shop/billing/application/quote"
	"example.test/examples/dddcheck/testdata/shop/billing/domain/aggregates/invoice"
)

const unpaid = "SELECT id FROM invoices WHERE paid = false"

func Unpaid() (invoice.Invoice, quote.Query) {
	return invoice.Invoice{}, quote.Query{}
}

func Statement() string {
	return unpaid
}
