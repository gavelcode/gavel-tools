package extractor

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const (
	maybeMark         = "?"
	receiverFieldMark = "."
	errorTypeName     = "error"
	panicName         = "panic"
)

type origins map[string]bool

func (into origins) add(from origins) {
	for token := range from {
		into[token] = true
	}
}

type pendingHandoff struct {
	handoff dddcheck.Handoff
}

type loadingScan struct {
	current      unit
	scope        *variables
	yields       string
	receiver     string
	returnsError bool
	parameters   map[string]bool
	locals       map[string]origins
	members      map[string]map[string]origins
	bound        map[string][]*ast.CallExpr
	resultCount  int
	namedError   string
	conditions   []origins
	opening      origins
	inClosure    bool
	closureOpen  bool
	allowed      map[*ast.FuncLit]bool
	handled      map[ast.Node]bool
	topLevel     map[ast.Stmt]bool
	index        map[*ast.CallExpr]*pendingHandoff
	ordered      []*pendingHandoff
	failures     []dddcheck.Failure
	sets         map[string]origins
}

func firstResultType(results *ast.FieldList) ast.Expr {
	if results == nil || len(results.List) == 0 {
		return nil
	}
	return results.List[0].Type
}

func returnsAnError(results *ast.FieldList) bool {
	if results == nil || len(results.List) == 0 {
		return false
	}
	last, isIdentifier := results.List[len(results.List)-1].Type.(*ast.Ident)
	return isIdentifier && last.Name == errorTypeName
}

func yieldedType(results *ast.FieldList, localTypes map[string]bool) string {
	expression := firstResultType(results)
	for expression != nil {
		switch typed := expression.(type) {
		case *ast.StarExpr:
			expression = typed.X
			continue
		case *ast.ParenExpr:
			expression = typed.X
			continue
		case *ast.Ident:
			if localTypes[typed.Name] {
				return typed.Name
			}
		}
		return ""
	}
	return ""
}

func scanLoading(function *ast.FuncDecl, current unit) *loadingScan {
	scanner := &loadingScan{
		current:      current,
		scope:        newVariables(function, current),
		yields:       yieldedType(function.Type.Results, current.facts().types),
		returnsError: returnsAnError(function.Type.Results),
		parameters:   parameterNames(function),
		locals:       map[string]origins{},
		members:      map[string]map[string]origins{},
		bound:        map[string][]*ast.CallExpr{},
		resultCount:  countResults(function.Type.Results),
		namedError:   namedErrorResult(function.Type.Results),
		allowed:      map[*ast.FuncLit]bool{},
		handled:      map[ast.Node]bool{},
		topLevel:     map[ast.Stmt]bool{},
		index:        map[*ast.CallExpr]*pendingHandoff{},
		sets:         map[string]origins{},
	}
	if function.Recv != nil {
		scanner.receiver = receiverName(function.Recv.List[0])
	}
	for _, statement := range function.Body.List {
		scanner.topLevel[statement] = true
	}
	scanner.walk(function.Body)
	return scanner
}

type openedFrame struct {
	condition bool
	closure   bool
}

func (scan *loadingScan) walk(body ast.Node) {
	var frames []openedFrame
	ast.Inspect(body, func(candidate ast.Node) bool {
		if candidate == nil {
			closing := frames[len(frames)-1]
			frames = frames[:len(frames)-1]
			if closing.condition {
				scan.conditions = scan.conditions[:len(scan.conditions)-1]
			}
			if closing.closure {
				scan.inClosure = false
			}
			return true
		}
		scan.opening, scan.closureOpen = nil, false
		if !scan.visit(candidate) {
			return false
		}
		frame := openedFrame{condition: scan.opening != nil, closure: scan.closureOpen}
		if frame.condition {
			scan.conditions = append(scan.conditions, scan.opening)
		}
		if frame.closure {
			scan.inClosure = true
		}
		frames = append(frames, frame)
		return true
	})
}

func countResults(results *ast.FieldList) int {
	if results == nil {
		return 0
	}
	total := 0
	for _, entry := range results.List {
		total += max(1, len(entry.Names))
	}
	return total
}

func namedErrorResult(results *ast.FieldList) string {
	if results == nil || len(results.List) == 0 {
		return ""
	}
	last := results.List[len(results.List)-1]
	kind, isIdentifier := last.Type.(*ast.Ident)
	if !isIdentifier || kind.Name != errorTypeName || len(last.Names) == 0 {
		return ""
	}
	return last.Names[len(last.Names)-1].Name
}

