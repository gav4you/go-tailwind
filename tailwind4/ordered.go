package tailwind4

import (
	"iter"
	"slices"
)

// orderedMap is a map that keeps the order its keys were added in, as
// JavaScript's Map does. Tailwind's output depends on that order.
type orderedMap[K comparable, V any] struct {
	entries []orderedEntry[K, V]
	index   map[K]int // where a key is in entries
	deleted int
}

type orderedEntry[K comparable, V any] struct {
	key     K
	value   V
	deleted bool
}

func (m *orderedMap[K, V]) get(key K) (V, bool) {
	if i, ok := m.index[key]; ok {
		return m.entries[i].value, true
	}
	var zero V
	return zero, false
}

func (m *orderedMap[K, V]) has(key K) bool {
	_, ok := m.index[key]
	return ok
}

// set adds a key at the end, or replaces its value where it is.
func (m *orderedMap[K, V]) set(key K, value V) {
	if i, ok := m.index[key]; ok {
		m.entries[i].value = value
		return
	}
	if m.index == nil {
		m.index = map[K]int{}
	}
	m.index[key] = len(m.entries)
	m.entries = append(m.entries, orderedEntry[K, V]{key: key, value: value})
}

func (m *orderedMap[K, V]) delete(key K) {
	i, ok := m.index[key]
	if !ok {
		return
	}
	delete(m.index, key)
	m.entries[i] = orderedEntry[K, V]{deleted: true}
	m.deleted++
	if m.deleted > 32 && m.deleted > len(m.entries)/2 {
		m.entries = slices.DeleteFunc(m.entries, func(e orderedEntry[K, V]) bool { return e.deleted })
		m.deleted = 0
		for i, e := range m.entries {
			m.index[e.key] = i
		}
	}
}

func (m *orderedMap[K, V]) clear() { *m = orderedMap[K, V]{} }

// truncate removes all keys after the first n, and returns them. None may have been
// deleted.
func (m *orderedMap[K, V]) truncate(n int) []orderedEntry[K, V] {
	rest := m.entries[n:]
	for _, e := range rest {
		delete(m.index, e.key)
	}
	m.entries = m.entries[:n:n]
	return rest
}

func (m *orderedMap[K, V]) len() int { return len(m.index) }

// all visits the entries in order. The map must not change meanwhile.
func (m *orderedMap[K, V]) all() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		for _, e := range m.entries {
			if !e.deleted && !yield(e.key, e.value) {
				return
			}
		}
	}
}

func (m *orderedMap[K, V]) keys() []K {
	keys := make([]K, 0, len(m.index))
	for key := range m.all() {
		keys = append(keys, key)
	}
	return keys
}

// topologicalSort orders the keys of a graph so that each comes after those it
// depends on. Port of utils/topological-sort.ts.
func topologicalSort(graph *orderedMap[string, []string], onCircle func(path []string, start string)) []string {
	seen, wip := map[string]bool{}, map[string]bool{}
	var sorted, path []string

	var visit func(key string)
	visit = func(key string) {
		dependencies, ok := graph.get(key)
		if !ok || seen[key] {
			return
		}
		if wip[key] {
			onCircle(path, key)
		}
		if len(path) > maxChain {
			throw("`%s` is used by more than %d others in a row", key, maxChain)
		}
		wip[key] = true
		for _, dependency := range dependencies {
			path = append(path, key)
			visit(dependency)
			path = path[:len(path)-1]
		}
		seen[key] = true
		delete(wip, key)
		sorted = append(sorted, key)
	}
	for key := range graph.all() {
		visit(key)
	}
	return sorted
}
