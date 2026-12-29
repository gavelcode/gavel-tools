package dddcheck

import (
	"cmp"
	"slices"
	"strings"
)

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
	directory := directoryOf(source.Path)
	var findings []Finding
	for _, declared := range source.Types {
		message, reached := checking.messageOf[typeKey{directory: directory, name: declared.Name}]
		if !reached {
			continue
		}
		advice := "carry the typed identifier, parsed when the message is built"
		if message != declared.Name {
			advice = "carry the typed identifier in " + message + ", parsed when the message is built"
		}
		for _, field := range declared.Fields {
			if field.RawText && identityName(field.Name) {
				findings = append(findings, finding(RuleRawIdentity, source, field.Line, declared.Name+"."+field.Name, advice))
			}
		}
	}
	return findings
}

func indexMessageReach(config Config, files []File) map[typeKey]string {
	structs, messages := indexApplicationStructs(config, files)
	slices.SortFunc(messages, func(left, right typeKey) int {
		return cmp.Or(cmp.Compare(left.name, right.name), cmp.Compare(left.directory, right.directory))
	})
	reach := map[typeKey]string{}
	for _, message := range messages {
		reach[message] = message.name
	}
	for _, message := range messages {
		walkReached(structs, message, reach)
	}
	return reach
}

func indexApplicationStructs(config Config, files []File) (map[typeKey]Type, []typeKey) {
	structs := map[typeKey]Type{}
	var messages []typeKey
	for _, source := range files {
		directory := directoryOf(source.Path)
		if !matchesAny(directory, config.Application) {
			continue
		}
		for _, declared := range source.Types {
			if declared.Kind != KindStruct {
				continue
			}
			key := typeKey{directory: directory, name: declared.Name}
			structs[key] = declared
			if hasAnySuffix(declared.Name, config.Messages) {
				messages = append(messages, key)
			}
		}
	}
	return structs, messages
}

func walkReached(structs map[typeKey]Type, message typeKey, reach map[typeKey]string) {
	pending := []typeKey{message}
	for len(pending) > 0 {
		current := pending[0]
		pending = pending[1:]
		for _, field := range structs[current].Fields {
			for _, target := range field.Reaches {
				reached := typeKey{directory: target.Directory, name: target.Name}
				if _, declared := structs[reached]; !declared || target.Directory != message.directory {
					continue
				}
				if _, seen := reach[reached]; !seen {
					reach[reached] = message.name
					pending = append(pending, reached)
				}
			}
		}
	}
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

func checkQueryWrites(checking checkContext, source File) []Finding {
	directory := directoryOf(source.Path)
	kinds, inApplication := checking.packages[directory]
	if !inApplication || !kinds.query || kinds.command {
		return nil
	}
	var findings []Finding
	eachCallable(source, func(qualifier string, callable Callable) {
		for _, invocation := range callable.Calls {
			if isWritingName(invocation.Name) && checking.keepsThings(directory, invocation.Receiver) {
				findings = append(findings, finding(RuleQueryWrites, source, invocation.Line, qualifier+callable.Name,
					"a query changes nothing, and it calls "+invocation.Name+": make it a command, or drop the call"))
			}
		}
	})
	return findings
}

func (checking checkContext) keepsThings(directory string, receiver TypeRef) bool {
	if receiver.Name == "" {
		return false
	}
	if receiverScope, inDomain := checking.config.classifyDirectory(receiver.Directory); inDomain {
		return receiverScope.role == RoleRepositories || receiverScope.role == RoleAggregates
	}
	return receiver.Directory == directory && checking.gateways[typeKey{directory: directory, name: receiver.Name}]
}

func indexGateways(config Config, files []File) map[typeKey]bool {
	gateways := map[typeKey]bool{}
	for _, source := range files {
		directory := directoryOf(source.Path)
		if !matchesAny(directory, config.Application) {
			continue
		}
		for _, declared := range source.Types {
			if declared.Kind == KindInterface {
				gateways[typeKey{directory: directory, name: declared.Name}] = true
			}
		}
	}
	return gateways
}
