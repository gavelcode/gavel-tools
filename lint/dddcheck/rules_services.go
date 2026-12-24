package dddcheck

func checkServicePersistence(checking checkContext, domainScope scope, source File) []Finding {
	if domainScope.role != RoleServices {
		return nil
	}
	var findings []Finding
	for _, function := range source.Functions {
		findings = append(findings, persistenceCalls(checking, source, "", function.Callable)...)
	}
	for _, method := range source.Methods {
		findings = append(findings, persistenceCalls(checking, source, method.Owner+".", method.Callable)...)
	}
	return findings
}

func persistenceCalls(checking checkContext, source File, qualifier string, callable Callable) []Finding {
	var findings []Finding
	for _, invocation := range callable.Calls {
		if !hasPersistenceName(invocation.Name) {
			continue
		}
		receiverScope, inDomain := checking.config.classifyDirectory(invocation.Receiver.Directory)
		if inDomain && receiverScope.role == RoleRepositories {
			findings = append(findings, finding(RuleServicePersists, source, invocation.Line, qualifier+callable.Name,
				"calls "+invocation.Name+" on a repository: saving is the job of the application"))
		}
	}
	return findings
}
