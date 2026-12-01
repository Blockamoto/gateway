package main

// Installed-build help is a read-only reference. Tutorial recipes are compiled
// here, but are never evaluated against a user's profile by this endpoint.
import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"sync"
)

const recipeHelpMaxBytes = 2 << 20

type recipeHelpTutorial struct {
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Recipe        json.RawMessage `json:"recipe"`
	SemanticHash  string          `json:"semantic_hash"`
	Prerequisites []string        `json:"prerequisites"`
	Steps         []string        `json:"steps"`
	Expected      []string        `json:"expected"`
	Limitations   []string        `json:"limitations"`
	Verification  string          `json:"verification"`
}

type recipeHelpReference struct {
	Version            int                       `json:"version"`
	ApplicationVersion string                    `json:"application_version"`
	StandardVersion    int                       `json:"standard_version"`
	SourceSHA256       string                    `json:"source_sha256"`
	ReferenceSHA256    string                    `json:"reference_sha256"`
	Catalogue          recipeCapabilityCatalogue `json:"catalogue"`
	Syntax             map[string]any            `json:"syntax"`
	Limits             map[string]any            `json:"limits"`
	Metadata           map[string]any            `json:"metadata"`
	Tutorials          []recipeHelpTutorial      `json:"tutorials"`
	Coverage           map[string]any            `json:"coverage"`
}

const recipeHelpTransactions = `{"gateway":{"recipe":{"version":1,"id":"learn-transactions","name":"Learn: transaction IDs","source":"bitcoin.transaction","origin":0,"history":"sparse","dependencies":[],"tables":[{"name":"transactions","key":"txid"}],"steps":[{"op":"write","table":"transactions","row":{"txid":{"field":["txid"]},"height":{"field":["height"]}}}]}}}`
const recipeHelpInscriptions = `{"gateway":{"recipe":{"version":1,"id":"learn-text-reveals","name":"Learn: text inscription reveals","source":"bitcoin.reveal","origin":792435,"history":"sparse","dependencies":[],"tables":[{"name":"reveals","key":"ref"}],"steps":[{"op":"require","test":{"call":"eq","args":[{"field":["content_type"]},{"literal":"text/plain"}]}},{"op":"write","table":"reveals","row":{"ref":{"field":["ref"]},"height":{"field":["height"]},"content_type":{"field":["content_type"]}}}]}}}`

func recipeHelpSyntax() map[string]any {
	s := recipeAIContextSyntax()
	for name, value := range map[string]any{"metadata_request": recipeMetadataRequest{}, "metadata_response": recipeMetadataView{}, "metadata_inspection": recipeMetadataInspectView{}, "metadata_node": recipeMetadataInspectNode{}, "metadata_summary": recipeMetadataInspectSummary{}, "metadata_child": recipeMetadataInspectChild{}} {
		s[name] = recipeAIStructFields(reflect.TypeOf(value))
	}
	fields := func(pairs ...string) []map[string]string {
		out := []map[string]string{}
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, map[string]string{"name": pairs[i], "type": pairs[i+1]})
		}
		return out
	}
	s["ordered_instruction"] = fields("op", "text", "name", "text", "table", "text", "expr", "ordered expression", "key", "ordered expression", "body", "instruction array", "else", "instruction array", "kind", "text: list, bytes or groups", "as", "text")
	s["typed_value"] = fields("kind", "text", "text", "text", "uint", "canonical uint64 decimal string", "bool", "boolean", "bytes", "base64 text", "object", "member name to typed value map", "ranges", "interval array", "list", "typed value array")
	s["range"] = fields("start", "canonical uint64 decimal string, inclusive", "end", "canonical uint64 decimal string, exclusive")
	return s
}

