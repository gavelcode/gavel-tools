package main

import (
	"os"

	"github.com/gavelcode/gavel-tools/examples/gobinary/testdata/infra/store"
)

type Plate struct {
	Number string
}

func main() {
	os.Remove(store.Open())
	Release()
	_ = Gate{}
	_ = Plate{}
}
