package main

import (
	"container/list"
	"sync"
)

// This memo retains only successful compilation of exact input bytes by this
// installed process. It holds exact document text and a private normalized AST,
// never caller-owned definitions/programs or disk/coverage/consent authority.
// Registry reads still
// re-own and verify the marker, head, revision and receipt before consulting it.
// A new executable has a new memo and must establish its own semantic identity.
const recipeRegistryCompileMemoEntries = 64
const recipeRegistryCompileMemoBytes = 16 << 20

type recipeRegistryCompileMemoEntry struct {
	key, canonical, semantic, definition string
}

type recipeRegistryCompileMemo struct {
	mu                   sync.Mutex
	entries              map[string]*list.Element
	order                list.List
	bytes                int
	maxEntries, maxBytes int
}

func newRecipeRegistryCompileMemo(entries, bytes int) *recipeRegistryCompileMemo {
	return &recipeRegistryCompileMemo{entries: make(map[string]*list.Element), maxEntries: entries, maxBytes: bytes}
}

var registryCompileMemo = newRecipeRegistryCompileMemo(recipeRegistryCompileMemoEntries, recipeRegistryCompileMemoBytes)

func (m *recipeRegistryCompileMemo) get(key string) (string, string, bool) {
	text, semantic, _, ok := m.getCompiled(key)
	return text, semantic, ok
}

func (m *recipeRegistryCompileMemo) getCompiled(key string) (string, string, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.entries[key]
	if e == nil {
		return "", "", "", false
	}
	m.order.MoveToFront(e)
	v := e.Value.(recipeRegistryCompileMemoEntry)
	return v.canonical, v.semantic, v.definition, true
}

func (m *recipeRegistryCompileMemo) put(key, canonical, semantic string) {
	m.putCompiled(key, canonical, semantic, "")
}

func (m *recipeRegistryCompileMemo) putCompiled(key, canonical, semantic, definition string) {
	if m.maxEntries <= 0 || len(canonical)+len(definition) > m.maxBytes {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if prior := m.entries[key]; prior != nil {
		value := prior.Value.(recipeRegistryCompileMemoEntry)
		m.bytes -= len(value.canonical) + len(value.definition)
		m.order.Remove(prior)
	}
	m.entries[key] = m.order.PushFront(recipeRegistryCompileMemoEntry{key: key, canonical: canonical, semantic: semantic, definition: definition})
	m.bytes += len(canonical) + len(definition)
	for len(m.entries) > m.maxEntries || m.bytes > m.maxBytes {
		last := m.order.Back()
		v := last.Value.(recipeRegistryCompileMemoEntry)
		delete(m.entries, v.key)
		m.bytes -= len(v.canonical) + len(v.definition)
		m.order.Remove(last)
	}
}
