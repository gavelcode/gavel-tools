package dddcheck

import "strings"

func checkPublicFields(_ checkContext, _ scope, source File) []Finding {
	var findings []Finding
	for _, declared := range source.Types {
		for _, field := range declared.Fields {
			if field.Public {
				findings = append(findings, finding(RulePublicField, source, declared.Line, declared.Name,
					"fields must be private: expose behaviour and accessors"))
				break
			}
		}
	}
	return findings
}

func checkMutableValueObjects(_ checkContext, domainScope scope, source File) []Finding {
	if domainScope.role != RoleValueObjects {
		return nil
	}
	var findings []Finding
	for _, method := range source.Methods {
		if method.MutatesReceiver {
			findings = append(findings, finding(RuleMutableValueObj, source, method.Line, method.Owner+"."+method.Name,
				"a value object is immutable: return a new value"))
		}
	}
	return findings
}

func checkBannedNames(checking checkContext, _ scope, source File) []Finding {
	var findings []Finding
	for _, declared := range source.Types {
		if hasAnySuffix(declared.Name, checking.config.BannedSuffixes) {
			findings = append(findings, finding(RuleBannedName, source, declared.Line, declared.Name,
				"the name describes a mechanism, not the domain"))
		}
	}
	return findings
}

func hasAnySuffix(name string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if suffix != "" && strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

func checkSerialisation(_ checkContext, _ scope, source File) []Finding {
	var findings []Finding
	for _, dependency := range source.Serialisation {
		findings = append(findings, finding(RuleSerialisationUsed, source, dependency.Line, dependency.Path,
			"the domain does not depend on serialisation: serialise in the adapters"))
	}
	for _, declared := range source.Types {
		if line, marked := serialisationLine(declared); marked {
			findings = append(findings, finding(RuleSerialisationUsed, source, line, declared.Name,
				"the domain does not mark types for serialisation: serialise in the adapters"))
		}
	}
	return findings
}

func serialisationLine(declared Type) (int, bool) {
	if declared.SerialisationMarker {
		return declared.Line, true
	}
	for _, field := range declared.Fields {
		if field.SerialisationMarker {
			return field.Line, true
		}
	}
	return 0, false
}
