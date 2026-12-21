package dddcheck

import (
	"path"
	"slices"
	"strings"
)

func checkRoleFolder(checking checkContext, domainScope scope, source File) []Finding {
	config := checking.config
	if domainScope.kernel || domainScope.role != "" || !config.hasRoleDirectories() || !source.declaresAnything() {
		return nil
	}
	base := path.Base(source.Path)
	stem := strings.TrimSuffix(base, path.Ext(base))
	return []Finding{finding(RuleRoleFolder, source, 1, stem,
		"domain code belongs under "+strings.Join(config.roleDirectories(), "/, ")+"/")}
}

func (config Config) roleDirectories() []string {
	var directories []string
	for _, role := range allRoles() {
		directories = append(directories, config.Roles[role]...)
	}
	slices.Sort(directories)
	return slices.Compact(directories)
}

func checkRepositoryContents(_ checkContext, domainScope scope, source File) []Finding {
	if domainScope.role != RoleRepositories {
		return nil
	}
	const message = "repositories/ holds only interfaces"
	var findings []Finding
	for _, declared := range source.Types {
		if declared.Kind != KindInterface {
			findings = append(findings, finding(RuleRepositoryTraits, source, declared.Line, declared.Name, message))
		}
	}
	for _, function := range source.Functions {
		findings = append(findings, finding(RuleRepositoryTraits, source, function.Line, function.Name, message))
	}
	for _, value := range source.Values {
		findings = append(findings, finding(RuleRepositoryTraits, source, value.Line, value.Name, message))
	}
	return findings
}

func checkServiceData(_ checkContext, domainScope scope, source File) []Finding {
	if domainScope.role != RoleServices {
		return nil
	}
	var findings []Finding
	for _, declared := range source.Types {
		if declared.CarriesData {
			findings = append(findings, finding(RuleServiceNoData, source, declared.Line, declared.Name,
				"a domain service carries no data"))
		}
	}
	return findings
}
