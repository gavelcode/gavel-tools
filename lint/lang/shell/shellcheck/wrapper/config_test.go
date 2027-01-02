package wrapper

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRewriteConfigTurnsExternalSourcesOffWhereverItIsSet(t *testing.T) {
	cases := map[string][2]string{
		"plain":               {"external-sources=true\n", "external-sources=false\n"},
		"double quoted":       {"external-sources=\"true\"\n", "external-sources=false\n"},
		"single quoted":       {"external-sources='true'\n", "external-sources=false\n"},
		"after another pair":  {"shell=bash external-sources=true\n", "shell=bash external-sources=false\n"},
		"before another pair": {"external-sources=true shell=bash\n", "external-sources=false shell=bash\n"},
		"between pairs":       {"shell=\"ba sh\"   external-sources=true  disable=SC2148\n", "shell=\"ba sh\"   external-sources=false  disable=SC2148\n"},
		"twice on a line":     {"external-sources=true external-sources=true\n", "external-sources=false external-sources=false\n"},
		"indented":            {"\texternal-sources=true\n", "\texternal-sources=false\n"},
		"carriage return":     {"external-sources=true\r\n", "external-sources=false\r\n"},
		"no final newline":    {"external-sources=true", "external-sources=false"},
		"value then comment":  {"external-sources=true # external-sources=true\n", "external-sources=false # external-sources=false\n"},
		"hash in quotes":      {"source-path=\"x #y\" external-sources=true\n", "source-path=\"x #y\" external-sources=false\n"},
		"hash in single":      {"source-path='x #y' external-sources=true\n", "source-path='x #y' external-sources=false\n"},
		"glued to a quote":    {"source-path=\"x\"external-sources=true\n", "source-path=\"x\"external-sources=false\n"},
		"glued to a word":     {"myexternal-sources=true\n", "myexternal-sources=false\n"},
		"inside a comment":    {"# external-sources=true\n", "# external-sources=false\n"},
		"after a comment":     {"shell=bash # external-sources=true shell=bash\n", "shell=bash # external-sources=false shell=bash\n"},
		"hash ends the value": {"external-sources=true#x\n", "external-sources=false#x\n"},
		"hash inside a word":  {"shell=bash#x external-sources=true\n", "shell=bash#x external-sources=false\n"},
		"already false":       {"external-sources=false\n", "external-sources=false\n"},
		"several lines":       {"a=1\nexternal-sources=true\n\nb=2 external-sources='true'\n", "a=1\nexternal-sources=false\n\nb=2 external-sources=false\n"},
	}
	for name, pair := range cases {
		assert.Equal(t, pair[1], string(rewriteConfig([]byte(pair[0]))), name)
	}
}

func TestRewriteConfigLeavesOtherKeysAlone(t *testing.T) {
	for _, untouched := range []string{
		"shell=bash\nenable=all\n",
		"# nothing to see\n",
		"",
	} {
		assert.Equal(t, untouched, string(rewriteConfig([]byte(untouched))), untouched)
	}
}

func TestRewriteConfigNeverReturnsNilForAnEmptyConfig(t *testing.T) {
	assert.NotNil(t, rewriteConfig([]byte{}))
}
