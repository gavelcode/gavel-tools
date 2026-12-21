package dddcheck

import (
	"path"
	"strings"
)

func hasAnyPrefix(name string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if prefix != "" && strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func checkFreeFunctions(_ checkContext, domainScope scope, source File) []Finding {
	if domainScope.role == RoleServices {
		return nil
	}
	var findings []Finding
	for _, function := range source.Functions {
		if function.Public && function.ReturnedType == "" {
			findings = append(findings, finding(RuleFreeFunction, source, function.Line, function.Name,
				"a free function in the domain belongs to a type or to services/"))
		}
	}
	return findings
}

func checkRawFactoryParameters(checking checkContext, _ scope, source File) []Finding {
	var findings []Finding
	for _, function := range source.Functions {
		findings = append(findings, rawParameterFindings(checking, source, "", function.Callable)...)
	}
	for _, method := range source.Methods {
		findings = append(findings, rawParameterFindings(checking, source, method.Owner+".", method.Callable)...)
	}
	return findings
}

func rawParameterFindings(checking checkContext, source File, qualifier string, callable Callable) []Finding {
	if callable.ReturnedType == "" || !hasAnyPrefix(callable.Name, checking.config.Factories) {
		return nil
	}
	if checking.wrapsPrimitive(path.Dir(source.Path), callable.ReturnedType) {
		return nil
	}
	var findings []Finding
	for _, parameter := range callable.Parameters {
		if parameter.RawPrimitive {
			findings = append(findings, finding(RuleRawFactoryParam, source, parameter.Line,
				qualifier+callable.Name+"("+parameter.Name+")", "take a value object, not a raw primitive"))
		}
	}
	return findings
}

func (checking checkContext) wrapsPrimitive(directory, name string) bool {
	indexed, found := checking.types[typeKey{directory: directory, name: name}]
	if !found {
		return false
	}
	if indexed.role == RoleValueObjects {
		return true
	}
	switch indexed.declared.Kind {
	case KindAlias, KindEnum:
		return true
	case KindStruct:
		return len(indexed.declared.Fields) == 1
	}
	return false
}
