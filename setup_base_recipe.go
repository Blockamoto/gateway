package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"time"
)

const baseRecipeTitle = "Base recipe"

const legacyBaseHeader = "blocks\ningredient decoded_header\ncollect decoded_header"

var headerVialKeys = [...]string{"header_version", "previous_hash", "merkle_root", "timestamp", "bits", "nonce"}

func baseRecipeText(raw bool) string {
	if raw {
		return "blocks\ningredient raw_block\ncollect raw_block"
	}
	var text strings.Builder
	text.WriteString("blocks\ningredient decoded_header")
	for _, key := range headerVialKeys {
		text.WriteString("\ncollect " + key + " field " + key)
	}
	return text.String()
}

// Keep setup as a recipe author. After the first placement Alchemy owns the
// definition and the user can rename, remove or move its track independently.
func (a *app) configureBaseRecipe(ctx context.Context, s *setupProgress, choice firstRecipeOptions, migration bool) error {
	choice.Headers = true
	choice.Hashes = true // backward-compatible receipt; hashes never get their own track
	text := baseRecipeText(choice.Blocks)
	id := s.BaseRecipeID
	previous := s.BaseRecipeRevision
	var entry bTrackEntry
	if id != "" {
		if s.FirstRecipe != nil && s.FirstRecipe.Blocks == choice.Blocks {
			return nil // no automatic re-placement, re-arming or overwrite after editing
		}
		current, err := readBTrackFile(a.dataDir, id, "")
		if err != nil {
			return err
		}
		if previous == "" || current.Revision != previous && (current.Recipe != text || current.Title != baseRecipeTitle) {
			return fmt.Errorf("Base recipe has changed. Open it in Alchemy to edit it")
		}
	} else {
		// Older profiles may already use this ID for a user-created recipe.
		id = "base-recipe"
		for n := 2; ; n++ {
			existing, err := readBTrackFile(a.dataDir, id, "")
			if errors.Is(err, os.ErrNotExist) {
				break
			}
			if err != nil {
				return err
			}
			if existing.Title == baseRecipeTitle && (existing.Recipe == text || !choice.Blocks && existing.Recipe == legacyBaseHeader) && existing.canRun() {
				// A missing setup receipt does not imply a new recipe. A
				// compatible older interpreter gives the same text a different
				// revision. Keep that revision and its saved results intact.
				entry = existing
				break
			}
			if n > recipeRegistryMaxEntries+1 {
				return fmt.Errorf("recipe definition limit reached")
			}
			id = fmt.Sprintf("base-recipe-%d", n)
		}
	}
	if setupRetentionFor(a.indexRunSnapshot()).Locked {
		return fmt.Errorf("finish the current run before changing the Base recipe")
	}
	var err error
	if entry.ID == "" {
		entry, err = a.saveBTrack(ctx, bTrackEntry{ID: id, Title: baseRecipeTitle, Recipe: text}, previous)
		if err != nil {
			return err
		}
	}
	if s.BaseRecipeID == "" {
		if err = a.placeBaseRecipe(ctx, entry); err != nil {
			return err
		}
		if err = a.prepareBaseRecipe(entry.ID, migration, choice.Blocks); err != nil {
			return err
		}
	}
	s.BaseRecipeID, s.BaseRecipeRevision = entry.ID, entry.Revision
	s.FirstRecipe = &choice
	return nil
}

func (a *app) placeBaseRecipe(ctx context.Context, e bTrackEntry) error {
	indexLayoutMu.Lock()
	defer indexLayoutMu.Unlock()
	d, err := readStoredIndexLayout(ctx, a.dataDir)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, n := range d.Hierarchy {
		if n.Kind == "track" && n.Index == e.ID {
			return nil
		}
		used[n.ID] = true
	}
	nodeID := e.ID
	for n := 2; used[nodeID]; n++ {
		nodeID = fmt.Sprintf("%s-%d", e.ID, n)
	}
	d.Hierarchy = append(d.Hierarchy, indexPresentationNode{ID: nodeID, Kind: "track", Name: e.Title, Index: e.ID})
	if err = validateIndexPresentation(d.Hierarchy); err != nil {
		return err
	}
	if d.Revision == ^uint64(0) {
		return fmt.Errorf("timeline layout revision exhausted")
	}
	if err = prepareIndexPresentation(&d); err != nil {
		return err
	}
	return writeIndexPresentation(a.dataDir, &d)
}

