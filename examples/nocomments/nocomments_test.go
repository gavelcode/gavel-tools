package nocomments_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

type finding struct {
	URI  string
	Line int
}

func submissions(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, path := range strings.Fields(strings.Join(os.Args[1:], " ")) {
		if !strings.HasSuffix(path, ".nocomments.sarif") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), path))
		require.NoError(t, err)
		files[filepath.Base(path)] = data
	}
	return files
}

func findings(t *testing.T, data []byte) []finding {
	t.Helper()
	var document struct {
		Runs []struct {
			Results []struct {
				RuleID    string `json:"ruleId"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
						Region struct {
							StartLine int `json:"startLine"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	require.NoError(t, json.Unmarshal(data, &document))
	found := []finding{}
	for _, result := range document.Runs[0].Results {
		assert.Equal(t, "nocomments/comment", result.RuleID)
		location := result.Locations[0].PhysicalLocation
		found = append(found, finding{URI: location.ArtifactLocation.URI, Line: location.Region.StartLine})
	}
	return found
}

func TestOneSubmissionPerTargetConformsToBridgeContract(t *testing.T) {
	got := submissions(t)
	require.Len(t, got, 3)
	for name, data := range got {
		assert.Empty(t, sarif.ValidateBridge(data), name)
	}
}

func TestGoCommentIsReportedWithRelativePathAndLine(t *testing.T) {
	data := submissions(t)["examples_nocomments_go_commented.nocomments.sarif"]
	require.NotNil(t, data)
	assert.Equal(t,
		[]finding{{URI: "examples/nocomments/testdata/commented.go", Line: 3}},
		findings(t, data))
}

func TestPythonCommentIsReportedWithRelativePathAndLine(t *testing.T) {
	data := submissions(t)["examples_nocomments_python_commented.nocomments.sarif"]
	require.NotNil(t, data)
	assert.Equal(t,
		[]finding{{URI: "examples/nocomments/testdata/commented.py", Line: 3}},
		findings(t, data))
}

func TestGoBuildDirectiveIsNotAFinding(t *testing.T) {
	data := submissions(t)["examples_nocomments_go_directive_only.nocomments.sarif"]
	require.NotNil(t, data)
	assert.Empty(t, findings(t, data))
}
