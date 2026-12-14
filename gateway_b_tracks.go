package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"./internal/updateapply"
)

const bTrackSource = "workbench.block"

// A revision also pins the shipped decoder and language semantics. The archived
// rows remain readable after an interpreter update; continuing a run requires
// reviewing the recipe under that implementation.
var bTrackInterpreter = sync.OnceValue(func() string {
	files := []string{"bitcoin.py", "engine.py", "cbor_reader.py", "script_flow.py", "node_worker.py", "alchemy.py", "alchemy_fields.py", "alchemy_structure.py", "alchemy_state.py", "alchemy_parse.py", "alchemy_operations.py", "alchemy_allocation.py"}
	hashes := make([]string, 0, len(files))
	for _, name := range files {
		data, err := bRecipeRuntime.ReadFile("experiment-b/" + name)
		if err != nil {
			return ""
		}
		hashes = append(hashes, recipeStoreHash(data))
	}
	return indexDigest(hashes)
})

type bTrackEntry struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	Recipe       string            `json:"recipe"`
	Revision     string            `json:"revision"`
	SemanticHash string            `json:"semantic_hash"`
	Runnable     bool              `json:"runnable"`
	Kind         string            `json:"kind"`
	Schema       map[string]string `json:"schema"`
	Interpreter  string            `json:"interpreter,omitempty"`
	State        *bTrackStateSpec  `json:"state,omitempty"`
}
type bTrackRange struct {
	Start int64 `json:"start_height"`
	End   int64 `json:"end_height"`
}
type bTrackListing struct {
	bTrackEntry
	Coverage      []bTrackRange `json:"coverage"`
	Truncated     bool          `json:"coverage_truncated"`
	CoverageError string        `json:"coverage_error,omitempty"`
}

func validBTrackID(id string) bool {
	if !recipeRegistryID.MatchString(id) || id == "txio" || strings.HasPrefix(id, "txio-") || bitmapConsumerID(id) {
		return false
	}
	_, err := findIndexDefinition(id)
	return err != nil
}

// Archived projections remain inspectable. Their original interpreters
// could also execute specialised steps which the current engine omits.
// Match whole operation names, never names supplied to collect or branch.
func (e bTrackEntry) retiredStep() string {
	if e.Kind != "alchemy" {
		return ""
	}
	for _, line := range strings.FieldsFunc(e.Recipe, func(r rune) bool {
		switch r {
		case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			return true
		}
		return false
	}) {
		if words := strings.Fields(line); len(words) > 0 {
			switch words[0] {
			case "inputs", "outputs", "creation_status", "derive_address", "assign_ranges", "remove_spent", "movements", "ledger", "track", "resolve", "mark", "propagate", "number_positions", "link_claims", "commit":
				return words[0]
			}
		}
	}
	return ""
}

func (e bTrackEntry) canRun() bool {
	if e.ID == blockHeightIndex || !e.Runnable || e.Interpreter == "" || e.retiredStep() != "" {
		return false
	}
	current := bTrackInterpreter()
	if e.Interpreter == current {
		return true
	}
	// Compatibility applies only after rejecting retired steps. An unreviewed
	// interpreter may run its own recipes but never inherits older revisions.
	previous := false
	for _, version := range []string{priorTableInterpreter, sparseTableInterpreter, blockFieldsInterpreter,
		alchemyInterpreter, extendedAlchemyInterpreter, bottleInterpreter, structureInterpreter, ledgerInterpreter, parseInterpreter, progressInterpreter, sourceSpanInterpreter, instructionInterpreter, instructionFieldInterpreter, sharedScriptInterpreter, opcodeSetInterpreter, operationInterpreter, rangeInterpreter, colourInterpreter, allocationInterpreter, positionInterpreter, counterInterpreter, portableCounterInterpreter, directFieldInterpreter, savedFieldInterpreter, memoryInterpreter, registrationInterpreter, linkedClaimsInterpreter, outputStepsInterpreter, directOutputsInterpreter, rawAlchemyInterpreter, scriptParentInterpreter, singleVialInterpreter} {
		if version == current {
			return previous
		}
		if version == e.Interpreter {
			previous = true
		}
	}
	return false
}

// The raw editor retires specialised operations. Surviving operations retain their row format.
const rawAlchemyInterpreter = "60eac37acd808109be2b6b310701fd6f79d1f6326008256577b59ce60405527e"

// Require the original script hierarchy when projecting saved values.
const scriptParentInterpreter = "bd067b50843d2c5de56b15f4f24eb57b27c7351dcedaaad32f5c3d67b5ee2121"

