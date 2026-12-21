package dddcheck_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func TestModelRoundTripsThroughJSONSoAnyExtractorCanEmitIt(t *testing.T) {
	original := dddcheck.File{
		Path: "core/domain/model/plate.go",
		Types: []dddcheck.Type{{
			Name: "Plate", Kind: dddcheck.KindStruct, Line: 3, CarriesData: true,
			Fields: []dddcheck.Field{{Name: "Number", Line: 4, Public: true, SerialisationMarker: true}},
		}},
		Methods: []dddcheck.Method{{
			Callable:        dddcheck.Callable{Name: "Set", Line: 8, Parameters: []dddcheck.Parameter{{Name: "number", Line: 8, RawPrimitive: true}}},
			Owner:           "Plate",
			MutatesReceiver: true,
		}},
		Functions:     []dddcheck.Function{{Callable: dddcheck.Callable{Name: "NewPlate", Line: 12, ReturnedType: "Plate"}, Public: true}},
		Values:        []dddcheck.Value{{Name: "ErrBad", Line: 2}},
		Serialisation: []dddcheck.SerialisationDependency{{Path: "encoding/json", Line: 1}},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)
	var decoded dddcheck.File
	require.NoError(t, json.Unmarshal(data, &decoded))

	assert.Equal(t, original, decoded)
	assert.Contains(t, string(data), `"kind":"struct"`)
}
