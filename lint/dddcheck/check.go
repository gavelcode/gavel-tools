package dddcheck

import (
	"cmp"
	"slices"
)

const (
	queryMessage   = "Query"
	commandMessage = "Command"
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
	RuleRawIdentity       = "D10-raw-identity"
	RuleQueryLoadsRoots   = "D11-query-loads-aggregates"
	RuleForeignContext    = "D12-foreign-context"
	RuleContextInShared   = "D13-context-in-shared-code"
	RuleForeignTable      = "D14-foreign-table"
	RuleAggregateSetter   = "D15-aggregate-setter"
	RuleServicePersists   = "D16-service-persists"
	RuleExposedCollection = "D17-exposed-collection"
	RuleAggregateUsesRoot = "D18-aggregate-uses-aggregate"
	RuleSeveralAggregates = "D19-several-aggregates-in-a-use-case"
	RuleQueryWrites       = "D20-query-writes"
	RuleInterfaceRuns     = "D21-interface-runs-several-use-cases"
	RuleSQLDecides        = "D22-sql-decides"
	RuleLoadingChecksLess = "D23-loading-checks-less"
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
		{RuleAggregateSetter, checkAggregateSetters},
		{RuleServicePersists, checkServicePersistence},
		{RuleExposedCollection, checkExposedCollections},
		{RuleAggregateUsesRoot, checkAggregateImports},
	}
}

type fileRule struct {
	id    string
	check func(checking checkContext, source File) []Finding
}

func fileRules() []fileRule {
	return []fileRule{
		{RuleRawIdentity, checkRawIdentity},
		{RuleQueryLoadsRoots, checkQueryLoads},
		{RuleForeignContext, checkForeignContext},
		{RuleContextInShared, checkContextInSharedCode},
		{RuleForeignTable, checkForeignTables},
		{RuleSeveralAggregates, checkSeveralRepositories},
		{RuleQueryWrites, checkQueryWrites},
		{RuleInterfaceRuns, checkInterfaceUseCases},
		{RuleSQLDecides, checkSQLDecisions},
		{RuleLoadingChecksLess, checkLoadingChecks},
	}
}

func knownRule(id string) bool {
	return slices.ContainsFunc(rules(), func(candidate rule) bool { return candidate.id == id }) ||
		slices.ContainsFunc(fileRules(), func(candidate fileRule) bool { return candidate.id == id })
}

func Check(config Config, files []File) []Finding {
	if !config.Enabled() {
		return nil
	}
	checking := newCheckContext(config, files)
	var findings []Finding
	for _, source := range files {
		findings = append(findings, checkDomainFile(checking, source)...)
		findings = append(findings, checkAnyFile(checking, source)...)
	}
	slices.SortStableFunc(findings, compareFindings)
	return config.withoutAllowed(findings)
}

func checkDomainFile(checking checkContext, source File) []Finding {
	domainScope, inDomain := checking.config.classify(source.Path)
	if !inDomain {
		return nil
	}
	var findings []Finding
	for _, candidate := range rules() {
		if !checking.config.disabled(candidate.id) {
			findings = append(findings, candidate.check(checking, domainScope, source)...)
		}
	}
	return findings
}

func checkAnyFile(checking checkContext, source File) []Finding {
	var findings []Finding
	for _, candidate := range fileRules() {
		if !checking.config.disabled(candidate.id) {
			findings = append(findings, candidate.check(checking, source)...)
		}
	}
	return findings
}

func compareFindings(leftFinding, rightFinding Finding) int {
	return cmp.Or(
		cmp.Compare(leftFinding.Path, rightFinding.Path),
		cmp.Compare(leftFinding.Line, rightFinding.Line),
		cmp.Compare(leftFinding.Rule, rightFinding.Rule),
	)
}

func finding(ruleID string, source File, line int, symbol, message string) Finding {
	return Finding{Rule: ruleID, Path: source.Path, Line: line, Symbol: symbol, Message: message}
}

type checkContext struct {
	config     Config
	types      typeIndex
	packages   map[string]messageKinds
	owners     map[string]string
	messageOf  map[typeKey]string
	writes     map[string][]repositoryWrite
	gateways   map[typeKey]bool
	interfaces map[string][]Finding
	loading    map[string][]Finding
}

type messageKinds struct {
	query   bool
	command bool
}

func newCheckContext(config Config, files []File) checkContext {
	return checkContext{
		config:     config,
		types:      indexTypes(config, files),
		packages:   indexMessages(config, files),
		owners:     config.tableOwners(),
		messageOf:  indexMessageReach(config, files),
		writes:     indexRepositoryWrites(config, files),
		gateways:   indexGateways(config, files),
		interfaces: indexInterfaceFindings(config, files),
		loading:    indexLoadingFindings(config, files),
	}
}

func indexMessages(config Config, files []File) map[string]messageKinds {
	index := map[string]messageKinds{}
	for _, source := range files {
		directory := directoryOf(source.Path)
		if !matchesAny(directory, config.Application) {
			continue
		}
		kinds := index[directory]
		for _, declared := range source.Types {
			kinds.query = kinds.query || declared.Name == queryMessage
			kinds.command = kinds.command || declared.Name == commandMessage
		}
		index[directory] = kinds
	}
	return index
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
			index[typeKey{directory: directoryOf(source.Path), name: declared.Name}] = indexedType{declared: declared, role: domainScope.role}
		}
	}
	return index
}