// Field projections add occurrence coordinates while preserving legacy recipes.
const singleVialInterpreter = "74886c8ac89a726cd840ebf92f0a8d5bbfecc5b4cdd5a93a82b0236c4cdc276a"

// Saved field evaluation keeps the live recipe and checkpoint formats unchanged.
const directFieldInterpreter = "57cd45d7f9d2b8e99514cb48bb4df7d52ae0df201806d99d4a44553c6820a187"
const savedFieldInterpreter = "3265e5fe5037223fbafb2632febd81077635cc8639a35d7a6589fa224f3b25e0"

// Keyed recipe memory and opt-in parent verification preserve prior recipe defaults.
const memoryInterpreter = "25dba36ff3f121cc17d67721a6b07be6b34d71348ff6f4c10758ec308632c896"

// Compatible key aliases and a separate claimed parent ID for registration checks.
const registrationInterpreter = "97b5146988903a619c960e8c4c74dddb5036ee5a5baefa88bcc5375a6648c0c9"

// Typed child-claim validation is opt-in and leaves earlier operation semantics intact.
const linkedClaimsInterpreter = "c3b90a5f393dcec2c1254af63cab50a4736a523386444107d1fb1758cd76905e"

// Explicit output operations share the existing checkpoint and legacy row formats.
const outputStepsInterpreter = "fd8ed9d780fa18c7a73c0e26d8ff33fec9508d6e0b3ba40d6b850c247f434e75"

// Tracking directly from complete inputs and outputs leaves earlier operations unchanged.
const directOutputsInterpreter = "37293d86b3925f223943aa22c3879db87ac9a48809883fe09f36695f8304144d"

// Git stores the same Python sources with LF endings in a fresh checkout.
const portableCounterInterpreter = "d4c110873a6bd57873fb22463c8ece58dbb9ebd85e20cb7815f5e8ea9af63008"

// Manual starts retain the consumed-count checkpoint representation.
const counterInterpreter = "656831079e83613789ea5d0c038863d6f82474713751784cc8d6223efad10ca5"

// Configurable position numbering and first-seen checks add new recipe steps.
const positionInterpreter = "bf67af2b0a106889eec8d581c689fd5938e8378987040c8d088d1a9919dbd3b5"

// Directional allocation is opt-in. Prior recipes retain their range layout.
const allocationInterpreter = "4ae8c40832060818840474cc53e919129b5323a3a650bfe41923bd6cec84062e"

// Mark and propagate are opt-in steps on complete transaction streams.
const colourInterpreter = "5a7ee0c4e39fc7f011aee7d0a07f491b979214fe778318394898872dccfc1698"

// Explicit height gates and counters leave earlier recipes unchanged.
const rangeInterpreter = "6ece13c07827f34bd5e4daf5fee847a6e0b5768545919030052f2c6eb6c07306"

// New codecs, keyed tallies and transaction readers require explicit steps.
const operationInterpreter = "4e9b92c2ae0575a19219e0d2e89b5c8c1a5b7709a47bf2ab1b64a2194d74b64a"

// Opcode sets apply only to explicit new steps and preserve original instruction rows.
const opcodeSetInterpreter = "9520251230b82ba469431da32d7ceb9817846b9d900164fc50f80b57305fc00d"

// Reuse an unfiltered script vector within a block. Row semantics are unchanged.
const sharedScriptInterpreter = "007e6d000e78065585fe98e16cd068fd4249651cc550be6be26c4f38b49a00cc"

// The instruction step projects one field from already filtered script rows.
// Existing recipes keep the same direct projections and byte spans.
const instructionFieldInterpreter = "898d835d8e914efc94c7738dd1b1c2e6022fbef926494c2f39dc58e046828535"

// Opcode comparisons and push-length projections are opt-in. Existing
// instruction rows keep their JSON representation and original coordinates.
const instructionInterpreter = "2c588612a40f48aa85d298634c51af85e596151d3594da31a82af6f3f939ecf6"

// Original byte and offset projections have new ingredient IDs. Existing
// recipes keep their values and source coordinates.
const sourceSpanInterpreter = "7cee75f1b8f5deaf5da06d30cbc37d60f9e21eb9ef77194845d12a9b7402d2c2"

// Compared with the parser release, only optional test progress frames and
// line endings changed. The internal track operation produces the same rows.
const progressInterpreter = "5e2db5200841684b3f84213174d9c245f403a05e6de5f6dbfeee57349a26c91b"

