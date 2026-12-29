package extractor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
	"github.com/gavelcode/gavel-tools/lint/lang/go/dddcheck/extractor"
)

const apiDirectory = "core/casefile/userinterface/api"

func openHandler(name string) dddcheck.TypeRef {
	return dddcheck.TypeRef{Directory: "core/casefile/application/open", Name: name}
}

func extractAPI(t *testing.T, source string) dddcheck.File {
	t.Helper()
	return extractIn(t, apiDirectory+"/handler.go", "package api\n\nimport \"example.test/app/core/casefile/application/open\"\n\n"+source)
}

func TestCallsToFunctionsOfTheSamePackageAreRecordedAsPlain(t *testing.T) {
	file := extractAPI(t, `var _ = open.Handler{}

func Create(connect func() int) {
	respond()
	connect()
	undeclared()
	fmt.Println()
}

func respond() {}
`)

	assert.Equal(t, []dddcheck.Call{{Name: "respond", Line: 8, Plain: true}}, functionNamed(t, file, "Create").Calls)
}

func TestAPlainCallThroughALocalNameThatHidesTheFunctionIsNotRecorded(t *testing.T) {
	file := extractAPI(t, `func Create() {
	respond := func() {}
	respond()
}

func respond() {}
`)

	assert.Empty(t, functionNamed(t, file, "Create").Calls)
}

func TestCallsOnMethodsOfTheTypesOfThePackageResolveToTheirDirectory(t *testing.T) {
	file := extractAPI(t, `type Handler struct{ deps Deps }

type Deps struct{ Open *open.Handler }

func (h *Handler) Create() {
	h.respond()
	h.deps.Open.Execute(nil)
}

func (h *Handler) respond() {}
`)

	assert.Equal(t, []dddcheck.Call{
		{Name: "respond", Line: 10, Receiver: dddcheck.TypeRef{Directory: apiDirectory, Name: "Handler"}},
		{Name: "Execute", Line: 11, Receiver: openHandler("Handler")},
	}, methodNamed(t, file, "Create").Calls)
}

func TestTheCallsOfAClosureBelongToTheClosureNotToTheFunctionThatMakesIt(t *testing.T) {
	file := extractAPI(t, `func Command(handler *open.Handler, other *open.Closer) {
	handler.Execute(nil)
	_ = func() {
		handler.Execute(nil)
		_ = func() {
			other.Execute(nil)
		}
	}
	_ = func() {
		other.Execute(nil)
	}
}
`)

	command := functionNamed(t, file, "Command")

	assert.Equal(t, []dddcheck.Closure{{Name: "func1", Line: 7}, {Name: "func2", Line: 9}, {Name: "func3", Line: 13}}, command.Closures)
	assert.Equal(t, []dddcheck.Call{
		{Name: "Execute", Line: 6, Receiver: openHandler("Handler")},
		{Name: "Execute", Line: 8, Receiver: openHandler("Handler"), Closure: "func1"},
		{Name: "Execute", Line: 10, Receiver: openHandler("Closer"), Closure: "func2"},
		{Name: "Execute", Line: 14, Receiver: openHandler("Closer"), Closure: "func3"},
	}, command.Calls)
}

func TestAClosureCalledWhereItIsWrittenBelongsToTheFunction(t *testing.T) {
	file := extractAPI(t, `func Run(handler *open.Handler) {
	func() {
		handler.Execute(nil)
	}()
	defer func() {
		handler.Execute(nil)
	}()
	go func() {
		handler.Execute(nil)
	}()
}
`)

	run := functionNamed(t, file, "Run")

	assert.Empty(t, run.Closures)
	assert.Len(t, run.Calls, 3)
	for _, call := range run.Calls {
		assert.Empty(t, call.Closure)
	}
}