func (scan *loadingScan) controlled() origins {
	gathered := origins{}
	for _, condition := range scan.conditions {
		for token := range condition {
			gathered[maybeMark+strings.TrimPrefix(token, maybeMark)] = true
		}
	}
	return gathered
}

func (scan *loadingScan) visit(candidate ast.Node) bool {
	if literal, isClosure := candidate.(*ast.FuncLit); isClosure {
		scan.closureOpen = scan.allowed[literal]
		return scan.closureOpen
	}
	scan.visitStatement(candidate)
	scan.visitExpression(candidate)
	return true
}

func (scan *loadingScan) visitStatement(candidate ast.Node) {
	switch typed := candidate.(type) {
	case *ast.AssignStmt:
		scan.bindAssignment(typed)
	case *ast.ValueSpec:
		scan.bindValues(typed)
	case *ast.RangeStmt:
		scan.bindRange(typed)
	case *ast.IfStmt:
		scan.visitIf(typed)
	case *ast.SwitchStmt:
		scan.visitSwitch(typed)
	case *ast.TypeSwitchStmt:
		scan.visitTypeSwitch(typed)
	case *ast.ReturnStmt:
		scan.visitReturn(typed)
	case *ast.DeferStmt:
		if literal, isLiteral := typed.Call.Fun.(*ast.FuncLit); isLiteral {
			scan.allowed[literal] = true
		}
	}
}

func (scan *loadingScan) visitExpression(candidate ast.Node) {
	switch typed := candidate.(type) {
	case *ast.CallExpr:
		scan.visitCall(typed)
	case *ast.CompositeLit:
		scan.visitLiteral(typed)
	}
}

type leaving int

const (
	staysIn leaving = iota
	maybeLeaves
	leavesForSure
)

func (scan *loadingScan) visitIf(statement *ast.IfStmt) {
	if statement.Init != nil {
		scan.bindStatement(statement.Init)
	}
	outcome := scan.leaves(statement.Body)
	if statement.Else != nil && !isIf(statement.Else) {
		outcome = max(outcome, scan.leaves(statement.Else))
	}
	if outcome != staysIn {
		scan.fail(statement.Pos(), outcome == maybeLeaves, statement.Cond)
	}
	scan.opening = scan.originsOf(statement.Cond)
}

func isIf(statement ast.Stmt) bool {
	_, isIfStatement := statement.(*ast.IfStmt)
	return isIfStatement
}

func (scan *loadingScan) visitSwitch(statement *ast.SwitchStmt) {
	if statement.Init != nil {
		scan.bindStatement(statement.Init)
	}
	var tested []ast.Node
	if statement.Tag != nil {
		tested = append(tested, statement.Tag)
	}
	outcome := staysIn
	for _, clause := range statement.Body.List {
		entry := clause.(*ast.CaseClause)
		for _, expression := range entry.List {
			tested = append(tested, expression)
		}
		outcome = max(outcome, scan.leavesAny(entry.Body))
	}
	if outcome != staysIn {
		scan.fail(statement.Pos(), outcome == maybeLeaves, tested...)
	}
	scan.opening = origins{}
	for _, expression := range tested {
		scan.opening.add(scan.originsOf(expression))
	}
}

func (scan *loadingScan) visitTypeSwitch(statement *ast.TypeSwitchStmt) {
	if statement.Init != nil {
		scan.bindStatement(statement.Init)
	}
	outcome := staysIn
	for _, clause := range statement.Body.List {
		outcome = max(outcome, scan.leavesAny(clause.(*ast.CaseClause).Body))
	}
	if outcome != staysIn {
		scan.fail(statement.Pos(), outcome == maybeLeaves, statement.Assign)
	}
	scan.opening = scan.originsOf(statement.Assign)
}

func (scan *loadingScan) leavesAny(statements []ast.Stmt) leaving {
	outcome := staysIn
	for _, statement := range statements {
		outcome = max(outcome, scan.leaves(statement))
	}
	return outcome
}