// Parsing, record predicates and concatenated tags require explicit new instructions.
const parseInterpreter = "1573accf1d8735bd372ee8a7c5981c98c802f6dfc5809b0af5e77e1f2ff4d5a9"

const ledgerInterpreter = "16fbaac956a451f5a3d4eca559519420bcbe8edb8d2cce092fa71b1244df8dd1"

// Structure readers only consume explicit new instructions. Existing projections are unchanged.
const structureInterpreter = "11b6d489f508dafe77d61f7ebc98f54da951bb798f820ebdb1e14fd5e25aef2b"

// Whole field groups and byte slices leave the existing decoded_block projection intact.
const bottleInterpreter = "4bf8f2352846f6f1137097a52cf9b74701ca03ce533f5d6342f832754f6a4a33"

// Decoded blocks and signed totals extend the previous Alchemy instruction set.
const extendedAlchemyInterpreter = "15694c538c846a30f351d32f97818e9013c00e056e5e3614dd6ce7e67db492e1"

// Alchemy introduces new instructions without changing earlier recipe results.
const alchemyInterpreter = "7428d532132fa2c4d94a1a0de2e493d9bbbfc7060bdb30f675e09ecd09839082"

// The block_fields command is additive. Existing instructions, and the
// serialized format selected by each older revision, are unchanged.
const blockFieldsInterpreter = "67c5dc9a55d51e013843b9d272ad4d4f22cff15208e0e2578c949a561f20b4ad"

// Old revisions
// retain their serialized inventory and omit the new witness-item coordinate.
const priorTableInterpreter = "4f49c2798dc0d182349cd1cea1b5931e8f30f85992083e43d49b3679f9e7f122"
const sparseTableInterpreter = "fa88484d1f4cd22eb30a92fc62edb3b398efaec8e116ce3a81c3d07922e20e9c"

func bTrackRevision(e bTrackEntry) string { e.Revision = ""; return indexDigest(e) }
func bTrackDefinitions(root string) string {
	return filepath.Join(root, "recipe-workbench", "track-definitions-v1")
}
func bTrackDefinitionDir(root, id string) string {
	return filepath.Join(bTrackDefinitions(root), recipeStoreHash([]byte(id)))
}

func readableBTrackID(id string) bool {
	// An earlier release allowed users to save this now-reserved ID.
	// Its authenticated revisions and rows remain available for reading.
	return validBTrackID(id) || id == blockHeightIndex
}

func readBTrackFile(root, id, revision string) (bTrackEntry, error) {
	var e bTrackEntry
	if !readableBTrackID(id) || revision != "" && !recipeStoreHashValid(revision) {
		return e, fmt.Errorf("invalid Workbench recipe identity")
	}
	name := "head"
	if revision != "" {
		name = revision
	}
	path := filepath.Join(bTrackDefinitionDir(root, id), name+".json")
	raw, err := recipeStoreReadBounded(path, 256<<10)
	if err != nil {
		return e, err
	}
	if err = json.Unmarshal(raw, &e); err != nil {
		return e, err
	}
	if e.ID != id {
		return e, fmt.Errorf("saved Workbench recipe integrity check failed")
	}
	return verifyBTrackFile(root, e, revision)
}

func verifyBTrackFile(root string, e bTrackEntry, revision string) (bTrackEntry, error) {
	if !recipeStoreHashValid(e.SemanticHash) || e.Revision != bTrackRevision(e) || revision != "" && e.Revision != revision {
		return e, fmt.Errorf("saved Workbench recipe integrity check failed")
	}
	if revision == "" {
		revisionEntry, err := readBTrackFile(root, e.ID, e.Revision)
		if err != nil {
			return e, fmt.Errorf("saved Workbench head has an unavailable revision: %v", err)
		}
		return revisionEntry, nil
	}
	return e, nil
}

func (a *app) resolveBTrack(ctx context.Context, id, revision, semantic string) (resolvedSavedRecipe, error) {
	var v resolvedSavedRecipe
	if err := ctx.Err(); err != nil {
		return v, err
	}
	e, err := readBTrackFile(a.dataDir, id, revision)
	if err != nil {
		return v, err
	}
	if !e.canRun() || semantic != "" && e.SemanticHash != semantic {
		return v, fmt.Errorf("recipe cannot run in this selected-block scope or its revision differs")
	}
	v = resolvedSavedRecipe{ID: id, Revision: e.Revision, SemanticHash: e.SemanticHash, Source: bTrackSource, History: "sparse", Execution: "independent_finite_and_live"}
	if e.State != nil {
		v.Origin, v.History, v.Execution = e.State.Origin, "ordered", "ordered_finite_and_live"
	}
	return v, nil
}

