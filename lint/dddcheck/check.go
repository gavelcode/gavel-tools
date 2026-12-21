package dddcheck

import (
	"cmp"
	"path"
	"slices"
)

const (
	RuleRoleFolder        = "D1-role-folder"
	RulePublicField       = "D2-public-field"
	RuleMutableValueObj   = "D3-mutable-value-object"
	RuleRepositoryTraits  = "D4-repository-only-traits"
	RuleServiceNoData     = "D5-service-without-data"
	RuleBannedName        = "D6-banned-name"
	RuleFreeFunction      = "D7-free-function"
	RuleRawFactoryParam   = "D8-raw-factory-parameter"
	RuleSerialisationUsed = "D9-serde-in-domain"
)

type Finding struct {
	Rule    string
	Path    string
	Line    int
	Symbol  string
	Message string
}

type rule struct {
	id    string
	check func(checking checkContext, domainScope scope, source File) []Finding
}

func rules() []rule {
	return []rule{
		{RuleRoleFolder, checkRoleFolder},
		{RulePublicField, checkPublicFields},
		{RuleMutableValueObj, checkMutableValueObjects},
		{RuleRepositoryTraits, checkRepositoryContents},
		{RuleServiceNoData, checkServiceData},
		{RuleBannedName, checkBannedNames},
		{RuleFreeFunction, checkFreeFunctions},
		{RuleRawFactoryParam, checkRawFactoryParameters},
		{RuleSerialisationUsed, checkSerialisation},
	}
}

func knownRule(id string) bool {
	return slices.ContainsFunc(rules(), func(candidate rule) bool { return candidate.id == id })
}

func Check(config Config, files []File) []Finding {
	if !config.Enabled() {
		return nil
	}
	checking := checkContext{config: config, types: indexTypes(config, files)}
	var findings []Finding
	for _, source := range files {
		domainScope, inDomain := config.classify(source.Path)
		if !inDomain {
			continue
		}
		for _, candidate := range rules() {
			if config.disabled(candidate.id) {
				continue
			}
			findings = append(findings, candidate.check(checking, domainScope, source)...)
		}
	}
	slices.SortStableFunc(findings, compareFindings)
	return findings
}

func compareFindings(leftFinding, rightFinding Finding) int {
	if byPath := cmp.Compare(leftFinding.Path, rightFinding.Path); byPath != 0 {
		return byPath
	}
	if byLine := cmp.Compare(leftFinding.Line, rightFinding.Line); byLine != 0 {
		return byLine
	}
	return cmp.Compare(leftFinding.Rule, rightFinding.Rule)
}

func finding(ruleID string, source File, line int, symbol, message string) Finding {
	return Finding{Rule: ruleID, Path: source.Path, Line: line, Symbol: symbol, Message: message}
}

type checkContext struct {
	config Config
	types  typeIndex
}

type typeKey struct {
	directory string
	name      string
}

type indexedType struct {
	declared Type
	role     Role
}

type typeIndex map[typeKey]indexedType

func indexTypes(config Config, files []File) typeIndex {
	index := typeIndex{}
	for _, source := range files {
		domainScope, inDomain := config.classify(source.Path)
		if !inDomain {
			continue
		}
		for _, declared := range source.Types {
			index[typeKey{directory: path.Dir(source.Path), name: declared.Name}] = indexedType{declared: declared, role: domainScope.role}
		}
	}
	return index
}
