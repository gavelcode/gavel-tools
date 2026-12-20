package nocomments_test

import "github.com/gavelcode/gavel-tools/lint/nocomments"

func lines(syntax nocomments.Syntax, source string) []int {
	found := []int{}
	for _, finding := range nocomments.Find(syntax, source) {
		found = append(found, finding.Line)
	}
	return found
}
