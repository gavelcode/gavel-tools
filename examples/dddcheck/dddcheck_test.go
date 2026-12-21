package dddcheck_test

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
	Rule string
	URI  string
	Line int
}

func submissions(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, path := range strings.Fields(strings.Join(os.Args[1:], " ")) {
		if !strings.HasSuffix(path, ".dddcheck.sarif") {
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
		location := result.Locations[0].PhysicalLocation
		found = append(found, finding{Rule: result.RuleID, URI: location.ArtifactLocation.URI, Line: location.Region.StartLine})
	}
	return found
}

func TestOneSubmissionPerTargetConformsToBridgeContract(t *testing.T) {
	got := submissions(t)
	require.Len(t, got, 4)
	for name, data := range got {
		assert.Empty(t, sarif.ValidateBridge(data), name)
	}
}

func TestAggregateViolationsAreReportedWithRelativePathAndLine(t *testing.T) {
	data := submissions(t)["examples_dddcheck_model_violations.dddcheck.sarif"]
	require.NotNil(t, data)
	const plate = "examples/dddcheck/testdata/domain/model/plate.go"
	assert.Equal(t, []finding{
		{Rule: "D2-public-field", URI: plate, Line: 3},
		{Rule: "D6-banned-name", URI: plate, Line: 8},
		{Rule: "D8-raw-factory-parameter", URI: plate, Line: 10},
	}, findings(t, data))
}

func TestValueObjectMutationIsReported(t *testing.T) {
	data := submissions(t)["examples_dddcheck_valueobject_violations.dddcheck.sarif"]
	require.NotNil(t, data)
	assert.Equal(t, []finding{
		{Rule: "D3-mutable-value-object", URI: "examples/dddcheck/testdata/domain/valueobjects/money.go", Line: 7},
	}, findings(t, data))
}

func TestCleanDomainHasNoFindings(t *testing.T) {
	data := submissions(t)["examples_dddcheck_clean_model.dddcheck.sarif"]
	require.NotNil(t, data)
	assert.Empty(t, findings(t, data))
}

func TestCodeOutsideTheDomainHasNoFindings(t *testing.T) {
	data := submissions(t)["examples_dddcheck_outside_domain.dddcheck.sarif"]
	require.NotNil(t, data)
	assert.Empty(t, findings(t, data))
}
