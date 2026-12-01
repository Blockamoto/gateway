package main

// The streaming profile bounds a complete source evaluation. These accounting
// limits describe interpreter-owned builder storage and charged allocation,
// not Go heap/RSS, source decoding, or the storage backend's private buffers.
import (
	"fmt"
	"unicode/utf8"
)

const recipeStreamingMaxWork = 1_000_000_000
const recipeStreamingMaxBuilders = 32
const recipeStreamingMaxItems = 1_000_000
const recipeStreamingMaxByteValue = 16 << 20
const recipeStreamingMaxOwnedBytes uint64 = 1 << 30
const recipeStreamingMaxAllocatedBytes uint64 = 32 << 30
const recipeStreamingCopyChunk = 64 << 10

type recipeStreamGroup struct {
	key    string
	values []recipeOrderedValue
}
type recipeStreamBuilder struct {
	kind   string
	items  []recipeOrderedValue
	bytes  []byte
	groups []recipeStreamGroup
	index  map[string]int
	nodes  int
	count  int
}
type recipeStreamSeal struct {
	entries []recipeOrderedValue
	index   map[string]int
}
type recipeStreamingState struct {
	builders                   map[string]*recipeStreamBuilder
	seals                      map[uint32]recipeStreamSeal
	nextSeal                   uint32
	ownedBytes, allocatedBytes uint64
}

func (m *recipeOrderedMachine) streamingV2() bool {
	return m.executionProfile == recipeOrderedStreamingProfile
}
func (m *recipeOrderedMachine) workLimit() int {
	if m.maxWork > 0 && m.maxWork < recipeOrderedMaxWork {
		return m.maxWork
	}
	if m.streamingV2() {
		return recipeStreamingMaxWork
	}
	return recipeOrderedMaxWork
}
func (m *recipeOrderedMachine) streamingState() (*recipeStreamingState, error) {
	if !m.streamingV2() {
		return nil, fmt.Errorf("streaming instruction requires %s", recipeOrderedStreamingProfile)
	}
	if m.streamState == nil {
		m.streamState = &recipeStreamingState{builders: map[string]*recipeStreamBuilder{}, seals: map[uint32]recipeStreamSeal{}}
	}
	return m.streamState, nil
}
func (m *recipeOrderedMachine) streamWork(n int) error {
	if n < 0 || n > m.workLimit()-m.work {
		return errRecipeStateBudget
	}
	if err := m.chargeHostWork(n); err != nil {
		return err
	}
	m.work += n
	return m.ctx.Err()
}
func (m *recipeOrderedMachine) streamReserve(bytes uint64, owned bool) error {
	s, err := m.streamingState()
	if err != nil {
		return err
	}
	if err = m.ctx.Err(); err != nil {
		return err
	}
	if s.allocatedBytes > recipeStreamingMaxAllocatedBytes || bytes > recipeStreamingMaxAllocatedBytes-s.allocatedBytes || owned && (s.ownedBytes > recipeStreamingMaxOwnedBytes || bytes > recipeStreamingMaxOwnedBytes-s.ownedBytes) {
		return errRecipeStateBudget
	}
	s.allocatedBytes += bytes
	if owned {
		s.ownedBytes += bytes
	}
	return nil
}
func recipeStreamMapBytes(n int) uint64 {
	slots := 8
	for n > slots*7/8 {
		slots *= 2
	}
	return 128 + uint64(slots)*256
}
func (m *recipeOrderedMachine) streamBoundary() error {
	if m.streamState != nil && len(m.streamState.builders) != 0 {
		return fmt.Errorf("live builder at execution boundary")
	}
	return nil
}

// The explicit v2 profile also charges recursive checks at ordinary value
// boundaries. Otherwise a frozen large value could be emitted repeatedly for
// constant work despite each emit revalidating its complete tree. The absent
// profile retains the original checker and its exact successful work counts.
func (m *recipeOrderedMachine) valueCheck(v recipeOrderedValue, depth int) error {
	if m.remainingWork != nil {
		remaining := recipeOrderedMaxWork
		return recipeOrderedCheckVisit(v, depth, &remaining, func(recipeOrderedValue) error {
			if err := m.ctx.Err(); err != nil {
				return err
			}
			return m.chargeHostWork(1)
		})
	}
	if !m.streamingV2() {
		return recipeOrderedCheck(v, depth)
	}
	remaining := recipeOrderedMaxWork
	return recipeOrderedCheckVisit(v, depth, &remaining, func(value recipeOrderedValue) error {
		if len(value.Bytes) > recipeStreamingMaxByteValue || len(value.Text) > recipeStreamingMaxByteValue {
			return errRecipeStateBudget
		}
		return m.encodingWork(len(value.Bytes) + len(value.Text))
	})
}

