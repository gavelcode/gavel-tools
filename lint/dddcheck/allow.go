package dddcheck

func (config Config) withoutAllowed(findings []Finding) []Finding {
	if len(config.Allow) == 0 {
		return findings
	}
	remaining := make([]Finding, 0, len(findings))
	for _, candidate := range findings {
		if !config.allows(candidate) {
			remaining = append(remaining, candidate)
		}
	}
	return remaining
}

func (config Config) allows(candidate Finding) bool {
	for _, allowance := range config.Allow {
		if allowance.Rule != candidate.Rule {
			continue
		}
		if allowance.Symbol != "" && allowance.Symbol != candidate.Symbol {
			continue
		}
		if matchesAny(directoryOf(candidate.Path), []string{allowance.Path}) || matchesAny(candidate.Path, []string{allowance.Path}) {
			return true
		}
	}
	return false
}
