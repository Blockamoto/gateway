package main

// A private source projection is derived from static expression field reads,
// plus the consuming adapter's explicit requirements. It changes allocation,
// never event order, source validation, expression work, or the public schema.
// Nil preserves the full public event contract; a nonnil empty map emits every
// event with no fields. Each emitted map and retained byte/list value is owned.
type recipeEventProjection map[string]bool

func (p recipeEventProjection) has(name string) bool { return p == nil || p[name] }
func (p recipeEventProjection) put(event map[string]recipeOrderedValue, name string, value recipeOrderedValue) {
	if p.has(name) {
		event[name] = value
	}
}
func (p recipeEventProjection) count(names ...string) int {
	n := 0
	for _, name := range names {
		if p.has(name) {
			n++
		}
	}
	return n
}

func recipeBitcoinEventsProjection(program recipeOrderedProgram, required ...string) recipeEventProjection {
	fields := recipeEventProjection{}
	for _, name := range required {
		fields[name] = true
	}
	var expression func(recipeOrderedExpr)
	expression = func(e recipeOrderedExpr) {
		if e.Field != "" {
			fields[e.Field] = true
		}
		for _, arg := range e.Args {
			expression(arg)
		}
		for _, member := range e.Object {
			expression(member)
		}
	}
	var instructions func([]recipeOrderedInstruction)
	instructions = func(steps []recipeOrderedInstruction) {
		for i := range steps {
			s := &steps[i]
			expression(s.Expr)
			expression(s.Key)
			instructions(s.Body)
			instructions(s.Else)
		}
	}
	instructions(program.Steps)
	return fields
}
