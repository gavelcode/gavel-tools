package dddcheck

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

func writingNames() []string {
	return []string{"Save", "Delete", "Remove", "Update", "Store", "Insert", "Add"}
}

func isWritingName(name string) bool {
	for _, word := range writingNames() {
		remainder, found := strings.CutPrefix(name, word)
		if !found {
			continue
		}
		if remainder == "" {
			return true
		}
		next, _ := utf8.DecodeRuneInString(remainder)
		if unicode.IsUpper(next) {
			return true
		}
	}
	return false
}

func eachCallable(source File, visit func(qualifier string, callable Callable)) {
	for _, function := range source.Functions {
		visit("", function.Callable)
	}
	for _, method := range source.Methods {
		visit(method.Owner+".", method.Callable)
	}
}

type repositoryWrite struct {
	path       string
	line       int
	symbol     string
	repository TypeRef
}

func (write repositoryWrite) label() string {
	return write.repository.Directory + "." + write.repository.Name
}

func compareWrites(left, right repositoryWrite) int {
	return cmp.Or(
		cmp.Compare(left.path, right.path),
		cmp.Compare(left.line, right.line),
		cmp.Compare(left.label(), right.label()),
		cmp.Compare(left.symbol, right.symbol),
	)
}

func indexRepositoryWrites(config Config, files []File) map[string][]repositoryWrite {
	writes := map[string][]repositoryWrite{}
	for _, source := range files {
		directory := directoryOf(source.Path)
		if !matchesAny(directory, config.Application) {
			continue
		}
		eachCallable(source, func(qualifier string, callable Callable) {
			for _, invocation := range callable.Calls {
				receiverScope, inDomain := config.classifyDirectory(invocation.Receiver.Directory)
				if !isWritingName(invocation.Name) || !inDomain || receiverScope.role != RoleRepositories {
					continue
				}
				writes[directory] = append(writes[directory], repositoryWrite{
					path: source.Path, line: invocation.Line, symbol: qualifier + callable.Name, repository: invocation.Receiver,
				})
			}
		})
	}
	for _, list := range writes {
		slices.SortFunc(list, compareWrites)
	}
	return writes
}

func checkSeveralRepositories(checking checkContext, source File) []Finding {
	writes := checking.writes[directoryOf(source.Path)]
	if len(writes) == 0 {
		return nil
	}
	first := writes[0]
	var findings []Finding
	for _, write := range writes {
		if write.path != source.Path || write.repository == first.repository {
			continue
		}
		findings = append(findings, finding(RuleSeveralAggregates, source, write.line, write.symbol,
			"writes to "+write.label()+" after "+first.label()+": one use case changes one aggregate, and the rest follows from a rule or an event"))
	}
	return findings
}
