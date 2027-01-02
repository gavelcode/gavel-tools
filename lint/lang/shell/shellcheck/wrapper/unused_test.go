package wrapper

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func unusedFinding(file, name string) finding {
	return finding{File: file, Code: unusedVariableCode, Message: name + " appears unused. Verify use (or export if used externally)."}
}

func TestANameMentionedAsAWholeWordElsewhereIsUsed(t *testing.T) {
	for _, use := range []string{"echo $NAME", "echo \"${NAME}\"", "[[ -n NAME ]]", "export NAME", "NAME", "x=$NAME$NAME", "echo NAME\n"} {
		files := []sourceFile{{path: "a.sh", checked: true}, {path: "b.sh", content: []byte(use)}}

		kept := dropUsedElsewhere([]finding{unusedFinding("a.sh", "NAME")}, files)

		assert.Empty(t, kept, use)
	}
}

func TestANameThatIsOnlyAssignedElsewhereStaysReported(t *testing.T) {
	for _, use := range []string{"NAME=1", "NAME+=x", "export NAME=1", "local NAME=2\n", "A=1; NAME=2"} {
		files := []sourceFile{{path: "a.sh", checked: true}, {path: "b.sh", content: []byte(use)}}

		kept := dropUsedElsewhere([]finding{unusedFinding("a.sh", "NAME")}, files)

		assert.Len(t, kept, 1, use)
	}
}

func TestANameThatIsPartOfAnotherWordIsNotAUse(t *testing.T) {
	for _, use := range []string{"echo $MYNAME", "echo $NAME_X", "echo $NAMES", "echo $name", "echo ${NAME1}"} {
		files := []sourceFile{{path: "a.sh", checked: true}, {path: "b.sh", content: []byte(use)}}

		kept := dropUsedElsewhere([]finding{unusedFinding("a.sh", "NAME")}, files)

		assert.Len(t, kept, 1, use)
	}
}

func TestAUseInTheSameFileDoesNotCount(t *testing.T) {
	files := []sourceFile{{path: "a.sh", checked: true, content: []byte("echo $NAME")}}

	kept := dropUsedElsewhere([]finding{unusedFinding("a.sh", "NAME")}, files)

	assert.Len(t, kept, 1)
}

func TestOnlyTheUnusedVariableCodeIsFiltered(t *testing.T) {
	files := []sourceFile{{path: "a.sh", checked: true}, {path: "b.sh", content: []byte("echo $NAME")}}
	other := finding{File: "a.sh", Code: 2086, Message: "NAME appears unused"}
	odd := finding{File: "a.sh", Code: unusedVariableCode, Message: "something else entirely"}

	kept := dropUsedElsewhere([]finding{other, odd}, files)

	assert.Equal(t, []finding{other, odd}, kept)
}

func TestNamesWithRegexSyntaxAreTakenLiterally(t *testing.T) {
	files := []sourceFile{{path: "a.sh", checked: true}, {path: "b.sh", content: []byte("echo abc")}}

	kept := dropUsedElsewhere([]finding{unusedFinding("a.sh", "a.c")}, files)

	assert.Len(t, kept, 1)
}

func TestDropUnusedVariablesRemovesOnlyThatCode(t *testing.T) {
	keep := finding{File: "a.sh", Code: 2086}

	kept := dropUnusedVariables([]finding{unusedFinding("a.sh", "NAME"), keep})

	assert.Equal(t, []finding{keep}, kept)
}