func TestTheTypeOfALocalVariableIsReadFromWhatItIsBuiltWith(t *testing.T) {
	file := extractAPI(t, `type Runner struct{}

func newRunner() *Runner { return nil }

func Create() {
	first := open.NewHandler(nil)
	first.Execute(nil)
	second, err := open.NewCloser(nil, nil)
	second.Execute(nil)
	var third open.Opener
	third.Execute(nil)
	fourth := &open.Pager{}
	fourth.Execute(nil)
	fifth := newRunner()
	fifth.Execute(nil)
	open.NewHandler(nil).Execute(nil)
	_ = err
}
`)

	var receivers []dddcheck.TypeRef
	for _, call := range functionNamed(t, file, "Create").Calls {
		if call.Name == "Execute" {
			receivers = append(receivers, call.Receiver)
		}
	}

	assert.Equal(t, []dddcheck.TypeRef{
		openHandler("Handler"), openHandler("Closer"), openHandler("Opener"), openHandler("Pager"),
		{Directory: apiDirectory, Name: "Runner"}, openHandler("Handler"),
	}, receivers)
}

func TestALocalVariableWhoseTypeCannotBeReadOrIsDeclaredTwiceIsNotResolved(t *testing.T) {
	file := extractAPI(t, `func Create(connect func() *open.Handler, shared *open.Handler) {
	unknown := connect()
	unknown.Execute(nil)
	made := open.Make()
	made.Execute(nil)
	twice := open.NewHandler(nil)
	{
		twice := open.NewCloser(nil)
		twice.Execute(nil)
	}
	twice.Execute(nil)
	{
		shared := other()
		shared.Execute(nil)
	}
	shared.Execute(nil)
}

func other() int { return 0 }
`)

	for _, call := range functionNamed(t, file, "Create").Calls {
		assert.Empty(t, call.Receiver.Name, "line %d", call.Line)
	}
}

func TestAClosureParameterIsKnownInsideTheFunction(t *testing.T) {
	file := extractAPI(t, `func Command() {
	_ = func(handler *open.Handler) {
		handler.Execute(nil)
	}
}
`)

	calls := functionNamed(t, file, "Command").Calls

	require.Len(t, calls, 1)
	assert.Equal(t, openHandler("Handler"), calls[0].Receiver)
	assert.Equal(t, "func1", calls[0].Closure)
}

func TestTheFlowFactsDoNotDependOnWhichPackagesWereGiven(t *testing.T) {
	alone := extractAPI(t, "func Create() {\n\topen.NewHandler(nil).Execute(nil)\n}\n")
	withOthers := extractPackage(t,
		extractor.Source{Path: apiDirectory + "/handler.go", Content: []byte("package api\n\nimport \"example.test/app/core/casefile/application/open\"\n\nfunc Create() {\n\topen.NewHandler(nil).Execute(nil)\n}\n")},
		extractor.Source{Path: "core/casefile/application/open/handler.go", Content: []byte("package open\n\ntype Handler struct{}\n\nfunc NewHandler(x int) *Handler { return nil }\n")},
	)

	assert.Equal(t, functionNamed(t, alone, "Create").Calls, functionNamed(t, withOthers[0], "Create").Calls)
}

func TestVariablesDeclaredByRangeVarAndTypeSwitchHideWhatTheyShadow(t *testing.T) {
	file := extractAPI(t, `func Create(handler *open.Handler, items []int, value any) {
	for _, handler := range items {
		handler.Execute(nil)
	}
	switch value := value.(type) {
	case int:
		value.Execute(nil)
	}
	var left, right = open.NewHandler(nil), open.NewCloser(nil)
	left.Execute(nil)
	right.Execute(nil)
	var untyped = items
	untyped.Execute(nil)
	pair := open.NewHandler(nil), 1
	_ = pair
	text := -1
	text.Execute(nil)
	literal := []int{}
	literal.Execute(nil)
}
`)

	var receivers []dddcheck.TypeRef
	for _, call := range functionNamed(t, file, "Create").Calls {
		receivers = append(receivers, call.Receiver)
	}

	assert.Equal(t, []dddcheck.TypeRef{openHandler("Handler"), openHandler("Closer")}, receivers)
}