func buildRecipeHelpReference() (recipeHelpReference, error) {
	out := recipeHelpReference{Version: 1, ApplicationVersion: appVersion, StandardVersion: 1, Catalogue: recipeCatalogue(), Syntax: recipeHelpSyntax(), Limits: recipeAIContextLimits()}
	var err error
	out.SourceSHA256, err = recipeAISourceSHA256()
	if err != nil {
		return out, err
	}
	out.Metadata = map[string]any{
		"actions":    []string{"encode", "decode", "inspect", "inspect_value"},
		"types":      []string{"unsigned", "negative", "bytes", "text", "array", "map", "tag", "bool", "null", "undefined", "float", "simple"},
		"path_forms": []string{"text map key", "nonnegative array index", "{entry:N,part:key}", "{entry:N,part:value}", "{tag:true}"},
		"limits":     map[string]int{"bytes": recipeCBORMaxBytes, "nodes": recipeCBORMaxNodes, "depth": recipeCBORMaxDepth, "number_digits": recipeMetadataMaxNumberDigits, "path_segments": recipeMetadataInspectMaxPath, "page_default": recipeMetadataInspectDefault, "page_max": recipeMetadataInspectMaxPage, "raw_preview_bytes": recipeMetadataInspectRawBytes, "text_preview_codepoints": recipeMetadataInspectTextRunes},
		"namespace":  "gateway.recipe",
		"note":       "CBOR transports the same document tree. Inspection is not executable validation, saving or inscription publication.",
	}
	commonSteps := []string{"Read the prerequisites and expected result before changing a draft.", "Download the complete tutorial JSON, then use File → Import JSON. Keep or cancel replacement if the current draft is unsaved.", "Open JSON and find gateway.recipe. Compare its source, history, tables and steps with the explanation.", "Choose Validate draft. A validation success checks the current parser/compiler; it creates no data.", "If you want to keep this definition, choose Save draft. A saved definition is not a running index.", "Stop here for this learning exercise. Tracks → New index → Use saved recipe and a separately reviewed run are later actions, not part of this tutorial."}
	specifications := []struct {
		tutorial recipeHelpTutorial
		raw      []byte
	}{
		{recipeHelpTutorial{ID: "tutorial-bitcoin", Title: "Your first index: transaction IDs", Prerequisites: []string{"No blockchain data is needed to import, inspect, validate or save this example.", "Actual results would require complete verified source blocks in the separately reviewed range."}, Expected: []string{"For each transaction event, the transactions table contains a row keyed by txid with that transaction's block height.", "The bounded unit fixture supplies txid demo-tx at height 7 and checks exactly that row. No live-chain result is asserted."}, Limitations: []string{"This lists creation events. It does not calculate balances, spending history, current ownership or sat movement.", "Sparse coverage may contain gaps. The origin is a lower bound, not a request to acquire all history."}, Verification: "Current local parser/compiler plus a synthetic transaction-event interpreter test."}, []byte(recipeHelpTransactions)},
		{recipeHelpTutorial{ID: "tutorial-output-values", Title: "Bitcoin outputs: values and stable keys", Prerequisites: []string{"Import and validation need no block acquisition.", "To execute later, choose complete verified Bitcoin source blocks and an explicitly reviewed bounded range."}, Expected: []string{"Only output events emit rows. Each outputs row uses an output reference and includes the output value from its source event.", "Typed recipe literals use uint decimal strings; emitted sparse rows use exact JSON numeric tokens. Preserve their integer precision."}, Limitations: []string{"An output's value is not proof it remains unspent.", "The example is taken from the installed output-values recipe; editing event fields or output keys can change its meaning."}, Verification: "Current parser/compiler; bounded bundled genesis-block evaluation checked in the help tutorial tests."}, nil},
		{recipeHelpTutorial{ID: "tutorial-inscriptions", Title: "Inscription reveals: keep a content-type match", Prerequisites: []string{"Import and validation require no index execution.", "Actual evaluation needs verified complete reveal inventory from the selected blocks. A header alone cannot supply inscription content."}, Expected: []string{"A reveal with content_type exactly text/plain produces one reveals row containing ref, height and content_type.", "A reveal with another content type is filtered out. The test fixture checks both a matching extracted inscription and a nonmatching event."}, Limitations: []string{"Equality is exact: text/plain;charset=utf-8 does not match text/plain.", "A reveal coordinate is not the conventional inscription ID, inscription number or proof of current ownership.", "This example does not retain bodies, decode metadata or track sats."}, Verification: "Current parser/compiler and a bounded synthetic witness-envelope extraction/interpreter test."}, []byte(recipeHelpInscriptions)},
		{recipeHelpTutorial{ID: "tutorial-sats", Title: "Sat tracking: read the real FIFO state recipe", Prerequisites: []string{"Use this as an advanced reading and validation exercise first.", "Actual FIFO state requires a continuous verified prefix from genesis, or an admitted matching saved prefix. A recent start block cannot replace the missing prefix."}, Expected: []string{"The outputs/outpoint table keeps the live output state described by this FIFO contract.", "The history/output table retains the optional historical output ranges. Removing history changes retained evidence, not the prerequisite for continuous state.", "The bounded automated fixture applies the bundled genesis and block-one fixtures offline, then checks its prefix and physical result against the native contract; this preview does not run it on Bitcoin history."}, Limitations: []string{"No live sat result is produced by opening Help or validating this recipe.", "Sat movement follows the installed FIFO contract. Inscription reveal detection, saved identities, history retention and present ownership are separate evidence questions.", "Do not change origin from zero or invent checkpoint authority. This contract has fixed table shapes and allowed sinks."}, Verification: "Exact supported installed Sat ranges program, parser/compiler verification and two bundled-block private-generation/native parity test."}, builtinSatRangesJSON},
	}
	specifications[1].raw, err = recipeAIExampleSources.ReadFile("recipes/builtins/output-values.json")
	if err != nil {
		return out, err
	}
	for _, item := range specifications {
		d, err := parseRecipe(item.raw)
		if err != nil {
			return out, fmt.Errorf("help tutorial %s: %w", item.tutorial.ID, err)
		}
		d.ID = item.tutorial.ID
		d.Name = item.tutorial.Title
		d.Flow = nil
		p, err := compileRecipe(d)
		if err != nil {
			return out, fmt.Errorf("help tutorial %s: %w", item.tutorial.ID, err)
		}
		raw, err := recipeMarshalDocument(d)
		if err != nil {
			return out, err
		}
		item.tutorial.Recipe = raw
		item.tutorial.SemanticHash = p.semanticHash()
		item.tutorial.Steps = append([]string{}, commonSteps...)
		out.Tutorials = append(out.Tutorials, item.tutorial)
	}
	functions, fields, storage, profiles := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, f := range out.Catalogue.Functions {
		functions[f.Name] = true
	}
	sourceFieldBindings := 0
	for _, s := range out.Catalogue.Sources {
		for _, f := range s.Functions {
			functions[f.Name] = true
		}
		for _, f := range s.Fields {
			fields[fmt.Sprint(f.Path)] = true
			sourceFieldBindings++
		}
		for _, c := range s.StateContracts {
			storage[c] = true
		}
		for _, c := range s.StateSources {
			if c.Profile != "" {
				profiles[c.Profile] = true
			}
			for _, f := range c.Fields {
				fields[fmt.Sprint(f.Path)] = true
				sourceFieldBindings++
			}
			for _, f := range c.Functions {
				functions[f.Name] = true
			}
		}
	}
	keys := func(m map[string]bool) []string {
		list := []string{}
		for k := range m {
			list = append(list, k)
		}
		sort.Strings(list)
		return list
	}
	out.Coverage = map[string]any{"sources": len(out.Catalogue.Sources), "unique_functions": len(functions), "unique_source_field_paths": len(fields), "source_and_contract_field_bindings": sourceFieldBindings, "storage_contracts": keys(storage), "source_profiles": keys(profiles), "syntax_groups": len(out.Syntax), "tutorials": len(out.Tutorials), "policy": "Catalogue and structural signatures come from this installed implementation. Narrative explanations are maintained separately; an absent explanation must be shown as undocumented, never inferred as support."}
	raw, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	digest := sha256.Sum256(raw)
	out.ReferenceSHA256 = hex.EncodeToString(digest[:])
	return out, nil
}

var recipeHelpCache struct {
	once sync.Once
	data []byte
	err  error
}

func recipeHelpJSON() ([]byte, error) {
	recipeHelpCache.once.Do(func() {
		v, err := buildRecipeHelpReference()
		if err == nil {
			recipeHelpCache.data, err = json.Marshal(v)
		}
		if err == nil && len(recipeHelpCache.data) > recipeHelpMaxBytes {
			err = fmt.Errorf("help reference exceeds its bounded size")
		}
		recipeHelpCache.err = err
	})
	return recipeHelpCache.data, recipeHelpCache.err
}
func (a *app) handleRecipeHelpReference(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("recipe help is restricted to the local management interface"))
		return
	}
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("recipe help accepts no query or user data"))
		return
	}
	data, err := recipeHelpJSON()
	if err != nil {
		jsonError(w, http.StatusServiceUnavailable, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}
