package main

import "fmt"

// The listing reads saved Table chunks locally, even before a block has
// been expanded. Keep only metadata for the current chunk of each source.
// The caller holds headerChainMu across selection, sorting and rendering.
type sheetSegment struct {
	pin     tableStorePin
	head    tableSegmentHead
	from    int64
	entries []bitcoinHeaderRecord
	used    bool
	failed  *tableSegmentRef
}

func (p *nativeTablePage) listSegments() {
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	pin, err := p.app.pinTableStoreLocked()
	if err != nil {
		return
	}
	for _, live := range []bool{false, true} {
		pin.live = live
		ids, err := pin.listHeads()
		if err != nil {
			continue
		}
		for _, id := range ids {
			h, err := pin.readHead(id)
			if err != nil || h.Through < h.Plan.From || (!h.Plan.Fields.has("block") && !h.Plan.Fields.has("transactions") && !h.Plan.Fields.columnar()) {
				continue
			}
			current := true
			for _, bound := range []struct {
				height int64
				hash   string
			}{{h.Plan.From, h.Plan.FromHash}, {h.Plan.To, h.Plan.ToHash}, {h.Through, h.Tip}} {
				at, e := p.app.blockHashTargetLocked(bound.height)
				if e != nil || !at.LocalHeader || at.HashDisplay != bound.hash {
					current = false
					break
				}
			}
			if current {
				p.segments = append(p.segments, sheetSegment{pin: pin, head: h})
			}
		}
	}
}
func (p *nativeTablePage) segmentBody(height int64, hash [32]byte) *SheetBody {
	if p.issue != nil {
		return nil
	}
	var savedCount *SheetBody
	for i := range p.segments {
		s := &p.segments[i]
		if savedCount != nil && s.head.Plan.Fields.columnar() && !s.head.Plan.Fields.has("block") && !s.head.Plan.Fields.has("expanded") {
			continue
		}
		if s.failed != nil && height >= s.failed.From && height <= s.failed.To {
			continue
		}
		if height < s.head.Plan.From || height > s.head.Through {
			continue
		}
		if height < s.from || height >= s.from+int64(len(s.entries)) {
			if !p.readSheetChunk(s, height) {
				continue
			}
		}
		h := s.entries[height-s.from]
		if h.TxCount > 0 && hash256(h.Header[:]) == hash {
			s.used = true
			if h.Length > 0 {
				return sheetBodySize(uint64(h.TxCount), int(h.Length))
			}
			// The exact count is shared structural information. It remains
			// useful after extraction, even with no complete block size.
			if s.head.Plan.Fields.columnar() {
				savedCount = sheetBodySize(uint64(h.TxCount), 0)
			}
		}
	}
	return savedCount
}
func (p *nativeTablePage) readSheetChunk(s *sheetSegment, height int64) bool {
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	n, err := s.head.findHeight(s.pin, height)
	if err != nil {
		return false
	}
	ref, err := s.head.ref(s.pin, n)
	if err != nil || height < ref.From || height > ref.To {
		return false
	}
	s.failed = &ref
	p.readBytes += ref.Bytes
	if p.readBytes > 256<<20 {
		p.issue = fmt.Errorf("saved Table metadata scan exceeds 256 MiB. Narrow the height range")
		return false
	}
	f, _, err := s.head.openChunkRef(p.ctx, s.pin, ref)
	if err != nil {
		return false
	}
	if _, err = f.verifyLocked(p.ctx, p.app); err != nil {
		return false
	}
	s.failed = nil
	s.from, s.entries = ref.From, f.headers
	return true
}
func (p *nativeTablePage) confirmSegments() error {
	if p.issue != nil {
		return p.issue
	}
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	for i := range p.segments {
		s := &p.segments[i]
		if !s.used {
			continue
		}
		if err := s.pin.check(); err != nil {
			return err
		}
		now, err := s.pin.readHead(s.head.id())
		if err != nil || now.Checksum != s.head.Checksum {
			return fmt.Errorf("saved Table range changed. Refresh the page")
		}
	}
	return nil
}
