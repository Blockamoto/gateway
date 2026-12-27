package main

// An earlier profile contributes to local availability. This display snapshot
// never participates in Raw Blocks ownership, deletion, or resume decisions.
import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"./internal/updateapply"
)

// Batch the header comparisons by catalog shard. A million separate seeks and
// a permanent map of all block hashes would both be excessive for Overview.
type gatewaySelectedChain struct {
	file *os.File
	tip  int64
	buf  []byte
}

func (s *gatewaySelectedChain) load(base int64, n int) error {
	if base > s.tip {
		s.buf = s.buf[:0]
		return nil
	}
	size := min(n, int(s.tip-base+1)) * 80
	if cap(s.buf) < size {
		s.buf = make([]byte, size)
	}
	s.buf = s.buf[:size]
	_, err := s.file.ReadAt(s.buf, base*80)
	return err
}

func (s *gatewaySelectedChain) matches(i int, hash string) bool {
	if i < 0 || i >= len(s.buf)/80 {
		return false
	}
	h := hash256(s.buf[i*80 : (i+1)*80])
	return reverseHex(h[:]) == hash
}

type gatewayInventoryKey struct {
	root, hash             string
	tip, dir, prunes, size int64
}

type gatewaySourceInventory struct {
	mu      sync.Mutex
	key     gatewayInventoryKey
	expires time.Time
	view    indexTimelineSource
	cancel  context.CancelFunc
}

func (c *gatewaySourceInventory) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.key = gatewayInventoryKey{}
	c.expires = time.Time{}
	c.view = indexTimelineSource{}
}

func gatewaySourceHint(state, note string) indexTimelineSource {
	return indexTimelineSource{ID: gatewaySourceKey, Kind: "local_raw_blocks", Verification: state, Note: note, Ranges: []heightInterval{}}
}

func gatewayInventoryStamp(root string, tip int64, hash string) (gatewayInventoryKey, error) {
	key := gatewayInventoryKey{root: root, tip: tip, hash: hash, size: -1}
	if !gatewaySourceLocal(root) || checkGatewaySourceDir(root) != nil {
		return key, errGatewaySource
	}
	info, err := os.Stat(rawSegmentDir(root))
	if err != nil {
		return key, err
	}
	key.dir = info.ModTime().UnixNano()
	p := rawSegmentPrunePath(root)
	if err := updateapply.CheckPath(p); err != nil {
		return key, err
	}
	if st, err := os.Stat(p); err == nil {
		key.prunes, key.size = st.ModTime().UnixNano(), st.Size()
	} else if !os.IsNotExist(err) {
		return key, err
	}
	return key, nil
}

func checkedGatewayInventory(ctx context.Context, key gatewayInventoryKey, path string) (indexTimelineSource, error) {
	if err := updateapply.CheckPath(path); err != nil {
		return indexTimelineSource{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return indexTimelineSource{}, err
	}
	defer f.Close()
	selected := gatewaySelectedChain{file: f, tip: key.tip}
	inventory, err := scanGatewaySource(ctx, key.root, false, &selected)
	if err != nil {
		return indexTimelineSource{}, err
	}
	// Reject a moving source or header branch. The next poll will select
	// a fresh key. The source is never locked for writing by this client.
	stamp, err := gatewayInventoryStamp(key.root, key.tip, key.hash)
	if err != nil || stamp != key || selected.load(key.tip, 1) != nil || !selected.matches(0, key.hash) {
		return indexTimelineSource{}, fmt.Errorf("the earlier archive or selected chain changed during the check")
	}
	source := gatewaySourceHint("catalog_header_match", "Earlier Gateway blocks are read-only. The catalog matches local headers and file bounds. Each block is checked when opened.")
	for _, r := range inventory.Ranges {
		source.Ranges = append(source.Ranges, heightInterval{r.From, r.To})
	}
	source.Complete = !inventory.Truncated
	return source, nil
}

// Check on a background worker, once per selected branch and archive. A
// progress poll must never scan all shards or hold a header lock for that work.
func (a *app) gatewayAvailability(root string, tip int64, hash string) indexTimelineSource {
	c := &a.earlierCoverage
	unavailable := gatewaySourceHint("unavailable", "Earlier Gateway archive unavailable. Check the source in Settings.")
	key, err := gatewayInventoryStamp(root, tip, hash)
	if err != nil {
		c.invalidate()
		return unavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key == key && (c.cancel != nil || time.Now().Before(c.expires)) {
		return c.view
	}
	if c.cancel != nil {
		c.cancel()
	}
	if c.key != key || c.view.Verification != "catalog_header_match" {
		c.view = gatewaySourceHint("checking", "Checking the earlier Gateway archive against local headers.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	c.cancel = cancel
	c.key = key
	path := a.headersPath
	go func() {
		defer cancel()
		v, e := checkedGatewayInventory(ctx, key, path)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.key != key || ctx.Err() == context.Canceled {
			return
		}
		c.cancel = nil
		if e != nil {
			c.view = unavailable
			c.expires = time.Now().Add(15 * time.Second)
			return
		}
		c.view = v
		c.expires = time.Now().Add(5 * time.Minute)
	}()
	return c.view
}

// Called on the local API response after reading the shared status snapshot.
// Attach/detach must remain visible even while other inventory details are cached.
func (a *app) projectGatewaySource(out *indexStatusView) {
	t := &out.Timeline
	root := a.gatewaySourceRoot()
	t.GatewaySource = root != ""
	if root == "" {
		return
	}
	for i := range t.Tracks {
		track := &t.Tracks[i]
		if track.ID != "blocks" || track.Locked {
			continue
		}
		source := gatewaySourceHint("checking", "Waiting for checked local headers.")
		h := out.HeaderFields
		if t.TipKnown && h.Enabled && h.Issue == "" && h.Through >= 0 && h.Through == t.TipHeight && h.Hash == t.TipHash && validHash(h.Hash) {
			source = a.gatewayAvailability(root, h.Through, h.Hash)
		}
		track.Sources = append(track.Sources, source)
		track.CoverageComplete = track.CoverageComplete && source.Complete
		track.Coverage = mergeIntervals(append(track.Coverage, source.Ranges...))
		if track.CoverageComplete {
			track.Gaps = indexCoverageGaps(track.Coverage, track.PotentialFrom, max(t.TipHeight, a.shippedHashHeight()))
		} else {
			track.Gaps = nil
		}
		return
	}
}
