package invoice

type Invoice struct{ total int }

func (invoice Invoice) Total() int {
	return invoice.total
}
