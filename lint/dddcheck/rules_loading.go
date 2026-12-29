package dddcheck

import (
	"maps"
	"slices"
	"strings"
)

type loadingCallable struct {
	callable Callable
	path     string
	owner    string
	computed [2]bool
	visiting [2]bool
	result   [2]loadingOutcome
}

type strictness int

const (
	strict strictness = iota
	lenient
)

type loadingOutcome struct {
	checked map[string]bool
	objects map[string]map[string]bool
	sets    map[string]map[string]bool
}

func newLoadingOutcome() loadingOutcome {
	return loadingOutcome{
		checked: map[string]bool{},
		objects: map[string]map[string]bool{},
		sets:    map[string]map[string]bool{},
	}
}

type loadingPackage struct {
	functions map[string]*loadingCallable
	methods   map[string]*loadingCallable
}

func newLoadingPackage(sources []File) *loadingPackage {
	collected := &loadingPackage{functions: map[string]*loadingCallable{}, methods: map[string]*loadingCallable{}}
	for _, source := range sources {
		for _, function := range source.Functions {
			if _, taken := collected.functions[function.Name]; !taken {
				collected.functions[function.Name] = &loadingCallable{callable: function.Callable, path: source.Path}
			}
		}
		for _, method := range source.Methods {
			key := method.Owner + "." + method.Name
			if _, taken := collected.methods[key]; !taken {
				collected.methods[key] = &loadingCallable{callable: method.Callable, path: source.Path, owner: method.Owner}
			}
		}
	}
	return collected
}

func (collected *loadingPackage) resolve(directory string, handoff Handoff) *loadingCallable {
	switch {
	case handoff.Plain:
		return collected.functions[handoff.Name]
	case handoff.Receiver.Directory == directory && handoff.Receiver.Name != "":
		return collected.methods[handoff.Receiver.Name+"."+handoff.Name]
	}
	return nil
}

type loadingAnalysis struct {
	directory string
	pack      *loadingPackage
}

func (analysis loadingAnalysis) examine(subject *loadingCallable, stance strictness) loadingOutcome {
	if subject.computed[stance] {
		return subject.result[stance]
	}
	if subject.visiting[stance] {
		return newLoadingOutcome()
	}
	subject.visiting[stance] = true
	result := newLoadingOutcome()
	for _, failure := range subject.callable.Failures {
		absorb(result, subject, failure.DependsOn, stance)
	}
	for _, field := range subject.callable.Sets {
		addAll(result.sets, field.Field, field.From)
	}
	for _, handoff := range subject.callable.Handoffs {
		analysis.follow(result, subject, handoff, stance)
	}
	subject.visiting[stance] = false
	subject.computed[stance] = true
	subject.result[stance] = result
	return result
}

func passesItsError(handoff Handoff, stance strictness) bool {
	return handoff.ErrorPassed || (stance == lenient && handoff.MaybePassed)
}

func (analysis loadingAnalysis) follow(result loadingOutcome, subject *loadingCallable, handoff Handoff, stance strictness) {
	callee := analysis.pack.resolve(analysis.directory, handoff)
	if callee == nil {
		if passesItsError(handoff, stance) {
			absorb(result, subject, handoff.Subject, stance)
			for _, argument := range handoff.Arguments {
				absorb(result, subject, argument, stance)
			}
		}
		return
	}
	inner := analysis.examine(callee, stance)
	if passesItsError(handoff, stance) || !callee.callable.ReturnsError {
		carryChecks(result, subject, callee, handoff, inner, stance)
	}
	if sameYield(subject, callee) {
		carrySets(result, callee, handoff, inner)
	}
}

func carryChecks(result loadingOutcome, subject, callee *loadingCallable, handoff Handoff, inner loadingOutcome, stance strictness) {
	for position, argument := range handoff.Arguments {
		if checksTheArgument(callee.callable, handoff, position, inner) {
			absorb(result, subject, argument, stance)
		}
	}
	if callee.owner == "" && !sameYield(subject, callee) {
		return
	}
	for owner, fields := range inner.objects {
		for field := range fields {
			addAll(result.objects, owner, []string{field})
		}
	}
}

func checksTheArgument(callee Callable, handoff Handoff, position int, inner loadingOutcome) bool {
	if handoff.Spread {
		for _, parameter := range callee.Parameters {
			if inner.checked[parameter.Name] {
				return true
			}
		}
		return false
	}
	return inner.checked[parameterAt(callee, position)]
}