// Indexing still requires Play. No separate Raw Blocks consumer is necessary:
// the raw_block ingredient uses the normal shared Alchemy result store.
func (a *app) prepareBaseRecipe(id string, migration, raw bool) error {
	a.indexRunMu.Lock()
	defer a.indexRunMu.Unlock()
	if err := a.loadIndexRunLocked(); err != nil {
		return err
	}
	prior := cloneIndexRunDocument(a.indexRunState)
	if setupRetentionFor(prior).Locked {
		return fmt.Errorf("the timeline is busy; retry after the current run")
	}
	req := cloneIndexRunDocument(prior).Prepared
	if _, exists := runSelection(req, id); exists {
		return nil
	}
	fresh := !prior.Configured && len(req.Consumers) == 0 && req.In == nil && req.Out == nil
	kept := make([]indexRunSelection, 0, len(req.Consumers)+1)
	armed := fresh && !migration
	for _, c := range req.Consumers {
		if !c.Recipe && (c.Index == "blocks" || c.Index == "headers" || c.Index == blockHeightIndex) {
			if migration && c.Index == "blocks" && c.Armed {
				armed = true
			}
			continue
		}
		kept = append(kept, c)
	}
	if fresh {
		zero := int64(0)
		req.In = &zero
	}
	req.Consumers = append(kept, indexRunSelection{Index: id, Recipe: true, Armed: armed, Live: armed && !migration && !raw})
	normalized, err := normalizeStoredIndexRunRequest(req)
	if err != nil {
		return err
	}
	a.indexRunState.Prepared = normalized
	a.indexRunState.Configured = true
	if err = a.persistIndexRunLocked(); err != nil {
		a.indexRunState = prior
		return err
	}
	return nil
}

// No setup choice means no track. Once migrated, restarting cannot resurrect a
// removed placement or overwrite an Alchemy edit. Retry interrupted migrations.
func (a *app) migrateBaseRecipe(ctx context.Context) {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	s := a.readSetup()
	if s.FirstRecipe == nil || s.BaseRecipeID != "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if err := a.configureBaseRecipe(ctx, &s, *s.FirstRecipe, true); err != nil {
		log.Printf("Base recipe migration deferred: %v", err)
		return
	}
	if err := atomicWriteJSON(a.setupPath(), s); err != nil {
		log.Printf("Base recipe receipt could not be saved: %v", err)
	}
}

// This optimization belongs to the recipe shape, never to the installation
// track ID. Edited recipes needing body data use normal verified block input.
type headerVial struct{ name, key string }

func (e bTrackEntry) headerVials() []headerVial {
	if e.Kind != "alchemy" || e.State != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(e.Recipe), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "blocks" || strings.TrimSpace(lines[1]) != "ingredient decoded_header" {
		return nil
	}
	var result []headerVial
	for _, line := range lines[2:] {
		w := strings.Fields(line)
		if len(w) == 2 && w[0] == "collect" {
			result = append(result, headerVial{name: w[1]})
			continue
		}
		if len(w) != 4 || w[0] != "collect" || w[2] != "field" || !slices.Contains(headerVialKeys[:], w[3]) {
			return nil
		}
		result = append(result, headerVial{name: w[1], key: w[3]})
	}
	return result
}

func (e bTrackEntry) headerResult(b blockView) (json.RawMessage, error) {
	return e.projectHeader(b, 0)
}

func (e bTrackEntry) projectHeader(b blockView, transactionCount int) (json.RawMessage, error) {
	vials := e.headerVials()
	raw := b.verifiedHeader
	if len(vials) == 0 || len(raw) != 80 || !b.Verification.HeaderChainMatch || b.Height < 0 {
		return nil, fmt.Errorf("recipe requires a verified selected header")
	}
	hash := hash256(raw)
	if reverseHex(hash[:]) != b.Hash {
		return nil, fmt.Errorf("recipe header differs from selected block")
	}
	// Match alchemy_fields._header, including signed version and field order.
	read := binary.LittleEndian.Uint32
	values := map[string]any{
		"header_version": int32(read(raw)), "previous_hash": reverseHex(raw[4:36]), "merkle_root": reverseHex(raw[36:68]),
		"timestamp": read(raw[68:]), "bits": read(raw[72:]), "nonce": read(raw[76:]),
	}
	rows := make([]bTrackRow, 0, len(vials))
	for _, vial := range vials {
		value := values[vial.key]
		if vial.key == "" {
			value = fmt.Sprintf(`{"version":%d,"previous_hash":"%s","merkle_root":"%s","timestamp":%d,"bits":%d,"nonce":%d}`, values["header_version"], values["previous_hash"], values["merkle_root"], values["timestamp"], values["bits"], values["nonce"])
		}
		fields := make(map[string]json.RawMessage, len(e.Schema))
		for key := range e.Schema {
			fields[key] = json.RawMessage("null")
		}
		for k, v := range map[string]any{"height": b.Height, "from_height": b.Height, "block_hash": b.Hash, "bottle": vial.name, "value": value, "group": "block"} {
			if _, ok := e.Schema[k]; !ok {
				return nil, fmt.Errorf("invalid header recipe schema")
			}
			fields[k], _ = json.Marshal(v)
		}
		rows = append(rows, bTrackRow{Fields: fields})
	}
	return json.Marshal(bTrackResult{Height: b.Height, Hash: b.Hash, Index: e.ID, Revision: e.Revision, Kind: e.Kind, Schema: e.Schema, Transactions: []bTrackTransaction{}, TransactionCount: transactionCount, Rows: rows})
}
