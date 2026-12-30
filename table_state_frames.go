package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"

	"./internal/leveldb"
	"./internal/leveldb/opt"
	"./internal/leveldb/util"
)

// One short manifest identifies a consecutive range of fixed-width frames.
// A one-block extension writes one new frame and expires at most one old
// frame. A sequential read checks the small window against its full revision.
// Live keys have at least eight bytes. Arbitrary live keys between the two
// range bounds are valid, so select by key width as well as prefix.
type stateManifest struct {
	Schema      int
	Network     string
	Policy      statePolicy
	First, Last int64
	Revision    string
}

func frameKey(height int64) []byte {
	return binary.BigEndian.AppendUint32([]byte{'f'}, uint32(height))
}

// An explicit depth chosen before indexing has no block or checkpoint.
// A manifest with no other rows is the only valid form of that selection.
func (h stateHead) configuredOnly() bool {
	return h.Schema == 1 && h.Network == "mainnet" && h.Frames == nil &&
		h.Policy == transactionsPolicy(h.Policy.Depth) && h.Policy.Depth >= 0 &&
		h.Policy.Depth <= maxStateUndo && h.Revision == h.digest()
}

func loadStateFrames(db *leveldb.DB, raw []byte) (stateHead, error) {
	var m stateManifest
	if len(raw) > 4096 || json.Unmarshal(raw, &m) != nil || m.Schema != 1 || m.Network != "mainnet" ||
		m.Policy.Depth < 0 || m.Policy.Depth > maxStateUndo || m.First < 0 || m.Last > 1<<31-1 {
		return stateHead{}, errStateData
	}
	if m.First == 0 && m.Last == -1 {
		h := stateHead{Schema: m.Schema, Network: m.Network, Policy: m.Policy, Revision: m.Revision}
		it := db.NewIterator(nil, &opt.ReadOptions{Strict: opt.StrictAll})
		defer it.Release()
		if !h.configuredOnly() || !it.First() || string(it.Key()) != string(stateHeadKey) || it.Next() || it.Error() != nil {
			return stateHead{}, errStateData
		}
		return h, nil
	}
	if m.First > m.Last || m.Last-m.First > int64(m.Policy.Depth) {
		return stateHead{}, errStateData
	}
	h := stateHead{Schema: m.Schema, Network: m.Network, Policy: m.Policy, Revision: m.Revision, Frames: make([]stateFrame, 0, m.Last-m.First+1)}
	it := db.NewIterator(&util.Range{Start: frameKey(m.First), Limit: frameKey(m.Last + 1)}, &opt.ReadOptions{Strict: opt.StrictAll})
	defer it.Release()
	for it.Next() {
		k, v := it.Key(), it.Value()
		if len(k) == m.Policy.KeyBytes && len(k) >= 8 {
			continue
		}
		if len(k) != 5 || k[0] != 'f' || len(v) != 80 {
			return stateHead{}, errStateData
		}
		height := int64(binary.BigEndian.Uint32(k[1:]))
		if height != m.First+int64(len(h.Frames)) {
			return stateHead{}, errStateData
		}
		h.Frames = append(h.Frames, stateFrame{Height: height, Hash: hex.EncodeToString(v[:32]), Receipt: hex.EncodeToString(v[32:64]), Rows: binary.BigEndian.Uint64(v[64:]), Total: binary.BigEndian.Uint64(v[72:])})
	}
	if e := it.Error(); e != nil {
		return stateHead{}, e
	}
	if h.tip().Height != m.Last || !h.valid() {
		return stateHead{}, errStateData
	}
	return h, nil
}

func (b *stateBatch) saveFrames(batch *leveldb.Batch) error {
	h := b.head
	first, last := int64(0), h.tip().Height
	if len(h.Frames) != 0 {
		first = h.Frames[0].Height
	} else if !h.configuredOnly() || len(b.prior) != 0 || len(b.dirty) != 0 || len(b.logs) != 0 {
		return errStateData
	}
	m := stateManifest{h.Schema, h.Network, h.Policy, first, last, h.Revision}
	raw, e := json.Marshal(m)
	if e != nil || len(raw) > 4096 {
		return errStateData
	}
	for _, old := range b.prior {
		if old.Height < first || old.Height > last {
			batch.Delete(frameKey(old.Height))
		}
	}
	for _, f := range h.Frames {
		if len(b.prior) > 0 {
			i := f.Height - b.prior[0].Height
			if i >= 0 && i < int64(len(b.prior)) && b.prior[i] == f {
				continue
			}
		}
		var value [80]byte
		if n, e := hex.Decode(value[:32], []byte(f.Hash)); n != 32 || e != nil {
			return errStateData
		}
		if n, e := hex.Decode(value[32:64], []byte(f.Receipt)); n != 32 || e != nil {
			return errStateData
		}
		binary.BigEndian.PutUint64(value[64:], f.Rows)
		binary.BigEndian.PutUint64(value[72:], f.Total)
		batch.Put(frameKey(f.Height), value[:])
	}
	batch.Put(stateHeadKey, raw)
	return nil
}