// Existing helpers retain their return values and v1 accounting. In v2 their
// linear scalar scans/copies also consume work; scalar bounds keep any single
// standard-library operation bounded between cancellation observations.
func (m *recipeOrderedMachine) streamLegacyCallWork(name string, args []recipeOrderedValue) error {
	if name == "bytes_slice" {
		if len(args) == 3 && args[0].Kind == "bytes" && args[1].Kind == "uint" && args[2].Kind == "uint" && args[1].Uint <= args[2].Uint && args[2].Uint <= uint64(len(args[0].Bytes)) {
			length := args[2].Uint - args[1].Uint
			if length > recipeStreamingMaxByteValue {
				return errRecipeStateBudget
			}
			return m.encodingWork(int(length))
		}
		return nil
	}
	switch name {
	case "text_concat", "bytes_ascii", "bytes_concat", "bytes_equal", "bytes_find", "bytes_find_fold_ascii", "media_type", "eq", "get", "object_find", "outpoint", "bip30_exception":
		for _, value := range args {
			if value.Kind != "bytes" && value.Kind != "text" {
				continue
			}
			if err := m.streamScalarWork(value); err != nil {
				return err
			}
		}
	}
	return nil
}
func (m *recipeOrderedMachine) streamScalarWork(value recipeOrderedValue) error {
	if len(value.Bytes) > recipeStreamingMaxByteValue || len(value.Text) > recipeStreamingMaxByteValue {
		return errRecipeStateBudget
	}
	return m.encodingWork(len(value.Bytes) + len(value.Text))
}

// Validate only the new subtree. Size accounting is conservative and includes
// object buckets, keys, empty items, and repeated shared subtrees separately.
func (m *recipeOrderedMachine) streamMeasure(v recipeOrderedValue) (uint64, int, error) {
	remaining := recipeOrderedMaxWork
	var size uint64
	err := recipeOrderedCheckVisit(v, 0, &remaining, func(value recipeOrderedValue) error {
		if len(value.Bytes) > recipeStreamingMaxByteValue || len(value.Text) > recipeStreamingMaxByteValue {
			return errRecipeStateBudget
		}
		n := uint64(128 + len(value.Bytes) + len(value.Text))
		if value.Kind == "object" {
			n += recipeStreamMapBytes(len(value.Object))
		}
		if n > recipeStreamingMaxOwnedBytes-size {
			return errRecipeStateBudget
		}
		size += n
		return m.encodingWork(len(value.Bytes) + len(value.Text))
	})
	return size, recipeOrderedMaxWork - remaining, err
}
func (m *recipeOrderedMachine) streamCopyBytes(dst, src []byte) error {
	for at := 0; at < len(src); at += recipeStreamingCopyChunk {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		end := at + recipeStreamingCopyChunk
		if end > len(src) {
			end = len(src)
		}
		copy(dst[at:end], src[at:end])
	}
	return m.ctx.Err()
}
func (m *recipeOrderedMachine) streamClone(v recipeOrderedValue) (recipeOrderedValue, error) {
	if err := m.tick(0); err != nil {
		return recipeOrderedValue{}, err
	}
	v.streamSeal = 0
	switch v.Kind {
	case "bytes":
		if v.Bytes == nil {
			return v, nil
		}
		data := make([]byte, len(v.Bytes))
		if err := m.streamCopyBytes(data, v.Bytes); err != nil {
			return recipeOrderedValue{}, err
		}
		v.Bytes = data
	case "list":
		items := make([]recipeOrderedValue, len(v.List))
		for i, item := range v.List {
			x, err := m.streamClone(item)
			if err != nil {
				return recipeOrderedValue{}, err
			}
			items[i] = x
		}
		v.List = items
	case "object":
		members := make(map[string]recipeOrderedValue, len(v.Object))
		for k, item := range v.Object {
			x, err := m.streamClone(item)
			if err != nil {
				return recipeOrderedValue{}, err
			}
			members[k] = x
		}
		v.Object = members
	case "ranges":
		ranges := make(recipeOrderedRanges, len(v.Ranges))
		for i, item := range v.Ranges {
			if err := m.tick(0); err != nil {
				return recipeOrderedValue{}, err
			}
			ranges[i] = item
		}
		v.Ranges = ranges
	}
	// Go strings are immutable; sharing their storage cannot expose mutable
	// ownership. They were included in the conservative retained-byte charge.
	return v, nil
}
func recipeStreamCapacity(current, needed int) int {
	if current == 0 {
		current = 1
	}
	for current < needed {
		if current > recipeStreamingMaxItems/2 {
			return needed
		}
		current *= 2
	}
	return current
}
func (m *recipeOrderedMachine) streamGrowItems(items []recipeOrderedValue, needed int) ([]recipeOrderedValue, error) {
	if needed <= cap(items) {
		return items, nil
	}
	capacity := recipeStreamCapacity(cap(items), needed)
	if err := m.streamReserve(uint64(capacity)*128, true); err != nil {
		return nil, err
	}
	if err := m.streamWork(len(items)); err != nil {
		return nil, err
	}
	next := make([]recipeOrderedValue, len(items), capacity)
	for at := 0; at < len(items); at += 256 {
		if err := m.ctx.Err(); err != nil {
			return nil, err
		}
		end := at + 256
		if end > len(items) {
			end = len(items)
		}
		copy(next[at:end], items[at:end])
	}
	return next, nil
}