func (scan *loadingScan) leaves(node ast.Node) leaving {
	outcome := staysIn
	ast.Inspect(node, func(visited ast.Node) bool {
		switch typed := visited.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			outcome = max(outcome, scan.returning(typed))
		case *ast.AssignStmt:
			if scan.assignsNamedError(typed) {
				outcome = max(outcome, maybeLeaves)
			}
		case *ast.CallExpr:
			identifier, isIdentifier := typed.Fun.(*ast.Ident)
			if isIdentifier && identifier.Name == panicName && !scan.scope.declared[panicName] {
				outcome = leavesForSure
			}
		}
		return outcome != leavesForSure
	})
	return outcome
}

func (scan *loadingScan) returning(statement *ast.ReturnStmt) leaving {
	switch {
	case scan.inClosure:
		return staysIn
	case len(statement.Results) == 0 && scan.namedError != "":
		return maybeLeaves
	case scan.returnsError && len(statement.Results) > 0 && !isNil(statement.Results[len(statement.Results)-1]):
		return leavesForSure
	}
	return staysIn
}

func (scan *loadingScan) assignsNamedError(assign *ast.AssignStmt) bool {
	for _, target := range assign.Lhs {
		if identifier, isIdentifier := target.(*ast.Ident); isIdentifier && scan.namedError != "" && identifier.Name == scan.namedError {
			return true
		}
	}
	return false
}

func isNil(expression ast.Expr) bool {
	identifier, isIdentifier := expression.(*ast.Ident)
	return isIdentifier && identifier.Name == "nil"
}

func (scan *loadingScan) fail(position token.Pos, doubtful bool, tested ...ast.Node) {
	gathered := origins{}
	for _, expression := range tested {
		gathered.add(scan.originsOf(expression))
		scan.passBoundErrors(expression)
	}
	if doubtful {
		gathered = scan.controlledBy(gathered)
	}
	dependence := dependenceOf(gathered)
	if len(dependence.Parameters)+len(dependence.Fields)+len(dependence.MaybeParameters)+len(dependence.MaybeFields) > 0 {
		scan.failures = append(scan.failures, dddcheck.Failure{Line: scan.current.lineNumber(position), DependsOn: dependence})
	}
}

func (scan *loadingScan) controlledBy(gathered origins) origins {
	doubtful := origins{}
	for token := range gathered {
		doubtful[maybeMark+strings.TrimPrefix(token, maybeMark)] = true
	}
	return doubtful
}

func (scan *loadingScan) passBoundErrors(expression ast.Node) {
	ast.Inspect(expression, func(visited ast.Node) bool {
		if identifier, isIdentifier := visited.(*ast.Ident); isIdentifier {
			for _, call := range scan.bound[identifier.Name] {
				scan.pass(call)
			}
		}
		return true
	})
}

func dependenceOf(gathered origins) dddcheck.Dependence {
	var dependence dddcheck.Dependence
	for token := range gathered {
		remainder, maybe := strings.CutPrefix(token, maybeMark)
		field, isField := strings.CutPrefix(remainder, receiverFieldMark)
		switch {
		case isField && maybe:
			dependence.MaybeFields = append(dependence.MaybeFields, field)
		case isField:
			dependence.Fields = append(dependence.Fields, field)
		case maybe:
			dependence.MaybeParameters = append(dependence.MaybeParameters, remainder)
		default:
			dependence.Parameters = append(dependence.Parameters, remainder)
		}
	}
	for _, list := range [][]string{dependence.Parameters, dependence.Fields, dependence.MaybeParameters, dependence.MaybeFields} {
		slices.Sort(list)
	}
	return dependence
}

func (scan *loadingScan) visitReturn(statement *ast.ReturnStmt) {
	if len(statement.Results) == 0 || scan.inClosure {
		return
	}
	call, isCall := unparenthesised(statement.Results[len(statement.Results)-1]).(*ast.CallExpr)
	if !isCall {
		return
	}
	pending := scan.handoffOf(call)
	if pending == nil {
		return
	}
	if scan.handsOverItsError(statement, pending.handoff) {
		pending.handoff.ErrorPassed = true
		return
	}
	pending.handoff.MaybePassed = true
}

func (scan *loadingScan) handsOverItsError(statement *ast.ReturnStmt, handoff dddcheck.Handoff) bool {
	single := len(statement.Results) == 1
	switch {
	case single && scan.resultCount >= 2, scan.topLevel[statement]:
		return true
	case single && scan.resultCount == 1:
		return scan.inThePackage(handoff)
	}
	return false
}

