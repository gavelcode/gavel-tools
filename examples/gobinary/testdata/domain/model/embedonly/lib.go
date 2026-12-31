package main

import (
	"os"

	"github.com/gavelcode/gavel-tools/examples/gobinary/testdata/infra/store"
)

type Gate struct {
	Open bool
}

func main() {
	os.Remove(store.Open())
	_ = Gate{}
}