func (m *recipeOrderedMachine) execBuilder(s *recipeOrderedInstruction, depth int) error {
	state, err := m.streamingState()
	if err != nil {
		return err
	}
	if s.Name == "" {
		return fmt.Errorf("builder name required")
	}
	b, have := state.builders[s.Name]
	if s.Op == "builder_begin" {
		if have {
			return fmt.Errorf("builder is already live: %s", s.Name)
		}
		if len(state.builders) >= recipeStreamingMaxBuilders {
			return errRecipeStateBudget
		}
		if s.Kind != "list" && s.Kind != "bytes" && s.Kind != "groups" {
			return fmt.Errorf("unknown builder kind")
		}
		if err = m.streamReserve(256, true); err != nil {
			return err
		}
		b = &recipeStreamBuilder{kind: s.Kind, nodes: 1}
		if s.Kind == "list" {
			b.items = []recipeOrderedValue{}
		}
		if s.Kind == "groups" {
			b.groups = []recipeStreamGroup{}
			b.index = map[string]int{}
		}
		state.builders[s.Name] = b
		return nil
	}
	if !have {
		return fmt.Errorf("builder is not live: %s", s.Name)
	}
	switch s.Op {
	case "builder_drop":
		delete(state.builders, s.Name)
		return nil
	case "builder_freeze":
		if s.As == "" {
			return fmt.Errorf("builder freeze target required")
		}
		value, err := m.freezeBuilder(b)
		if err != nil {
			return err
		}
		delete(state.builders, s.Name)
		m.vars[s.As] = value
		return nil
	case "builder_add":
		value, err := m.eval(s.Expr, depth+1)
		if err != nil {
			return err
		}
		key := ""
		if b.kind == "groups" {
			k, err := m.eval(s.Key, depth+1)
			if err != nil {
				return err
			}
			if k.Kind != "text" {
				return fmt.Errorf("group builder key requires text")
			}
			key = k.Text
		} else if !recipeResumeExprEmpty(s.Key) {
			return fmt.Errorf("builder key requires groups")
		}
		prior, err := m.addBuilder(b, key, value)
		if err != nil {
			return err
		}
		if s.As != "" {
			m.vars[s.As] = rovUint(uint64(prior))
		}
		return nil
	}
	return fmt.Errorf("unknown builder operation")
}

