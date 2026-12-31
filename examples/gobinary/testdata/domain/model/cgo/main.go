package main

// #include "answer.h"
import "C"

import "os"

type Plate struct {
	Number string
}

func main() {
	os.Remove("plate")
	_ = C.answer()
	_ = Plate{}
}
