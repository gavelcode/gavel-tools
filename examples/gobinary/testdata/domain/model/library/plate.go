package library

import (
	"os"

	"github.com/gavelcode/gavel-tools/examples/gobinary/testdata/infra/store"
)

type Plate struct {
	Number string
}

func Clear() {
	os.Remove(store.Open())
}