func (m *recipeOrderedMachine) addBuilder(b *recipeStreamBuilder, key string, value recipeOrderedValue) (int, error) {
	if b.count >= recipeStreamingMaxItems {
		return 0, errRecipeStateBudget
	}
	if b.kind == "groups" {
		if len(key) > recipeStreamingMaxByteValue {
			return 0, errRecipeStateBudget
		}
		if err := m.encodingWork(len(key)); err != nil {
			return 0, err
		}
		if !utf8.ValidString(key) {
			return 0, fmt.Errorf("group builder key requires text")
		}
	}
	if b.kind == "bytes" {
		if value.Kind != "bytes" {
			return 0, fmt.Errorf("byte builder requires bytes")
		}
		if len(value.Bytes) > recipeStreamingMaxByteValue-len(b.bytes) {
			return 0, errRecipeStateBudget
		}
		if err := m.encodingWork(len(value.Bytes)); err != nil {
			return 0, err
		}
		prior := len(b.bytes)
		needed := prior + len(value.Bytes)
		// Copy incoming bytes privately before mutating an existing backing
		// array; cancellation leaves the previous builder contents unchanged.
		if err := m.streamReserve(uint64(len(value.Bytes)), true); err != nil {
			return 0, err
		}
		incoming := make([]byte, len(value.Bytes))
		if err := m.streamCopyBytes(incoming, value.Bytes); err != nil {
			return 0, err
		}
		next := b.bytes
		if needed > cap(next) {
			capacity := cap(next) * 2
			if capacity < needed {
				capacity = needed
			}
			if capacity > recipeStreamingMaxByteValue {
				capacity = needed
			}
			if err := m.streamReserve(uint64(capacity), true); err != nil {
				return 0, err
			}
			if err := m.encodingWork(len(next)); err != nil {
				return 0, err
			}
			grown := make([]byte, len(next), capacity)
			if err := m.streamCopyBytes(grown, next); err != nil {
				return 0, err
			}
			next = grown
		}
		if err := m.ctx.Err(); err != nil {
			return 0, err
		}
		next = next[:needed]
		// Incoming is at most16MiB; copying chunks is cancellable. The new
		// suffix is inaccessible until the final slice-header commit below.
		if err := m.streamCopyBytes(next[prior:], incoming); err != nil {
			return 0, err
		}
		b.bytes = next
		b.count++
		return prior, nil
	}
	size, nodes, err := m.streamMeasure(value)
	if err != nil {
		return 0, err
	}
	if nodes > recipeOrderedMaxWork-b.nodes {
		return 0, errRecipeStateBudget
	}
	position, newGroup := 0, false
	prior := len(b.items)
	if b.kind == "groups" {
		var exists bool
		position, exists = b.index[key]
		newGroup = !exists
		if newGroup {
			if len(key) > recipeStreamingMaxByteValue || 3 > recipeOrderedMaxWork-b.nodes-nodes {
				return 0, errRecipeStateBudget
			}
			position = len(b.groups)
			prior = 0
			size += uint64(len(key)) + 256
		} else {
			prior = len(b.groups[position].values)
		}
	}
	if err = m.streamReserve(size, true); err != nil {
		return 0, err
	}
	owned, err := m.streamClone(value)
	if err != nil {
		return 0, err
	}
	items := b.items
	if b.kind == "groups" {
		if newGroup {
			items = []recipeOrderedValue{}
		} else {
			items = b.groups[position].values
		}
	}
	next, err := m.streamGrowItems(items, len(items)+1)
	if err != nil {
		return 0, err
	}
	if err = m.ctx.Err(); err != nil {
		return 0, err
	}
	next = append(next, owned)
	if b.kind == "list" {
		b.items = next
	} else {
		if newGroup {
			if len(b.groups) == cap(b.groups) {
				capacity := recipeStreamCapacity(cap(b.groups), len(b.groups)+1)
				if err = m.streamReserve(uint64(capacity)*64, true); err != nil {
					return 0, err
				}
				if err = m.streamWork(len(b.groups)); err != nil {
					return 0, err
				}
				grown := make([]recipeStreamGroup, len(b.groups), capacity)
				for i, g := range b.groups {
					if i%256 == 0 {
						if err = m.ctx.Err(); err != nil {
							return 0, err
						}
					}
					grown[i] = g
				}
				b.groups = grown
			}
			b.groups = append(b.groups, recipeStreamGroup{key: key, values: next})
			b.index[key] = position
			b.nodes += 3
		} else {
			b.groups[position].values = next
		}
	}
	b.nodes += nodes
	b.count++
	return prior, nil
}