func (a *app) bTrackCall(ctx context.Context, path string, q any, reply any) error {
	return a.bTrackCallWithTree(ctx, path, q, reply, nil)
}
func (a *app) bTrackCallWithTree(ctx context.Context, path string, q any, reply any, tree *ordinalTree) error {
	if a.bTrackEngine == nil {
		return fmt.Errorf("Workbench interpreter is unavailable")
	}
	raw, err := json.Marshal(q)
	if err != nil {
		return err
	}
	frame, err := a.bTrackEngine.callWithTree(ctx, "INTERNAL", "/internal/track/"+path, raw, tree)
	if err != nil {
		return err
	}
	if frame.Status != 200 {
		var problem struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(frame.Body, &problem)
		return fmt.Errorf("Workbench: %s", problem.Error)
	}
	if len(frame.Body) > bTrackResultMaxBytes {
		return fmt.Errorf("Workbench result exceeds per-block result budget")
	}
	return json.Unmarshal(frame.Body, reply)
}

func (a *app) saveBTrack(ctx context.Context, e bTrackEntry, previous string) (bTrackEntry, error) {
	if !validBTrackID(e.ID) || !indexPresentationText(e.Title, 128) || len(e.Recipe) == 0 || len(e.Recipe) > 64<<10 || previous != "" && !recipeStoreHashValid(previous) {
		return e, fmt.Errorf("invalid recipe ID, title, text or previous revision")
	}
	var plan struct {
		Version  string
		Lines    [][]string
		Kind     string
		Schema   map[string]string
		Runnable bool
		State    *bTrackStateSpec
	}
	request := map[string]string{"recipe": e.Recipe}
	if src := bCollectionSourceOf(e.Recipe); src != nil {
		producer, err := a.bCollectionProducer(e.ID, src)
		if err != nil {
			return e, err
		}
		request["producer"] = producer.Recipe
	}
	// The two fixed setup recipes have a known Workbench contract. Keep
	// arbitrary recipe text on the normal interpreter path.
	if e.Recipe == baseRecipeText(false) || e.Recipe == baseRecipeText(true) {
		plan.Version, plan.Kind, plan.Runnable = "gateway-b/1", "alchemy", true
		for _, line := range strings.Split(e.Recipe, "\n") {
			plan.Lines = append(plan.Lines, strings.Fields(line))
		}
		plan.Schema = map[string]string{"bottle": "text", "value": "scalar", "group": "text", "height": "uint", "block_hash": "hash256", "tx_index": "uint?", "txid": "hash256?", "input_index": "uint?", "output_index": "uint?", "item_index": "uint?", "token_index": "uint?", "from_height": "uint"}
		if e.Recipe == baseRecipeText(false) {
			plan.Schema["occurrence_index"] = "uint?"
		}
	} else if err := a.bTrackCall(ctx, "plan", request, &plan); err != nil {
		return e, err
	}
	e.Schema, e.Kind, e.Runnable, e.State = plan.Schema, plan.Kind, plan.Runnable, plan.State
	e.Interpreter = bTrackInterpreter()
	if e.Interpreter == "" {
		return e, fmt.Errorf("could not identify the Workbench interpreter")
	}
	e.SemanticHash = indexDigest(struct {
		Contract string
		Version  string
		Lines    [][]string
		Kind     string
		Schema   map[string]string
	}{"gateway-workbench-track-v1/" + e.Interpreter, plan.Version, plan.Lines, plan.Kind, plan.Schema})
	e.Revision = bTrackRevision(e)
	recipeRegistryMu.Lock()
	defer recipeRegistryMu.Unlock()
	dir := bTrackDefinitionDir(a.dataDir, e.ID)
	current, err := readBTrackFile(a.dataDir, e.ID, "")
	if err == nil && current.Revision == e.Revision {
		return current, nil
	}
	if err == nil && previous != current.Revision || errors.Is(err, os.ErrNotExist) && previous != "" {
		return e, fmt.Errorf("saved recipe changed; reopen the current revision")
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return e, err
	}
	if err = updateapply.CheckPath(dir); err != nil {
		return e, err
	}
	dirs, err := os.ReadDir(bTrackDefinitions(a.dataDir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return e, err
	}
	if current.ID == "" && len(dirs) >= recipeRegistryMaxEntries {
		return e, fmt.Errorf("recipe definition limit reached")
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return e, err
	}
	for _, name := range []string{e.Revision, "head"} {
		path := filepath.Join(dir, name+".json")
		if err = updateapply.CheckPath(path); err != nil {
			return e, err
		}
		if err = atomicWriteJSON(path, e); err != nil {
			return e, err
		}
	}
	return e, nil
}

func (a *app) bTrackHeads(ctx context.Context) ([]bTrackEntry, error) {
	out := []bTrackEntry{}
	dir := bTrackDefinitions(a.dataDir)
	if err := updateapply.CheckPath(dir); err != nil {
		return nil, err
	}
	dirs, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !d.IsDir() || !recipeStoreHashValid(d.Name()) {
			continue
		}
		raw, err := recipeStoreReadBounded(filepath.Join(dir, d.Name(), "head.json"), 256<<10)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var head bTrackEntry
		if err = json.Unmarshal(raw, &head); err != nil {
			return nil, err
		}
		if !readableBTrackID(head.ID) || recipeStoreHash([]byte(head.ID)) != d.Name() {
			return nil, fmt.Errorf("recipe head identity mismatch")
		}
		e, err := verifyBTrackFile(a.dataDir, head, "")
		if err != nil {
			return nil, err
		}
		e.Runnable = e.canRun()
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (a *app) listBTracks(ctx context.Context) ([]bTrackListing, error) {
	heads, err := a.bTrackHeads(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]bTrackListing, 0, len(heads))
	for _, e := range heads {
		list := bTrackListing{bTrackEntry: e, Coverage: []bTrackRange{}}
		// The authenticated recipe lives in the profile. Its result packs may
		// be on a disconnected drive, so report coverage separately.
		store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
		if err == nil {
			var anchors []recipeCoverageAnchor
			anchors, err = store.Coverage(ctx, 0, 2147483647, 4097)
			if err == nil && len(anchors) > 0 {
				if len(anchors) > 4096 {
					list.Truncated = true
					anchors = anchors[:4096]
				}
				list.Coverage, err = a.bTrackSelectedRanges(ctx, anchors)
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			list.CoverageError = err.Error()
		}
		out = append(out, list)
	}
	return out, nil
}

func (a *app) handleBTracks(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		if id := r.URL.Query().Get("id"); id != "" {
			e, err := readBTrackFile(a.dataDir, id, r.URL.Query().Get("revision"))
			if err != nil {
				jsonError(w, 404, err)
				return
			}
			e.Runnable = e.canRun()
			writeJSON(w, map[string]any{"entry": e})
			return
		}
		list, err := a.listBTracks(r.Context())
		if err != nil {
			jsonError(w, 409, err)
			return
		}
		writeJSON(w, map[string]any{"recipes": list})
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	var q struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Recipe   string `json:"recipe"`
		Previous string `json:"previous_revision,omitempty"`
	}
	if !boundedIndexRequestBody(w, r, &q, 128<<10) {
		return
	}
	e, err := a.saveBTrack(r.Context(), bTrackEntry{ID: q.ID, Title: q.Title, Recipe: q.Recipe}, q.Previous)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, map[string]any{"entry": e})
}

func (a *app) bTrackHeader(height int64) (string, error) {
	target, err := a.blockHashTarget(height)
	return target.HashDisplay, err
}

func (a *app) bTrackSelectedRanges(ctx context.Context, anchors []recipeCoverageAnchor) ([]bTrackRange, error) {
	ranges := []bTrackRange{}
	if err := a.lockSelectedHeaders051(); err != nil {
		return ranges, err
	}
	defer a.headerChainMu.RUnlock()
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return ranges, err
	}
	defer v.close()
	for _, anchor := range anchors {
		if err = ctx.Err(); err != nil {
			return ranges, err
		}
		if anchor.Height < 0 || anchor.Height > 2147483647 {
			return ranges, fmt.Errorf("invalid saved block height")
		}
		if anchor.Height >= v.count {
			break
		}
		target, err := v.at(anchor.Height)
		if err != nil {
			return ranges, err
		}
		if target.HashDisplay != anchor.BlockHash {
			continue
		}
		n := len(ranges)
		if n > 0 && ranges[n-1].End+1 == anchor.Height {
			ranges[n-1].End = anchor.Height
		} else {
			ranges = append(ranges, bTrackRange{anchor.Height, anchor.Height})
		}
	}
	return ranges, nil
}
