package nocomments

type Syntax int

const (
	SyntaxRust Syntax = iota
	SyntaxScript
	SyntaxCSS
	SyntaxJSON
	SyntaxTOML
	SyntaxYAML
	SyntaxStarlark
	SyntaxBazelrc
	SyntaxGitignore
	SyntaxSQL
	SyntaxHTML
	SyntaxShell
	SyntaxGo
	SyntaxGoMod
	SyntaxJava
	SyntaxKotlin
	SyntaxPython
	SyntaxDockerfile
)

type Finding struct {
	Line   int
	Column int
}

type scanner func(source []rune) []int

var scanners = map[Syntax]scanner{
	SyntaxRust:       rustComments,
	SyntaxScript:     scriptComments,
	SyntaxCSS:        cssComments,
	SyntaxJSON:       scriptComments,
	SyntaxTOML:       tomlComments,
	SyntaxYAML:       yamlComments,
	SyntaxStarlark:   starlarkComments,
	SyntaxBazelrc:    bazelrcComments,
	SyntaxGitignore:  gitignoreComments,
	SyntaxSQL:        sqlComments,
	SyntaxHTML:       htmlComments,
	SyntaxShell:      shellComments,
	SyntaxGo:         goComments,
	SyntaxGoMod:      goModComments,
	SyntaxJava:       javaComments,
	SyntaxKotlin:     kotlinComments,
	SyntaxPython:     pythonComments,
	SyntaxDockerfile: dockerfileComments,
}

func Find(syntax Syntax, source string) []Finding {
	runes := []rune(source)
	offsets := scanners[syntax](runes)
	findings := make([]Finding, 0, len(offsets))
	for _, offset := range offsets {
		findings = append(findings, locate(runes, offset))
	}
	return findings
}

func locate(source []rune, offset int) Finding {
	lineNumber, column := 1, 1
	for cursor := 0; cursor < offset; cursor++ {
		if source[cursor] == '\n' {
			lineNumber++
			column = 1
		} else {
			column++
		}
	}
	return Finding{Line: lineNumber, Column: column}
}
