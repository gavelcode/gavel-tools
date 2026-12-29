package dddcheck

import (
	"errors"

	"github.com/gavelcode/gavel-tools/lint/archtest"
)

const firstLine = 1

func (config Config) contextOf(directory string) string {
	owner, _ := config.resolveContext(directory)
	return owner
}

func (config Config) resolveContext(directory string) (string, error) {
	layers := make(map[string][]string, len(config.Contexts))
	everyContext := make([]archtest.Rule, 0, len(config.Contexts))
	for _, declared := range config.Contexts {
		layers[declared.Name] = []string{declared.Path}
		everyContext = append(everyContext, archtest.Rule{Source: declared.Name})
	}
	return archtest.ResolveLayer(directory, layers, everyContext)
}

func ambiguousContext(source File, line int, directory string, err error) []Finding {
	var ambiguous *archtest.AmbiguousLayerError
	if !errors.As(err, &ambiguous) {
		return nil
	}
	return []Finding{finding(RuleForeignContext, source, line, directory,
		"claimed equally by contexts "+ambiguous.DescribeClaims()+": make one of their paths more specific")}
}

func (config Config) tableOwners() map[string]string {
	owners := map[string]string{}
	for _, declared := range config.Contexts {
		for _, table := range declared.Tables {
			owners[NormaliseTable(table)] = declared.Name
		}
	}
	return owners
}

func checkForeignContext(checking checkContext, source File) []Finding {
	config := checking.config
	directory := directoryOf(source.Path)
	ownContext, err := config.resolveContext(directory)
	if err != nil {
		return ambiguousContext(source, firstLine, directory, err)
	}
	if ownContext == "" {
		return nil
	}
	fromInfrastructure := matchesAny(directory, config.Infrastructure)
	var findings []Finding
	for _, imported := range source.Imports {
		other, err := config.resolveContext(imported.Path)
		if err != nil {
			findings = append(findings, ambiguousContext(source, imported.Line, imported.Path, err)...)
			continue
		}
		if other == "" || other == ownContext || matchesAny(imported.Path, config.Published) {
			continue
		}
		if fromInfrastructure && matchesAny(imported.Path, config.Application) {
			continue
		}
		findings = append(findings, finding(RuleForeignContext, source, imported.Line, imported.Path,
			"context "+ownContext+" imports context "+other+": ask the application of "+other+" from an infrastructure package of "+ownContext+
				", or share a published package"))
	}
	return findings
}

func checkContextInSharedCode(checking checkContext, source File) []Finding {
	config := checking.config
	if !matchesAny(directoryOf(source.Path), config.ContextFree) {
		return nil
	}
	var findings []Finding
	for _, imported := range source.Imports {
		if other := config.contextOf(imported.Path); other != "" {
			findings = append(findings, finding(RuleContextInShared, source, imported.Line, imported.Path,
				"shared code does not know the context "+other+": the context depends on it, not the other way round"))
		}
	}
	return findings
}

func checkForeignTables(checking checkContext, source File) []Finding {
	config := checking.config
	ownContext := config.contextOf(directoryOf(source.Path))
	if ownContext == "" || len(source.SQL) == 0 {
		return nil
	}
	var findings []Finding
	for _, reference := range source.SQL {
		for _, table := range reference.Tables {
			normalised := NormaliseTable(table)
			if message := tableMessage(checking.owners, ownContext, normalised); message != "" {
				findings = append(findings, finding(RuleForeignTable, source, reference.Line, normalised, message))
			}
		}
	}
	return findings
}

func tableMessage(owners map[string]string, ownContext, table string) string {
	owner, declared := owners[table]
	switch {
	case declared && owner != ownContext:
		return "table of context " + owner + " used from context " + ownContext + ": ask the application of " + owner
	case !declared && len(owners) > 0:
		return "no context declares this table: declare who owns it in ddd.contexts"
	}
	return ""
}

func checkSQLDecisions(checking checkContext, source File) []Finding {
	if !matchesAny(directoryOf(source.Path), checking.config.Infrastructure) {
		return nil
	}
	var findings []Finding
	for _, reference := range source.SQLDecisions {
		findings = append(findings, finding(RuleSQLDecides, source, reference.Line, reference.Decision,
			"the query decides with a written word: the words belong to the domain, so pass them as parameters"))
	}
	return findings
}
