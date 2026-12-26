package tailwind

// Generators: functions whose code stops at each yield and goes on when somebody asks for the
// next value. A yield can stand in the middle of an expression, so the code runs as a
// coroutine, which keeps all that is around it.
//
// Nothing in Go says when a config has no use for a generator any more. So those that have not
// come to their end are stopped when the call from Go ends in which they started, be it the run
// of the config or of one of its functions.

import (
	"iter"

	"github.com/gav4you/go4wind/internal/jsread"
)

type (
	// jsGen is what an object has that a call of a generator function gave.
	jsGen struct {
		f     *jsFunc
		scope *jsScope               // of its code
		next  func() (jsStep, bool)  // lets the code run up to the next yield. nil: it has not started
		stop  func()                 // ends a code that waits
		yield func(step jsStep) bool // for the code: waits for somebody who asks for the next value
		sent  jsSent                 // what that one gives it
		value any                    // what the code returned

		runs, ended, cut bool // cut: see above
		level, tries     int  // what the code adds to those of the run, while it waits
	}

	// jsSent is how somebody asks an iterator for the next value, or tells it that there is no
	// need for more.
	jsSent struct {
		how    jsRequest
		args   []any
		thrown *posError // for askThrow
	}
	jsRequest int

	// jsStep is what an iterator answers: { value, done }.
	jsStep struct {
		value any
		done  bool
		of    any // the object that says so, for an iterator of the config
	}

	// jsSteps goes through a value as for...of does. ask is nil if it is one of JavaScript's own
	// iterators, which don't care whether somebody goes on until the end.
	jsSteps struct {
		next func() (v any, ok bool)
		ask  func(sent jsSent) (step jsStep, has bool) // has: the iterator has a function for that
	}

	// genStopped ends the code of a generator without a trace, unlike a mistake.
	genStopped struct{}
)

const (
	askNext jsRequest = iota
	askReturn
	askThrow
)

// askNames are the names of the functions for these.
var askNames = [...]string{askNext: "next", askReturn: "return", askThrow: "throw"}

// waiting is for how many levels of code a generator counts that waits, together with those that
// it is in: each has a stack, and that takes memory. All together can have maxLevels.
const waiting = 16

func (s jsSent) value() any {
	if len(s.args) > 0 {
		return s.args[0]
	}
	return nil
}

// newGenerator is what a call of the generator function f gives, whose code runs in the scope s.
func (m *jsModule) newGenerator(at jsread.Node, f *jsFunc, s *jsScope) *Obj {
	proto := behind(m.property(f, "prototype", at))
	if !isAnyObject(proto) {
		proto = generatorPrototype
	} else if proto != any(generatorPrototype) {
		proto = m.canInherit(at, proto)
	}
	g := &jsGen{f: f, scope: s}
	frame, _ := s.frame()
	frame.gen = g
	o := ownObj()
	o.js = &jsShape{proto: proto, from: jsPlace{m, at}, gen: g}
	return o
}

// generator is what makes v a generator, or nil. With the name of one of its functions it is
// nil as well if the config gave it another one.
func (r *jsRun) generator(v any, name string) *jsGen {
	o, ok := v.(*Obj)
	if !ok || o.js == nil || o.js.gen == nil {
		return nil
	}
	if name != "" {
		if _, own := r.find(o, name); own {
			return nil
		}
	}
	return o.js.gen
}

// start makes the coroutine for the code of a generator.
func (g *jsGen) start() {
	r := g.f.m.run
	g.next, g.stop = iter.Pull(func(yield func(jsStep) bool) {
		g.yield = yield
		defer func() {
			switch e := recover().(type) {
			case nil, genStopped:
			case *posError:
				if !e.returns {
					panic(e)
				}
				g.value = e.value
			default:
				panic(e)
			}
		}()
		g.value, _ = r.exec(g.f.m, g.scope, g.f.fn.Body.Stmts)
	})
	if r.generators == nil {
		r.generators = map[*jsGen]bool{}
	}
	r.generators[g] = true
}