func carrySets(result loadingOutcome, callee *loadingCallable, handoff Handoff, inner loadingOutcome) {
	for field, parameters := range inner.sets {
		for parameter := range parameters {
			position := slices.IndexFunc(callee.callable.Parameters, func(candidate Parameter) bool { return candidate.Name == parameter })
			if position >= 0 && position < len(handoff.Arguments) {
				addAll(result.sets, field, handoff.Arguments[position].Parameters)
			}
		}
	}
}

func sameYield(subject, callee *loadingCallable) bool {
	return subject.callable.Yields != "" && subject.callable.Yields == callee.callable.Yields && callee.owner == ""
}

func parameterAt(callable Callable, position int) string {
	if len(callable.Parameters) == 0 {
		return ""
	}
	return callable.Parameters[min(position, len(callable.Parameters)-1)].Name
}

func absorb(result loadingOutcome, subject *loadingCallable, dependence Dependence, stance strictness) {
	parameters, fields := dependence.Parameters, dependence.Fields
	if stance == lenient {
		parameters = append(slices.Clone(parameters), dependence.MaybeParameters...)
		fields = append(slices.Clone(fields), dependence.MaybeFields...)
	}
	for _, parameter := range parameters {
		result.checked[parameter] = true
	}
	if subject.owner != "" {
		addAll(result.objects, subject.owner, fields)
	}
}

func addAll(into map[string]map[string]bool, key string, values []string) {
	for _, value := range values {
		if into[key] == nil {
			into[key] = map[string]bool{}
		}
		into[key][value] = true
	}
}

func (config Config) isLoader(name string) bool {
	return hasAnyPrefix(name, config.Loaders)
}

func indexLoadingFindings(config Config, files []File) map[string][]Finding {
	byDirectory := map[string][]File{}
	for _, source := range files {
		if _, inDomain := config.classify(source.Path); inDomain {
			byDirectory[directoryOf(source.Path)] = append(byDirectory[directoryOf(source.Path)], source)
		}
	}
	findings := map[string][]Finding{}
	for directory, sources := range byDirectory {
		for _, reported := range loadingFindingsOf(config, directory, sources) {
			findings[reported.Path] = append(findings[reported.Path], reported)
		}
	}
	return findings
}

func loadingFindingsOf(config Config, directory string, sources []File) []Finding {
	slices.SortFunc(sources, func(left, right File) int { return strings.Compare(left.Path, right.Path) })
	analysis := loadingAnalysis{directory: directory, pack: newLoadingPackage(sources)}
	var loaders, creators = map[string][]string{}, map[string][]string{}
	for _, functionName := range slices.Sorted(maps.Keys(analysis.pack.functions)) {
		produced := analysis.pack.functions[functionName].callable.Yields
		switch {
		case produced == "":
		case config.isLoader(functionName):
			loaders[produced] = append(loaders[produced], functionName)
		default:
			creators[produced] = append(creators[produced], functionName)
		}
	}
	var findings []Finding
	for _, produced := range slices.Sorted(maps.Keys(loaders)) {
		for _, loaderName := range loaders[produced] {
			findings = append(findings, analysis.compare(produced, loaderName, creators[produced])...)
		}
	}
	return findings
}

func (analysis loadingAnalysis) compare(produced, loaderName string, creatorNames []string) []Finding {
	loader := analysis.pack.functions[loaderName]
	loaded := analysis.examine(loader, lenient)
	var findings []Finding
	for _, field := range slices.Sorted(maps.Keys(loaded.sets)) {
		if checksField(loaded, produced, field) {
			continue
		}
		var checking []string
		for _, creatorName := range creatorNames {
			if checksField(analysis.examine(analysis.pack.functions[creatorName], strict), produced, field) {
				checking = append(checking, creatorName)
			}
		}
		if len(checking) == 0 {
			continue
		}
		findings = append(findings, Finding{
			Rule: RuleLoadingChecksLess, Path: loader.path, Line: loader.callable.Line, Symbol: loaderName + "(" + field + ")",
			Message: strings.Join(checking, ", ") + " fails on " + field + " and " + loaderName +
				" does not: a stored row that breaks it becomes an object the domain says cannot exist, so check it here too (the limit may be laxer)",
		})
	}
	return findings
}

func checksField(outcome loadingOutcome, produced, field string) bool {
	if outcome.objects[produced][field] {
		return true
	}
	for parameter := range outcome.sets[field] {
		if outcome.checked[parameter] {
			return true
		}
	}
	return false
}

func checkLoadingChecks(checking checkContext, source File) []Finding {
	return checking.loading[source.Path]
}
