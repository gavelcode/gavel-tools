package gobinary_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type finding struct {
	Rule string
	URI  string
	Line int
}

const (
	model        = "examples/gobinary/testdata/domain/model/"
	prefix       = "examples_gobinary_testdata_domain_model_"
	archtestRule = "gobinary-domain-not-infra"
)

func submissions(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, path := range strings.Fields(strings.Join(os.Args[1:], " ")) {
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

func reported(t *testing.T, target, tool string) []finding {
	t.Helper()
	data, present := submissions(t)[prefix+target+"."+tool+".sarif"]
	require.True(t, present, "no %s submission for %s", tool, target)
	return findings(t, data)
}

func absent(t *testing.T, target string) {
	t.Helper()
	for _, tool := range []string{"archtest", "dddcheck", "golangci"} {
		_, present := submissions(t)[prefix+target+"."+tool+".sarif"]
		assert.False(t, present, "%s submission for %s", tool, target)
	}
}

func TestABinaryWithItsOwnSourcesIsCheckedByArchtest(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: archtestRule, URI: model + "direct/main.go", Line: 6},
	}, reported(t, "direct_direct", "archtest"))
}

func TestABinaryWithItsOwnSourcesIsCheckedByDddcheck(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "D2-public-field", URI: model + "direct/main.go", Line: 9},
	}, reported(t, "direct_direct", "dddcheck"))
}

func TestABinaryWithItsOwnSourcesIsCheckedByGolangci(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "errcheck", URI: model + "direct/main.go", Line: 14},
	}, reported(t, "direct_direct", "golangci"))
}

func TestABinaryBuiltForAnotherPlatformIsCheckedByTheSourceCheckersOnly(t *testing.T) {
	assert.Equal(t, []finding{{Rule: "D2-public-field", URI: model + "platform/main.go", Line: 5}}, reported(t, "platform_platform", "dddcheck"))
	assert.Empty(t, reported(t, "platform_platform", "archtest"))
	_, present := submissions(t)[prefix+"platform_platform.golangci.sarif"]
	assert.False(t, present)
}

func TestABinaryWithCgoSourcesIsCheckedByTheSourceCheckers(t *testing.T) {
	assert.Equal(t, []finding{{Rule: "D2-public-field", URI: model + "cgo/main.go", Line: 8}}, reported(t, "cgo_cgo", "dddcheck"))
	assert.Empty(t, reported(t, "cgo_cgo", "archtest"))
}

func TestABinaryThatOnlyEmbedsALibraryIsNotCheckedAgain(t *testing.T) {
	absent(t, "embedonly_embedonly")
}

func TestTheLibraryASeparateBinaryEmbedsIsStillCheckedOnce(t *testing.T) {
	assert.Equal(t, []finding{{Rule: archtestRule, URI: model + "embedonly/lib.go", Line: 6}}, reported(t, "embedonly_embedonly_lib", "archtest"))
	assert.Equal(t, []finding{{Rule: "D2-public-field", URI: model + "embedonly/lib.go", Line: 9}}, reported(t, "embedonly_embedonly_lib", "dddcheck"))
	assert.Equal(t, []finding{{Rule: "errcheck", URI: model + "embedonly/lib.go", Line: 14}}, reported(t, "embedonly_embedonly_lib", "golangci"))
}

func TestABinaryWithSourcesAndAnEmbeddedLibraryReportsOnlyItsOwnFiles(t *testing.T) {
	assert.Equal(t, []finding{{Rule: archtestRule, URI: model + "both/main.go", Line: 6}}, reported(t, "both_both", "archtest"))
	assert.Equal(t, []finding{{Rule: "D2-public-field", URI: model + "both/main.go", Line: 9}}, reported(t, "both_both", "dddcheck"))
	assert.Equal(t, []finding{{Rule: "errcheck", URI: model + "both/main.go", Line: 14}}, reported(t, "both_both", "golangci"))
}

func TestTheLibraryEmbeddedBesideTheBinarySourcesIsReportedOnceByItself(t *testing.T) {
	assert.Equal(t, []finding{{Rule: archtestRule, URI: model + "both/lib.go", Line: 6}}, reported(t, "both_both_lib", "archtest"))
	assert.Equal(t, []finding{
		{Rule: "D2-public-field", URI: model + "both/lib.go", Line: 9},
		{Rule: "D7-free-function", URI: model + "both/lib.go", Line: 13},
	}, reported(t, "both_both_lib", "dddcheck"))
	assert.Equal(t, []finding{{Rule: "errcheck", URI: model + "both/lib.go", Line: 14}}, reported(t, "both_both_lib", "golangci"))
}

func TestALibraryIsCheckedAsBefore(t *testing.T) {
	assert.Equal(t, []finding{{Rule: archtestRule, URI: model + "library/plate.go", Line: 6}}, reported(t, "library_library", "archtest"))
	assert.Equal(t, []finding{
		{Rule: "D2-public-field", URI: model + "library/plate.go", Line: 9},
		{Rule: "D7-free-function", URI: model + "library/plate.go", Line: 13},
	}, reported(t, "library_library", "dddcheck"))
	assert.Equal(t, []finding{{Rule: "errcheck", URI: model + "library/plate.go", Line: 14}}, reported(t, "library_library", "golangci"))
}