// resume lets the code of a generator go on until its next yield, or its end.
func (m *jsModule) resume(at jsread.Stmt, g *jsGen, sent jsSent) (step jsStep) {
	r := m.run
	switch {
	case g.runs:
		m.fail(at, "a generator can't go on while it runs")
	case g.cut:
		m.unsupported(at, "a generator that goes on after the call in which it started")
	case g.next == nil && sent.how != askNext:
		g.ended = true
	}
	if g.ended {
		if sent.how == askThrow {
			panic(sent.thrown)
		}
		if sent.how == askReturn {
			step.value = sent.value()
		}
		step.done = true
		return step
	}
	r.push(m, at)
	defer r.pop()
	r.calls[len(r.calls)-1] = g.f.m
	if r.waiting > maxLevels {
		m.unsupported(at, "so many generators at the same time")
	}
	if r.steps += 10; g.next == nil {
		r.steps += 100
		g.start()
	} else {
		r.waiting -= waiting + g.level
	}
	level, tries, base := r.level, r.tries, r.base
	r.level, r.tries, r.base = level+g.level, tries+g.tries, level
	g.runs, g.sent = true, sent
	waits := false
	defer func() {
		g.level, g.tries = r.level-level, r.tries-tries
		r.level, r.tries, r.base = level, tries, base
		if g.runs = false; waits {
			r.waiting += waiting + g.level
		} else {
			g.ended = true
			delete(r.generators, g)
		}
	}()
	if step, waits = g.next(); !waits {
		return jsStep{value: g.value, done: true}
	}
	return step
}

// stopGenerators stops those that wait.
func (r *jsRun) stopGenerators() {
	level, tries := r.level, r.tries
	for g := range r.generators {
		g.cut = true
		g.stop()
	}
	clear(r.generators)
	r.level, r.tries, r.waiting = level, tries, 0
}

// wait is what the code of a generator does at a yield.
func (g *jsGen) wait(step jsStep) jsSent {
	if !g.yield(step) {
		panic(genStopped{})
	}
	return g.sent
}

// take is what a yield gives the code. After return() and throw() that is no value: the code
// ends there, unless it is in a try statement.
func (s jsSent) take() any {
	switch s.how {
	case askReturn:
		panic(&posError{returns: true, value: s.value()})
	case askThrow:
		panic(s.thrown)
	}
	return s.value()
}

// evalYield is yield x, or yield* x.
func (m *jsModule) evalYield(s *jsScope, x *jsread.Yield) any {
	frame, _ := s.frame()
	var v any
	if x.X != nil {
		v = m.eval(s, x.X)
	}
	if !x.All {
		return frame.gen.wait(jsStep{value: v}).take()
	}
	steps := m.values(x.X, v)
	for sent := (jsSent{}); ; {
		m.run.count(m, x)
		sent.args = []any{sent.value()}
		if steps.ask == nil {
			if sent.how == askThrow {
				m.fail(x, "%s has no function throw()", describeNode(x.X))
			}
			sent.take()
			item, ok := steps.next()
			if !ok {
				return nil
			}
			sent = frame.gen.wait(jsStep{value: item})
			continue
		}
		step, has := steps.ask(sent)
		switch {
		case has && !step.done:
			sent = frame.gen.wait(step)
			continue
		case has && sent.how == askReturn:
			panic(&posError{returns: true, value: m.stepValue(x, step)})
		case has:
			return m.stepValue(x, step)
		case sent.how == askThrow:
			steps.close()
			m.fail(x, "%s has no function throw()", describeNode(x.X))
		}
		sent.take()
	}
}

// ---- iterators ----

// ask calls a function of an iterator. next is its function next(), which JavaScript only
// looks up once, or nil for a generator. ok is false if it does not have the function.
func (m *jsModule) ask(at jsread.Node, it *Obj, next any, sent jsSent) (step jsStep, ok bool) {
	name := askNames[sent.how]
	if g := m.run.generator(it, name); g != nil && (sent.how != askNext || next == nil) {
		if step = m.resume(at, g, sent); step.of == nil {
			return step, true
		}
		return m.stepOf(at, step.of), true
	}
	f := next
	if sent.how != askNext {
		if f = m.property(it, name, at); isNullish(f) {
			return step, false
		}
	}
	result := m.callWith(at, f, it, sent.args)
	if !isAnyObject(result) {
		m.fail(at, "%s() of an iterator gives no object", name)
	}
	return m.stepOf(at, result), true
}