func (scan *loadingScan) inThePackage(handoff dddcheck.Handoff) bool {
	return handoff.Plain || (handoff.Receiver.Name != "" && handoff.Receiver.Directory == scan.current.directory)
}

func (scan *loadingScan) pass(call *ast.CallExpr) {
	if pending := scan.handoffOf(call); pending != nil {
		pending.handoff.ErrorPassed = true
	}
}

func unparenthesised(expression ast.Expr) ast.Expr {
	for {
		parenthesised, isParenthesised := expression.(*ast.ParenExpr)
		if !isParenthesised {
			return expression
		}
		expression = parenthesised.X
	}
}

func (scan *loadingScan) visitCall(invocation *ast.CallExpr) {
	scan.handoffOf(invocation)
	identifier, isIdentifier := invocation.Fun.(*ast.Ident)
	if !isIdentifier || identifier.Name != "copy" || len(invocation.Args) != 2 || scan.scope.declared["copy"] {
		return
	}
	if destination, isDestination := invocation.Args[0].(*ast.Ident); isDestination {
		scan.extend(destination.Name, scan.originsOf(invocation.Args[1]))
	}
}

func (scan *loadingScan) visitLiteral(literal *ast.CompositeLit) {
	name, isIdentifier := literal.Type.(*ast.Ident)
	if scan.yields == "" || !isIdentifier || name.Name != scan.yields {
		return
	}
	for _, element := range literal.Elts {
		if field, value, keyed := keyedElement(element); keyed {
			scan.recordSet(field, scan.originsOf(value))
		}
	}
}

func keyedElement(element ast.Expr) (string, ast.Expr, bool) {
	entry, isEntry := element.(*ast.KeyValueExpr)
	if !isEntry {
		return "", nil, false
	}
	field, isIdentifier := entry.Key.(*ast.Ident)
	if !isIdentifier {
		return "", nil, false
	}
	return field.Name, entry.Value, true
}

func (scan *loadingScan) recordSet(field string, from origins) {
	parameters := origins{}
	for token := range from {
		if scan.parameters[token] {
			parameters[token] = true
		}
	}
	if len(parameters) == 0 {
		return
	}
	if scan.sets[field] == nil {
		scan.sets[field] = origins{}
	}
	scan.sets[field].add(parameters)
}

func (scan *loadingScan) bindStatement(statement ast.Stmt) {
	if assign, isAssign := statement.(*ast.AssignStmt); isAssign {
		scan.bindAssignment(assign)
	}
}

func (scan *loadingScan) bindAssignment(assign *ast.AssignStmt) {
	if scan.handled[assign] {
		return
	}
	scan.handled[assign] = true
	if assign.Tok != token.ASSIGN && assign.Tok != token.DEFINE {
		return
	}
	scan.bindAll(assign.Lhs, assign.Rhs)
}

func (scan *loadingScan) bindValues(spec *ast.ValueSpec) {
	targets := make([]ast.Expr, 0, len(spec.Names))
	for _, name := range spec.Names {
		targets = append(targets, name)
	}
	scan.bindAll(targets, spec.Values)
}

func (scan *loadingScan) bindRange(statement *ast.RangeStmt) {
	gathered := scan.originsOf(statement.X)
	for _, target := range []ast.Expr{statement.Key, statement.Value} {
		if target != nil {
			scan.store(target, gathered)
		}
	}
}

func (scan *loadingScan) bindAll(targets, values []ast.Expr) {
	if len(values) == 1 {
		if call, isCall := unparenthesised(values[0]).(*ast.CallExpr); isCall {
			scan.bindCall(targets, call)
			return
		}
	}
	for position, target := range targets {
		switch {
		case len(targets) == len(values):
			scan.storeValue(target, values[position])
		default:
			gathered := origins{}
			for _, value := range values {
				gathered.add(scan.originsOf(value))
			}
			scan.store(target, gathered)
		}
	}
}

func (scan *loadingScan) bindCall(targets []ast.Expr, invocation *ast.CallExpr) {
	gathered := scan.originsOf(invocation)
	last := len(targets) - 1
	for position, target := range targets {
		switch {
		case position < last, len(targets) > 1 && scan.returnsNoError(invocation):
			scan.store(target, gathered)
		case len(targets) == 1 && !scan.onlyAnError(invocation):
			scan.store(target, gathered)
			scan.bindError(target, invocation)
		default:
			scan.bindError(target, invocation)
		}
	}
}