func (m *recipeOrderedMachine) freezeBuilder(b *recipeStreamBuilder) (recipeOrderedValue, error) {
	value := recipeOrderedValue{}
	switch b.kind {
	case "list":
		value = recipeOrderedValue{Kind: "list", List: b.items}
	case "bytes":
		value = recipeOrderedValue{Kind: "bytes", Bytes: b.bytes}
	case "groups":
		if err := m.streamReserve(uint64(len(b.groups))*(128+recipeStreamMapBytes(2)), true); err != nil {
			return value, err
		}
		entries := make([]recipeOrderedValue, len(b.groups))
		for i, g := range b.groups {
			if err := m.tick(0); err != nil {
				return value, err
			}
			entries[i] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"key": rovText(g.key), "value": {Kind: "list", List: g.values}}}
		}
		value = recipeOrderedValue{Kind: "list", List: entries}
	default:
		return value, fmt.Errorf("unknown builder kind")
	}
	if err := m.protocolValueCheck(value); err != nil {
		return recipeOrderedValue{}, err
	}
	if b.kind == "groups" {
		state, _ := m.streamingState()
		if state.nextSeal == ^uint32(0) {
			return recipeOrderedValue{}, errRecipeStateBudget
		}
		state.nextSeal++
		value.streamSeal = state.nextSeal
		state.seals[value.streamSeal] = recipeStreamSeal{entries: value.List, index: b.index}
	}
	return value, nil
}

// Only this machine's terminal freeze can issue a seal. The registry owns the
// exact backing array, so a stale/foreign ID or transformed/deserialized list
// cannot gain index authority. Source/state/sink adapters borrow immutable
// values and must copy before mutation; this is the existing interpreter API.
func (m *recipeOrderedMachine) groupedFind(entries, key recipeOrderedValue) (recipeOrderedValue, error) {
	state, err := m.streamingState()
	if err != nil {
		return recipeOrderedValue{}, err
	}
	if entries.Kind != "list" || entries.List == nil || key.Kind != "text" {
		return recipeOrderedValue{}, fmt.Errorf("grouped_find requires grouped list and text key")
	}
	if err = m.streamScalarWork(key); err != nil {
		return recipeOrderedValue{}, err
	}
	if !utf8.ValidString(key.Text) {
		return recipeOrderedValue{}, fmt.Errorf("grouped_find requires grouped list and text key")
	}
	if seal, ok := state.seals[entries.streamSeal]; entries.streamSeal != 0 && ok && len(seal.entries) == len(entries.List) && (len(entries.List) == 0 || &seal.entries[0] == &entries.List[0]) {
		if i, have := seal.index[key.Text]; have {
			return entries.List[i].Object["value"], nil
		}
		return recipeOrderedValue{Kind: "missing"}, nil
	}
	// Plain lists have no trusted index. Validate the whole list, including a
	// malformed/duplicate suffix after a matching key, and charge every visit.
	if err = m.protocolValueCheck(entries); err != nil {
		return recipeOrderedValue{}, err
	}
	if err = m.streamReserve(uint64(len(entries.List))*256, false); err != nil {
		return recipeOrderedValue{}, err
	}
	seen := make(map[string]bool, len(entries.List))
	result := recipeOrderedValue{Kind: "missing"}
	for _, entry := range entries.List {
		if err = m.tick(0); err != nil {
			return recipeOrderedValue{}, err
		}
		if entry.Kind != "object" || len(entry.Object) != 2 || entry.Object["key"].Kind != "text" || entry.Object["value"].Kind != "list" || entry.Object["value"].List == nil {
			return recipeOrderedValue{}, fmt.Errorf("invalid grouped entry")
		}
		k := entry.Object["key"].Text
		if seen[k] {
			return recipeOrderedValue{}, fmt.Errorf("duplicate grouped key")
		}
		seen[k] = true
		if k == key.Text {
			result = entry.Object["value"]
		}
	}
	return result, nil
}