// stepOf reads what an iterator of the config answers.
func (m *jsModule) stepOf(at jsread.Stmt, of any) jsStep {
	return jsStep{of: of, done: truthy(m.property(of, "done", at))}
}

// stepValue is the value of a step. An object of the config is only asked for it when
// somebody needs it.
func (m *jsModule) stepValue(at jsread.Stmt, step jsStep) any {
	if step.of != nil {
		return m.property(step.of, "value", at)
	}
	return step.value
}

// steps is values for what a function Symbol.iterator of the config returned.
func (m *jsModule) steps(at jsread.Stmt, it any) jsSteps {
	call := jsread.At(at.Offset())
	switch x := it.(type) {
	case *jsIter:
		return jsSteps{next: x.next}
	case *Obj:
		var next any
		if m.run.generator(x, askNames[askNext]) == nil {
			next = m.property(x, askNames[askNext], at)
		}
		ask := func(sent jsSent) (jsStep, bool) { return m.ask(call, x, next, sent) }
		return jsSteps{ask: ask, next: func() (any, bool) {
			step, _ := ask(jsSent{})
			if step.done {
				return nil, false
			}
			return m.stepValue(call, step), true
		}}
	}
	if isAnyObject(it) {
		m.unsupported(at, "going through "+describeNode(at))
	}
	m.fail(at, "%s has no iterator", describeNode(at))
	return jsSteps{}
}

// close tells an iterator that nobody asks it for more values.
func (s jsSteps) close() {
	if s.ask != nil {
		s.ask(jsSent{how: askReturn})
	}
}

// guard runs f, which uses a value of the iterator. If f ends with a mistake, or if the
// generator with f in it is to end there, the iterator gets to know that.
func (s jsSteps) guard(r *jsRun, f func()) {
	if s.ask == nil {
		f()
		return
	}
	level := r.level - r.base
	defer func() {
		e := recover()
		if e == nil {
			return
		}
		if thrown, ok := e.(*posError); ok && !thrown.final {
			if r.level = r.base + level; thrown.returns {
				s.close()
			} else {
				r.catch(s.close) // only the first mistake counts
			}
		}
		panic(e)
	}()
	f()
}

// each calls f with all that for...of visits in v.
func (m *jsModule) each(at jsread.Stmt, v any, f func(v any)) {
	steps := m.values(at, v)
	for {
		m.run.count(m, at)
		v, ok := steps.next()
		if !ok {
			return
		}
		steps.guard(m.run, func() { f(v) })
	}
}

// ---- generators as objects ----

// generatorPrototype is what all generators inherit from, and iterators what this and the
// iterators of lists, texts, Maps and Sets inherit from.
var (
	generatorPrototype = prototypes["Generator"]
	iterators          = &jsHost{name: "Iterator.prototype", library: true}
)

// generatorMethod finds what a generator has.
func generatorMethod(name string) func(c *jsCall) any {
	for how, known := range askNames {
		if name == known {
			return func(c *jsCall) any {
				g := c.m.run.generator(c.this, "")
				if g == nil {
					c.m.fail(c.at, "%s() needs a generator", name)
				}
				sent := jsSent{how: jsRequest(how), args: c.args}
				if sent.how == askThrow {
					sent.thrown = c.m.thrown(c.at, c.at, c.arg(0))
				}
				step := c.m.resume(c.at, g, sent)
				if step.of != nil {
					return step.of
				}
				return ownObj("value", step.value, "done", step.done)
			}
		}
	}
	return nil
}

// generatorFunction is what JavaScript calls a generator function.
const generatorFunction = "GeneratorFunction"

// iterable reports whether an object has an iterator.
func (m *jsModule) iterable(o *Obj) bool {
	_, ok := m.run.find(o, iteratorName)
	return ok || m.run.generator(o, "") != nil
}
