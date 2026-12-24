package dddcheck

import "strings"

func identityName(name string) bool {
	if name == "id" || name == "ids" {
		return true
	}
	for _, suffix := range []string{"ID", "Id", "IDs", "Ids"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

func checkRawIdentity(checking checkContext, source File) []Finding {
	if !matchesAny(directoryOf(source.Path), checking.config.Application) {
		return nil
	}
	var findings []Finding
	for _, declared := range source.Types {
		if declared.Kind != KindStruct || !hasAnySuffix(declared.Name, checking.config.Messages) {
			continue
		}
		for _, field := range declared.Fields {
			if field.RawText && identityName(field.Name) {
				findings = append(findings, finding(RuleRawIdentity, source, field.Line, declared.Name+"."+field.Name,
					"carry the typed identifier, parsed when the message is built"))
			}
		}
	}
	return findings
}

func checkQueryLoads(checking checkContext, source File) []Finding {
	directory := directoryOf(source.Path)
	kinds, inApplication := checking.packages[directory]
	if !inApplication || !kinds.query || kinds.command {
		return nil
	}
	var findings []Finding
	for _, imported := range source.Imports {
		importedScope, inDomain := checking.config.classifyDirectory(imported.Path)
		if inDomain && (importedScope.role == RoleAggregates || importedScope.role == RoleRepositories) {
			findings = append(findings, finding(RuleQueryLoadsRoots, source, imported.Line, imported.Path,
				"a query reads a view through its own finder, not through "+string(importedScope.role)))
		}
	}
	return findings
}