func (scan *loadingScan) bindError(target ast.Expr, call *ast.CallExpr) {
	if identifier, isIdentifier := target.(*ast.Ident); isIdentifier && identifier.Name != blankName {
		scan.bound[identifier.Name] = append(scan.bound[identifier.Name], call)
	}
}

func (scan *loadingScan) calleeKey(call *ast.CallExpr) string {
	switch function := call.Fun.(type) {
	case *ast.Ident:
		if !scan.scope.declared[function.Name] {
			return function.Name
		}
	case *ast.SelectorExpr:
		owner := scan.scope.resolve(function.X)
		if owner.Directory == scan.current.directory && owner.Name != "" {
			return owner.Name + "." + function.Sel.Name
		}
	}
	return ""
}

func (scan *loadingScan) onlyAnError(call *ast.CallExpr) bool {
	return scan.current.facts().errorOnly[scan.calleeKey(call)]
}

func (scan *loadingScan) returnsNoError(call *ast.CallExpr) bool {
	isError, known := scan.current.facts().lastError[scan.calleeKey(call)]
	return known && !isError
}

func (scan *loadingScan) storeValue(target, value ast.Expr) {
	literal, isLiteral := unparenthesised(value).(*ast.CompositeLit)
	if ampersand, isAddress := unparenthesised(value).(*ast.UnaryExpr); isAddress && ampersand.Op == token.AND {
		literal, isLiteral = ampersand.X.(*ast.CompositeLit)
	}
	identifier, isIdentifier := target.(*ast.Ident)
	if isLiteral && isIdentifier && identifier.Name != blankName {
		scan.members[identifier.Name] = scan.membersOf(literal)
	}
	scan.store(target, scan.originsOf(value))
}

func (scan *loadingScan) membersOf(literal *ast.CompositeLit) map[string]origins {
	members := map[string]origins{}
	for _, element := range literal.Elts {
		if field, value, keyed := keyedElement(element); keyed {
			members[field] = scan.originsOf(value)
		}
	}
	return members
}

func (scan *loadingScan) store(target ast.Expr, gathered origins) {
	switch typed := target.(type) {
	case *ast.Ident:
		if typed.Name == blankName {
			return
		}
		scan.extend(typed.Name, gathered)
	case *ast.SelectorExpr:
		scan.storeField(typed, gathered)
	case *ast.IndexExpr:
		if base, isIdentifier := typed.X.(*ast.Ident); isIdentifier {
			scan.extend(base.Name, gathered)
		}
	}
}

func (scan *loadingScan) storeField(target *ast.SelectorExpr, gathered origins) {
	owner, isIdentifier := target.X.(*ast.Ident)
	if !isIdentifier || owner.Name == scan.receiver {
		return
	}
	if scan.members[owner.Name] == nil {
		scan.members[owner.Name] = map[string]origins{}
	}
	scan.members[owner.Name][target.Sel.Name] = gathered
	scan.extend(owner.Name, gathered)
	if built := scan.scope.resolve(owner); scan.yields != "" && built.Name == scan.yields && built.Directory == scan.current.directory {
		scan.recordSet(target.Sel.Name, gathered)
	}
}

func (scan *loadingScan) extend(name string, gathered origins) {
	if scan.locals[name] == nil {
		scan.locals[name] = origins{}
	}
	scan.locals[name].add(gathered)
	scan.locals[name].add(scan.controlled())
}

func (scan *loadingScan) originsOf(node ast.Node) origins {
	gathered := origins{}
	scan.collect(node, gathered)
	return gathered
}

func elementValue(element ast.Expr) ast.Expr {
	if entry, isEntry := element.(*ast.KeyValueExpr); isEntry {
		return entry.Value
	}
	return element
}

func (scan *loadingScan) collect(node ast.Node, target origins) {
	ast.Inspect(node, func(visited ast.Node) bool {
		switch typed := visited.(type) {
		case *ast.FuncLit:
			return false
		case *ast.Ident:
			scan.collectName(typed.Name, target)
			return false
		case *ast.SelectorExpr:
			scan.collectSelector(typed, target)
			return false
		case *ast.CompositeLit:
			for _, element := range typed.Elts {
				scan.collect(elementValue(element), target)
			}
			return false
		}
		return true
	})
}

