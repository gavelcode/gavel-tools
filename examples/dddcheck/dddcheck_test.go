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
	require.Len(t, got, 13)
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

const shop = "examples/dddcheck/testdata/shop/"

func shopFindings(t *testing.T, name string) []finding {
	t.Helper()
	data := submissions(t)["examples_dddcheck_testdata_shop_"+name+".dddcheck.sarif"]
	require.NotNil(t, data, name)
	return findings(t, data)
}

func TestARawIdentityInACommandAndInTheStructItReachesIsReportedButNotInAView(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "D10-raw-identity", URI: shop + "sales/application/place/command.go", Line: 4},
		{Rule: "D10-raw-identity", URI: shop + "sales/application/place/command.go", Line: 10},
	}, shopFindings(t, "sales_application_place_place"))
}

func TestAQueryLoadingAnAggregateIsReported(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "D11-query-loads-aggregates", URI: shop + "sales/application/list/query.go", Line: 3},
	}, shopFindings(t, "sales_application_list_list"))
}

func TestAnInfrastructureImportOfAForeignDomainAndAForeignTableAreReported(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "D12-foreign-context", URI: shop + "sales/infrastructure/ledger/ledger.go", Line: 5},
		{Rule: "D14-foreign-table", URI: shop + "sales/infrastructure/ledger/ledger.go", Line: 8},
	}, shopFindings(t, "sales_infrastructure_ledger_ledger"))
}

func TestSharedCodeImportingAContextIsReported(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "D13-context-in-shared-code", URI: shop + "platform/router/router.go", Line: 3},
	}, shopFindings(t, "platform_router_router"))
}

func TestASetterAndAnExposedCollectionOfAnAggregateAreReported(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "D15-aggregate-setter", URI: shop + "sales/domain/aggregates/order/order.go", Line: 14},
		{Rule: "D17-exposed-collection", URI: shop + "sales/domain/aggregates/order/order.go", Line: 18},
	}, shopFindings(t, "sales_domain_aggregates_order_order"))
}

func TestAServiceThatSavesIsReported(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "D16-service-persists", URI: shop + "sales/domain/services/reprice.go", Line: 9},
	}, shopFindings(t, "sales_domain_services_services"))
}

func TestWhatTheContextRulesAllowHasNoFindings(t *testing.T) {
	for _, name := range []string{"billing_application_quote_quote", "billing_domain_aggregates_invoice_invoice", "sales_domain_repositories_repositories"} {
		assert.Empty(t, shopFindings(t, name), name)
	}
}
