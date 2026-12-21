package valueobjects

type Money struct {
	cents int
}

func (money *Money) Add(cents int) {
	money.cents += cents
}

func (money Money) Cents() int {
	return money.cents
}