func (scan *loadingScan) collectName(name string, into origins) {
	if scan.parameters[name] {
		into[name] = true
	}
	into.add(scan.locals[name])
}

func (scan *loadingScan) collectSelector(selector *ast.SelectorExpr, target origins) {
	qualifier, isIdentifier := selector.X.(*ast.Ident)
	if !isIdentifier {
		scan.collect(selector.X, target)
		return
	}
	switch {
	case scan.receiver != "" && qualifier.Name == scan.receiver:
		target[receiverFieldMark+selector.Sel.Name] = true
	case scan.members[qualifier.Name][selector.Sel.Name] != nil:
		target.add(scan.members[qualifier.Name][selector.Sel.Name])
	case scan.isQualifier(qualifier.Name):
	default:
		scan.collectName(qualifier.Name, target)
	}
}

func (scan *loadingScan) isQualifier(name string) bool {
	_, imported := scan.current.aliases[name]
	return imported && !scan.scope.declared[name]
}

var builtinCalls = map[string]bool{
	"len": true, "cap": true, "append": true, "copy": true, "make": true, "new": true, "delete": true,
	"min": true, "max": true, "clear": true, "close": true, "print": true, "println": true,
	"recover": true, "complex": true, "real": true, "imag": true, "panic": true,
}

func (scan *loadingScan) handoffOf(call *ast.CallExpr) *pendingHandoff {
	if known, seen := scan.index[call]; seen {
		return known
	}
	pending := scan.describe(call)
	scan.index[call] = pending
	if pending != nil {
		scan.ordered = append(scan.ordered, pending)
	}
	return pending
}

func (scan *loadingScan) describe(invocation *ast.CallExpr) *pendingHandoff {
	handoff := dddcheck.Handoff{}
	switch function := unparenthesised(invocation.Fun).(type) {
	case *ast.Ident:
		if (builtinCalls[function.Name] && !scan.scope.declared[function.Name]) || scan.current.facts().types[function.Name] {
			return nil
		}
		handoff.Name = function.Name
		handoff.Line = scan.current.lineNumber(function.Pos())
		handoff.Plain = scan.isPackageFunction(function.Name)
	case *ast.SelectorExpr:
		handoff.Name = function.Sel.Name
		handoff.Line = scan.current.lineNumber(function.Sel.Pos())
		if qualifier, isIdentifier := function.X.(*ast.Ident); !isIdentifier || !scan.isQualifier(qualifier.Name) {
			handoff.Receiver = scan.scope.resolve(function.X)
			handoff.Subject = dependenceOf(scan.originsOf(function.X))
		}
	default:
		return nil
	}
	scan.addArguments(&handoff, invocation)
	return &pendingHandoff{handoff: handoff}
}

func (scan *loadingScan) addArguments(handoff *dddcheck.Handoff, invocation *ast.CallExpr) {
	for _, argument := range invocation.Args {
		handoff.Arguments = append(handoff.Arguments, dependenceOf(scan.originsOf(argument)))
	}
	if len(invocation.Args) == 1 {
		_, handoff.Spread = unparenthesised(invocation.Args[0]).(*ast.CallExpr)
	}
}

func (scan *loadingScan) isPackageFunction(name string) bool {
	return !scan.scope.declared[name] && scan.current.facts().functions[name]
}

func (scan *loadingScan) results() ([]dddcheck.Failure, []dddcheck.Handoff, []dddcheck.FieldSet) {
	var handoffs []dddcheck.Handoff
	for _, pending := range scan.ordered {
		if pending.handoff.ErrorPassed || pending.handoff.MaybePassed || pending.handoff.Plain || pending.handoff.Receiver.Name != "" {
			handoffs = append(handoffs, pending.handoff)
		}
	}
	var written []dddcheck.FieldSet
	for field, from := range scan.sets {
		parameters := make([]string, 0, len(from))
		for parameter := range from {
			parameters = append(parameters, parameter)
		}
		slices.Sort(parameters)
		written = append(written, dddcheck.FieldSet{Field: field, From: parameters})
	}
	slices.SortFunc(written, func(left, right dddcheck.FieldSet) int { return strings.Compare(left.Field, right.Field) })
	return scan.failures, handoffs, written
}
