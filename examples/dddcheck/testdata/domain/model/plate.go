package model

type Plate struct {
	Number string
	Region string
}

type PlateManager struct{}

func NewPlate(number string) Plate {
	return Plate{Number: number}
}
