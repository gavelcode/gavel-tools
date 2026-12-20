package nocomments

import (
	"regexp"
	"strings"
)

const (
	CommentRule      = "nocomments/comment"
	UnclassifiedRule = "nocomments/unclassified"

	CommentMessage      = "comments are not allowed: make the code say it"
	UnclassifiedMessage = "file type is neither checked for comments nor explicitly exempt"
)

type Violation struct {
	Path    string
	Line    int
	Column  int
	Rule    string
	Message string
}

var generatedMarker = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

func Check(filePath, source string) []Violation {
	classification := Classify(filePath)
	switch classification.Kind {
	case KindExempt:
		return nil
	case KindUnknown:
		return []Violation{{Path: filePath, Line: 1, Column: 1, Rule: UnclassifiedRule, Message: UnclassifiedMessage}}
	}
	if classification.Syntax == SyntaxGo && isGeneratedGo(source) {
		return nil
	}
	var violations []Violation
	for _, finding := range Find(classification.Syntax, source) {
		violations = append(violations, Violation{
			Path:    filePath,
			Line:    finding.Line,
			Column:  finding.Column,
			Rule:    CommentRule,
			Message: CommentMessage,
		})
	}
	return violations
}

func isGeneratedGo(source string) bool {
	for _, line := range strings.Split(source, "\n") {
		trimmed := strings.TrimRight(line, "\r")
		if generatedMarker.MatchString(trimmed) {
			return true
		}
		if strings.HasPrefix(trimmed, "package ") {
			return false
		}
	}
	return false
}
