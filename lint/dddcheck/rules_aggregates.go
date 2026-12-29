package dddcheck

import (
	"slices"
	"strings"
)

func checkAggregateSetters(_ checkContext, domainScope scope, source File) []Finding {
	if domainScope.role != RoleAggregates {
		return nil
	}
	var findings []Finding
	for _, method := range source.Methods {
		if isSetter(method) {
			findings = append(findings, finding(RuleAggregateSetter, source, method.Line, method.Owner+"."+method.Name,
				"a method that only stores what it is given is a setter: name the business operation or drop it"))
		}
	}
	return findings
}

func isSetter(method Method) bool {
	if !method.Public || !method.ReturnsNothing || len(method.Assignments) == 0 || method.OtherStatements != 0 {
		return false
	}
	return !slices.ContainsFunc(method.Assignments, func(assigned Assignment) bool { return assigned.From == AssignedFromOther })
}

func checkExposedCollections(checking checkContext, domainScope scope, source File) []Finding {
	if domainScope.role != RoleAggregates && domainScope.role != RoleValueObjects {
		return nil
	}
	var findings []Finding
	for _, method := range source.Methods {
		if !method.Public || len(method.ReturnedFields) == 0 {
			continue
		}
		owner, found := checking.types[typeKey{directory: directoryOf(source.Path), name: method.Owner}]
		if found && returnsCollection(owner.declared, method.ReturnedFields) {
			findings = append(findings, finding(RuleExposedCollection, source, method.Line, method.Owner+"."+method.Name,
				"the method hands out the collection it holds: return a copy"))
		}
	}
	return findings
}

func returnsCollection(owner Type, returned []string) bool {
	return slices.ContainsFunc(owner.Fields, func(field Field) bool {
		return field.Collection && slices.Contains(returned, field.Name)
	})
}

func checkAggregateImports(checking checkContext, domainScope scope, source File) []Finding {
	if domainScope.role != RoleAggregates {
		return nil
	}
	own := directoryOf(source.Path)
	var findings []Finding
	for _, imported := range source.Imports {
		importedScope, inDomain := checking.config.classifyDirectory(imported.Path)
		if !inDomain || importedScope.role != RoleAggregates || sameAggregate(own, imported.Path) {
			continue
		}
		findings = append(findings, finding(RuleAggregateUsesRoot, source, imported.Line, imported.Path,
			"an aggregate refers to another by its identity: hold the identifier, and let the application bring the two together"))
	}
	return findings
}

func sameAggregate(left, right string) bool {
	return left == right || strings.HasPrefix(left, right+pathSeparator) || strings.HasPrefix(right, left+pathSeparator)
}
