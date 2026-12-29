package dddcheck

import (
	"cmp"
	"path"
	"slices"
	"strings"
)

type flowNode struct {
	symbol   string
	path     string
	line     int
	calls    []Call
	useCases map[string]string
}

func nodeKey(qualifier, name string) string {
	return qualifier + name
}

func collectFlowNodes(files []File) map[string]*flowNode {
	nodes := map[string]*flowNode{}
	for _, source := range files {
		eachCallable(source, func(qualifier string, callable Callable) {
			symbol := nodeKey(qualifier, callable.Name)
			if _, taken := nodes[symbol]; taken {
				return
			}
			nodes[symbol] = &flowNode{symbol: symbol, path: source.Path, line: callable.Line}
			for _, closure := range callable.Closures {
				nodes[symbol+"."+closure.Name] = &flowNode{symbol: symbol + "." + closure.Name, path: source.Path, line: closure.Line}
			}
			for _, invocation := range callable.Calls {
				owner := symbol
				if invocation.Closure != "" {
					owner = symbol + "." + invocation.Closure
				}
				if junction, known := nodes[owner]; known {
					junction.calls = append(junction.calls, invocation)
				}
			}
		})
	}
	return nodes
}

func (config Config) entersUseCase(invocation Call) (string, string, bool) {
	if !slices.Contains(config.EntryMethods, invocation.Name) || invocation.Receiver.Name == "" || !matchesAny(invocation.Receiver.Directory, config.Application) {
		return "", "", false
	}
	return invocation.Receiver.Directory + "." + invocation.Receiver.Name, path.Base(invocation.Receiver.Directory) + "." + invocation.Receiver.Name, true
}

func callees(config Config, directory string, nodes map[string]*flowNode, junction *flowNode) []string {
	var targets []string
	for _, invocation := range junction.calls {
		target := ""
		switch {
		case invocation.Plain:
			target = invocation.Name
		case invocation.Receiver.Directory == directory && invocation.Receiver.Name != "":
			target = nodeKey(invocation.Receiver.Name+".", invocation.Name)
		}
		if _, known := nodes[target]; known && target != "" && !slices.Contains(targets, target) {
			targets = append(targets, target)
		}
	}
	slices.Sort(targets)
	return targets
}

type flowGraph struct {
	nodes   map[string]*flowNode
	edges   map[string][]string
	reached map[string]map[string]bool
	useCase map[string]map[string]string
}

func buildFlowGraph(config Config, directory string, files []File) flowGraph {
	graph := flowGraph{
		nodes:   collectFlowNodes(files),
		edges:   map[string][]string{},
		reached: map[string]map[string]bool{},
		useCase: map[string]map[string]string{},
	}
	for symbol, junction := range graph.nodes {
		graph.edges[symbol] = callees(config, directory, graph.nodes, junction)
		junction.useCases = map[string]string{}
		for _, invocation := range junction.calls {
			if identity, label, enters := config.entersUseCase(invocation); enters {
				junction.useCases[identity] = label
			}
		}
	}
	for symbol := range graph.nodes {
		graph.reached[symbol] = graph.reach(symbol)
		graph.useCase[symbol] = map[string]string{}
		for other := range graph.reached[symbol] {
			for identity, label := range graph.nodes[other].useCases {
				graph.useCase[symbol][identity] = label
			}
		}
	}
	return graph
}

func (graph flowGraph) reach(start string) map[string]bool {
	visited := map[string]bool{start: true}
	pending := []string{start}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, next := range graph.edges[current] {
			if !visited[next] {
				visited[next] = true
				pending = append(pending, next)
			}
		}
	}
	return visited
}

func (graph flowGraph) sameCycle(left, right string) bool {
	return graph.reached[left][right] && graph.reached[right][left]
}

func (graph flowGraph) lowestJoin(symbol string) bool {
	if len(graph.useCase[symbol]) < 2 {
		return false
	}
	for member := range graph.reached[symbol] {
		if !graph.sameCycle(symbol, member) {
			continue
		}
		for _, next := range graph.edges[member] {
			if !graph.sameCycle(symbol, next) && len(graph.useCase[next]) > 1 {
				return false
			}
		}
	}
	return true
}

func (graph flowGraph) joins() []string {
	var lowest []string
	for symbol := range graph.nodes {
		if graph.lowestJoin(symbol) {
			lowest = append(lowest, symbol)
		}
	}
	slices.SortFunc(lowest, func(left, right string) int {
		return cmp.Or(
			cmp.Compare(graph.nodes[left].path, graph.nodes[right].path),
			cmp.Compare(graph.nodes[left].line, graph.nodes[right].line),
			cmp.Compare(left, right),
		)
	})
	var reported []string
	for _, symbol := range lowest {
		if !slices.ContainsFunc(reported, func(earlier string) bool { return graph.sameCycle(earlier, symbol) }) {
			reported = append(reported, symbol)
		}
	}
	return reported
}

func indexInterfaceFindings(config Config, files []File) map[string][]Finding {
	if len(config.UserInterface) == 0 || len(config.Application) == 0 {
		return nil
	}
	byDirectory := map[string][]File{}
	for _, source := range files {
		directory := directoryOf(source.Path)
		if matchesAny(directory, config.UserInterface) {
			byDirectory[directory] = append(byDirectory[directory], source)
		}
	}
	findings := map[string][]Finding{}
	for directory, sources := range byDirectory {
		slices.SortFunc(sources, func(left, right File) int { return cmp.Compare(left.Path, right.Path) })
		graph := buildFlowGraph(config, directory, sources)
		for _, symbol := range graph.joins() {
			junction := graph.nodes[symbol]
			labels := make([]string, 0, len(graph.useCase[symbol]))
			for _, label := range graph.useCase[symbol] {
				labels = append(labels, label)
			}
			slices.Sort(labels)
			findings[junction.path] = append(findings[junction.path], Finding{
				Rule: RuleInterfaceRuns, Path: junction.path, Line: junction.line, Symbol: symbol,
				Message: "runs the use cases " + strings.Join(labels, ", ") + " in one request: one request runs one use case, so split it or let the application join them",
			})
		}
	}
	return findings
}

func checkInterfaceUseCases(checking checkContext, source File) []Finding {
	return checking.interfaces[source.Path]
}
