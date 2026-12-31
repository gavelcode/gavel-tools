package main

import (
	"os"

	"github.com/gavelcode/gavel-tools/examples/gobinary/testdata/infra/store"
)

type Gate struct {
	Open bool
}

func Release() {
	os.Remove(store.Open())
}
