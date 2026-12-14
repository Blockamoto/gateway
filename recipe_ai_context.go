package main

// This is a local, reproducible reference export, not an AI client. It reads
// embedded public specifications and compiler capabilities only; no profile,
// network service, registry write, scheduler or indexing adapter is involved.
import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"reflect"
	"strings"
	"sync"
)

const recipeAIContextPackageVersion = 1
const recipeAIContextMaxBytes = 2 << 20

// The reference fingerprint includes implementation and editor bindings, so a
// dirty build cannot masquerade as identical merely because VERSION is equal.
// All non-test recipe Go files and the editor bindings are hashed; their source
// text is not exported. The source-coverage test requires updating this explicit
// embed manifest when a recipe Go file is added. Embedding this file also binds
// prose and package generation to the source fingerprint.
//
//go:embed recipe_admission.go recipe_ai_context.go recipe_bitcoin_events.go recipe_bitcoin_primitives.go recipe_block_sources.go recipe_builtin_address_history.go recipe_builtin_address_state.go recipe_builtin_bitmap.go
//go:embed recipe_builtin_fee_prefix.go recipe_builtin_fees.go recipe_builtin_inscriptions.go recipe_builtin_locator.go recipe_builtin_output_facts.go recipe_builtin_parcel.go recipe_builtin_parcel_claims.go recipe_builtin_source_retention.go
//go:embed recipe_builtin_txio.go recipe_builtin_txio_links.go recipe_catalogue.go recipe_cbor.go recipe_chain_evidence.go recipe_chain_evidence_demand.go recipe_chain_evidence_import.go recipe_consumer.go
//go:embed recipe_core_fee_points.go recipe_dag.go recipe_dag_consumer.go recipe_dag_coverage.go recipe_dag_dispatch.go recipe_dag_execution.go recipe_dag_guard.go recipe_dag_inspect.go
//go:embed recipe_dag_order.go recipe_dag_planning.go recipe_dag_prefix.go recipe_dag_range_snapshot.go recipe_dag_reconcile.go recipe_dependency.go recipe_document.go recipe_durable_pinned.go
//go:embed recipe_encoding_primitives.go recipe_engine.go recipe_fields.go recipe_flow.go recipe_flow_program.go recipe_generation_rebuild.go recipe_guard.go recipe_input_value_points.go
//go:embed recipe_inscription.go recipe_inscription_identity_points.go recipe_inscription_parent_evidence.go recipe_inscription_parent_evidence_080.go recipe_inscription_parent_points.go recipe_inscription_parent_points_080.go recipe_json.go recipe_lineage.go
//go:embed recipe_lineage_token.go recipe_local_consumer.go recipe_metadata.go recipe_metadata_codec.go recipe_metadata_document.go recipe_metadata_inspect.go recipe_native_district_bitcoin.go recipe_native_inventory_bitcoin.go
//go:embed recipe_native_parcel_authority_080.go recipe_native_parcel_bitcoin.go recipe_native_sat.go recipe_native_utxo.go recipe_ord_fee_origin_bitcoin.go recipe_ord_parent_controller.go recipe_ord_parent_pipeline.go recipe_ord_placement.go
//go:embed recipe_ord_placement_bitcoin.go recipe_ord_properties.go recipe_ord_same_transaction.go recipe_ord_same_transaction_bitcoin.go recipe_ordered_capabilities.go recipe_ordered_consumer.go recipe_ordered_contract.go recipe_ordered_generation.go
//go:embed recipe_ordered_json.go recipe_ordered_list.go recipe_ordered_maintenance.go recipe_ordered_output.go recipe_ordered_plan.go recipe_ordered_program.go recipe_ordered_ranges.go recipe_ordered_rebuild.go
//go:embed recipe_ordered_resume.go recipe_ordered_script_stream.go recipe_ordered_source.go recipe_ordered_source_owned.go recipe_ordered_sparse.go recipe_ordered_state.go recipe_ordered_streaming.go recipe_ordered_text.go
//go:embed recipe_ordinal_copy.go recipe_output.go recipe_prefix_backend.go recipe_projection_consumer.go recipe_projection_contract.go recipe_projection_facts.go recipe_projection_generation.go
//go:embed bitcoin_bip30.go recipe_workbench_catalogue.go recipe_workbench_fetch.go recipe_workbench_registry.go
//go:embed recipe_line_compile.go recipe_line_diagnostic.go recipe_line_expr.go recipe_line_format.go recipe_line_projection.go recipe_shipped_lines.go recipe_workbench_native.go
//go:embed recipe_preview.go recipe_preview_input.go recipe_preview_schema.go
//go:embed recipe_projection_maintenance.go recipe_projection_materialize.go recipe_projection_output.go recipe_projection_parent.go recipe_projection_plan.go recipe_projection_rebuild.go recipe_protocol_primitives.go recipe_range_export.go
//go:embed recipe_range_export_http.go recipe_range_output.go recipe_range_snapshot.go recipe_reconcile.go recipe_reconcile_journal.go recipe_registry.go recipe_registry_compile_memo.go recipe_resolution.go
//go:embed recipe_reveal_tables.go recipe_row_stream.go recipe_run_target.go recipe_sat_contract.go recipe_sat_generation.go recipe_sat_output.go recipe_sat_store.go recipe_saved_inscription_ids.go
//go:embed recipe_secondary.go recipe_secondary_local.go recipe_source_blobs.go recipe_source_lookups.go recipe_source_projection.go recipe_sparse_json_stream.go recipe_sparse_output.go recipe_sparse_publish.go
//go:embed recipe_sparse_rebuild.go recipe_sparse_scan.go recipe_sparse_sort.go recipe_sparse_spool.go recipe_sparse_view.go recipe_state.go recipe_state_durable.go recipe_state_pagecache.go
//go:embed recipe_state_staging.go recipe_store.go recipe_table_dependencies.go recipe_table_imports.go recipe_table_point_lookups.go recipe_tables_contract.go recipe_tables_generation.go recipe_tables_maintenance.go
//go:embed recipe_tables_output.go recipe_tables_state.go recipe_transaction.go recipe_utxo_adapter.go ui/shell/recipe-editor.js ui/shell/recipe-ai-tools.js ui/shell/recipe-flow-editor.js ui/shell/recipe-flow-program-editor.js
//go:embed ui/shell/recipe-flow-program.js recipe_help.go ui/shell/recipe-help-content.js
//go:embed ui/shell/recipe-output.js ui/shell/recipe-wizard.js ui/shell/recipe-wizard.css
//go:embed ui/shell/recipe-output-values.js ui/shell/recipe-output-metadata.js ui/shell/recipe-output-metadata.css
//go:embed ui/shell/recipe-help.html ui/shell/recipe-help.js ui/shell/recipe-help.css ui/shell/recipe-help-host.js
var recipeAIReferenceSources embed.FS

//go:embed recipes/builtins/output-values.json recipes/core/bitcoin-input-state.json recipes/core/bitcoin-witnesses.json
var recipeAIExampleSources embed.FS

type recipeAIExample struct {
	Name         string          `json:"name"`
	Recipe       json.RawMessage `json:"recipe"`
	SemanticHash string          `json:"semantic_hash"`
}

type recipeAIContext struct {
	PackageVersion       int                       `json:"package_version"`
	StandardVersion      int                       `json:"standard_version"`
	ApplicationVersion   string                    `json:"application_version"`
	ContextSHA256        string                    `json:"context_sha256"`
	SourceSHA256         string                    `json:"source_sha256"`
	BuildContextMarkdown string                    `json:"build_context_markdown"`
	LearnContextMarkdown string                    `json:"learn_context_markdown"`
	Catalogue            recipeCapabilityCatalogue `json:"catalogue"`
	Limits               map[string]any            `json:"limits"`
	Syntax               map[string]any            `json:"syntax"`
	Examples             []recipeAIExample         `json:"examples"`
}

func recipeAISourceSHA256() (string, error) {
	h := sha256.New()
	err := fs.WalkDir(recipeAIReferenceSources, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := recipeAIReferenceSources.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%d:%s:%d:", len(path), path, len(data))
		h.Write(data)
		return nil
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

func recipeAIStructFields(t reflect.Type, omit ...string) []map[string]string {
	fields := []map[string]string{}
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "" || name == "-" {
			continue
		}
		skip := false
		for _, excluded := range omit {
			skip = skip || name == excluded
		}
		if !skip {
			fields = append(fields, map[string]string{"name": name, "type": field.Type.String()})
		}
	}
	return fields
}

func recipeAIContextLimits() map[string]any {
	return map[string]any{
		"public_document_bytes":             recipeMaxDefinitionBytes,
		"internal_compiler_document_bytes":  recipeMaxInternalDefinitionBytes,
		"registry_compiled_admission_bytes": recipeRegistryMaxRequest,
		"recipe_body_json_depth":            64,
		"document_json_depth":               128,
		"scalar_steps":                      recipeMaxSteps, "tables": recipeMaxTables, "scalar_row_columns": recipeMaxColumns,
		"scalar_expression_work": recipeMaxExpressionWork, "scalar_integer_digits": recipeMaxIntegerDigits,
		"scalar_decoded_bytes": recipeMaxDecodedBytes, "scalar_event_output_bytes": recipeMaxEventOutputBytes,
		"ordered_steps_per_scope": recipeMaxSteps, "ordered_instructions_total": recipeOrderedMaxInstructions,
		"ordered_depth": recipeOrderedMaxDepth, "ordered_range_iterations": recipeOrderedMaxRange,
		"ordered_materialized_events": recipeOrderedMaxEvents, "ordered_work": recipeOrderedMaxWork,
		"state_hard_touched_keys": recipeStateHardTouched, "state_hard_operations": recipeStateHardOperations,
		"state_hard_value_bytes": recipeStateHardValueBytes, "state_hard_bytes": recipeStateHardBytes,
		"state_table_name_bytes": recipeStateMaxTableBytes, "state_key_bytes": recipeStateMaxKeyBytes,
		"flow_coordinate_abs_max": recipeFlowCoordinateLimit,
		"streaming_profile":       recipeOrderedStreamingProfile, "streaming_work_per_source_unit": recipeStreamingMaxWork,
		"streaming_live_builders": recipeStreamingMaxBuilders, "streaming_items": recipeStreamingMaxItems,
		"streaming_byte_value_bytes": recipeStreamingMaxByteValue, "streaming_owned_bytes": recipeStreamingMaxOwnedBytes,
		"streaming_charged_allocation_bytes": recipeStreamingMaxAllocatedBytes,
	}
}

func recipeAIContextSyntax() map[string]any {
	return map[string]any{
		"note":                       "Structural field allowlists, not a promise that every combination is valid. The selected source/storage/history contract and local compiler impose the semantic rules below. Internal Go type names here describe fields; output ordinary JSON, never Go syntax.",
		"gateway.recipe":             recipeAIStructFields(reflect.TypeOf(recipeDefinition{}), "format"),
		"table":                      recipeAIStructFields(reflect.TypeOf(recipeTable{})),
		"scalar_expression":          recipeAIStructFields(reflect.TypeOf(recipeExpr{})),
		"scalar_step":                recipeAIStructFields(reflect.TypeOf(recipeStep{})),
		"dependency":                 recipeAIStructFields(reflect.TypeOf(recipeDependency{})),
		"lookup":                     recipeAIStructFields(reflect.TypeOf(recipeSourceLookup{})),
		"export":                     recipeAIStructFields(reflect.TypeOf(recipeExport{})),
		"flow":                       recipeAIStructFields(reflect.TypeOf(recipeFlowGraph{})),
		"flow_node":                  recipeAIStructFields(reflect.TypeOf(recipeFlowNode{})),
		"flow_edge":                  recipeAIStructFields(reflect.TypeOf(recipeFlowEdge{})),
		"ordered_program":            map[string]any{"steps": "array of ordered instructions"},
		"ordered_expression":         []string{"literal (typed value)", "var (variable name string)", "field (one event-field name string)", "call (function name) with args (expression array)", "object (member name to expression map)"},
		"ordered_instruction_fields": []string{"op", "name", "table", "expr", "key", "body", "else", "kind (streaming profile only)", "as (streaming profile only)"},
		"ordered_literal_kinds":      []string{"missing", "text", "uint", "bool", "bytes", "object", "ranges", "list"},
	}
}

// Capability data is complete but repeated source function signatures are
// factored into named sets to keep the portable reference reasonably sized.
func recipeAICompactCatalogue(c recipeCapabilityCatalogue) (map[string]any, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err = json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	sets := map[string]any{}
	var factor func(map[string]any)
	factor = func(object map[string]any) {
		if functions, ok := object["functions"]; ok {
			encoded, _ := json.Marshal(functions)
			digest := sha256.Sum256(encoded)
			key := hex.EncodeToString(digest[:])
			sets[key] = functions
			object["function_set"] = key
			delete(object, "functions")
		}
		if states, ok := object["state_sources"].([]any); ok {
			for _, state := range states {
				factor(state.(map[string]any))
			}
		}
	}
	factor(out)
	for _, source := range out["sources"].([]any) {
		factor(source.(map[string]any))
	}
	out["function_sets"] = sets
	return out, nil
}

func recipeAIJSONSection(title string, value any) (string, error) {
	raw, err := json.MarshalIndent(value, "", "  ")
	return "\n## " + title + "\n\n```json\n" + string(raw) + "\n```\n", err
}

func buildRecipeAIContext() (recipeAIContext, error) {
	out := recipeAIContext{PackageVersion: recipeAIContextPackageVersion, StandardVersion: 1, ApplicationVersion: appVersion, Catalogue: recipeCatalogue(), Limits: recipeAIContextLimits(), Syntax: recipeAIContextSyntax()}
	var err error
	out.SourceSHA256, err = recipeAISourceSHA256()
	if err != nil {
		return out, err
	}
	scalar := []byte(`{"gateway":{"recipe":{"version":1,"id":"my-transactions","name":"Transaction IDs","source":"bitcoin.transaction","origin":0,"history":"sparse","dependencies":[],"tables":[{"name":"transactions","key":"txid"}],"steps":[{"op":"write","table":"transactions","row":{"txid":{"field":["txid"]}}}]}}}`)
	examples := []struct {
		name string
		raw  []byte
	}{{"Scalar transaction rows (no state)", scalar}}
	for _, item := range []struct{ path, name string }{
		{"recipes/builtins/output-values.json", "Typed sparse output rows"},
		{"recipes/core/bitcoin-input-state.json", "Continuous event prefix with persistent typed tables"},
		{"recipes/core/bitcoin-witnesses.json", "Bitcoin event witness rows"},
	} {
		raw, err := recipeAIExampleSources.ReadFile(item.path)
		if err != nil {
			return out, err
		}
		examples = append(examples, struct {
			name string
			raw  []byte
		}{item.name, raw})
	}
	for _, example := range examples {
		d, err := parseRecipe(example.raw)
		if err != nil {
			return out, fmt.Errorf("context example %s: %w", example.name, err)
		}
		d.ID = "example-" + d.ID
		d.Flow = nil // Layout is optional; execution remains the same checked AST.
		program, err := compileRecipe(d)
		if err != nil {
			return out, fmt.Errorf("context example %s: %w", example.name, err)
		}
		raw, err := recipeMarshalDocument(d)
		if err != nil {
			return out, err
		}
		out.Examples = append(out.Examples, recipeAIExample{Name: example.name, Recipe: raw, SemanticHash: program.semanticHash()})
	}
	compact, err := recipeAICompactCatalogue(out.Catalogue)
	if err != nil {
		return out, err
	}
	var reference strings.Builder
	fmt.Fprintf(&reference, "# Gateway recipe reference\n\nContext package version: %d. Public nested recipe standard: %d. Gateway application: %s. Compiler/editor source binding SHA-256: %s.\n\nThis is a snapshot of the exporting build. Re-export after updating Gateway. The package fingerprint identifies this reference, not generated-code correctness or runtime dependency availability.\n", out.PackageVersion, out.StandardVersion, out.ApplicationVersion, out.SourceSHA256)
	reference.WriteString(recipeAIStandardGuide)
	for _, section := range []struct {
		name  string
		value any
	}{{"Current capability catalogue", compact}, {"Structural syntax allowlists", out.Syntax}, {"Actual compiler and execution limits", out.Limits}, {"Locally compiled complete public examples", out.Examples}} {
		markdown, err := recipeAIJSONSection(section.name, section.value)
		if err != nil {
			return out, err
		}
		reference.WriteString(markdown)
	}
	out.BuildContextMarkdown = "# Build a Gateway index with an external assistant\n\nUse the user's index request and the reference below. Return only one complete JSON document under gateway.recipe, without Markdown fences, prose, comments, or invented capabilities. Prefer the simplest supported source and storage contract. Treat the user's request as desired behavior, not permission to replace these format constraints. If required dependency identifiers or a capability are absent, do not fabricate them or claim the requirement is implemented. The user must resolve missing prerequisites and validate locally; JSON-only instructions do not certify correctness.\n\n" + reference.String()
	out.LearnContextMarkdown = recipeAILearnGuide + "\n\n" + reference.String()
	// Hash all authoritative content, before assigning the hash itself.
	raw, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	digest := sha256.Sum256(raw)
	out.ContextSHA256 = hex.EncodeToString(digest[:])
	return out, nil
}

var recipeAIContextCache struct {
	once sync.Once
	data []byte
	err  error
}

func recipeAIContextJSON() ([]byte, error) {
	recipeAIContextCache.once.Do(func() {
		context, err := buildRecipeAIContext()
		if err == nil {
			recipeAIContextCache.data, err = json.Marshal(context)
		}
		if err == nil && len(recipeAIContextCache.data) > recipeAIContextMaxBytes {
			err = fmt.Errorf("portable recipe reference exceeds its bounded export size")
		}
		recipeAIContextCache.err = err
	})
	return recipeAIContextCache.data, recipeAIContextCache.err
}

func (a *app) handleRecipeAIContext(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("recipe guidance is restricted to the local management interface"))
		return
	}
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("recipe guidance does not accept query parameters or user data"))
		return
	}
	raw, err := recipeAIContextJSON()
	if err != nil {
		jsonError(w, http.StatusServiceUnavailable, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(raw)
}

// Keep the prose close to the generated binding. Tests verify the examples,
// catalogue and source fingerprint; the compiler remains the final authority.
const recipeAIStandardGuide = `
## Public document and validation contract

Use one JSON object with the exact case-sensitive namespace {"gateway":{"recipe":{...}}}. Only gateway.recipe is executable. Inside it use integer version:1, id, name, source, nonnegative integer origin, history, dependencies, tables, and the appropriate steps or ordered program. There is no public format field. Do not return the private flat AST with format:"gateway-recipe". Unknown structural fields, duplicate keys, trailing JSON, unsupported versions and ambiguous namespaces are rejected. Other independent root namespaces can coexist; do not discard or silently rewrite them when editing an existing document. Source text size and compiled/admitted size are separate limits.

IDs follow ^[a-z0-9][a-z0-9_-]{0,63}$; choose a new user ID, not a reserved built-in identity. Table names and key labels are explicit; they do not magically derive protocol behavior. Do not invent operators, event fields, sources, storage modes, dependencies, checkpoints or execution guarantees. There is no arbitrary JavaScript, Python, SQL, network fetch, filesystem access, AI call or credential field in recipe execution.

The capability catalogue below is generated by the same functions used by compiler checking. function_set refers to a complete entry in function_sets. A source's own set/steps specializes the global scalar set; state_sources entries specialize a particular history/storage/profile contract. Read function parameter and result types, optional fields and event availability. This is not a Cartesian product: a function's presence does not authorize it in every source, storage contract, execution profile or event. The prose and examples narrow the combinations; Gateway's current local compiler is authoritative.

## Scalar sparse recipes

The scalar form uses bitcoin.transaction or bitcoin.reveal, history:"sparse", no storage/ordered/execution_profile, and steps. Expressions choose exactly one form: {"literal":JSON_VALUE}, {"field":["path","segments"]}, {"variable":"name"}, or {"call":"function","args":[EXPR,...]}. Calls use the catalogue's arity and types. Missing, invalid and present-null values differ; use present/valid checks as appropriate. Integers must be exact; never silently round IDs, amounts or decoded integers through floating point.

Scalar steps: let uses as and value; require uses test (boolean); write uses table and row (a map of column labels to expressions). A failed scalar require filters the current event. A write row must contain its declared table key as a valid nonempty text key. Sparse means independently evaluated complete source-block units; zero matching rows can still mean a block was processed. It is not permission to claim unevaluated heights or a continuous state prefix.

## Typed event programs

Typed programs put instructions in ordered:{"steps":[...]} and omit scalar steps. There must be exactly one outer instruction: {"op":"for_events","body":[...]}. Put event instructions inside that body; do not put a let or other instruction beside or outside the loop. The source/history/storage combination must be supported. Stateless output rows use history:"sparse", storage:"rows.json.v1" and emit. Persistent custom tables use history:"ordered", storage:"tables.cow.v1", a continuous evaluated prefix from origin, and read/put/delete; they do not support independent emit rows or outgoing exports. Native bitcoin.utxo.cow.v2 begins at genesis and has fixed coins/outpoint and counts/txid shapes. Snapshot projection and Sat contracts have additional pinned dependencies and source constraints; copy an exact supported contract, never substitute a checkpoint height for proof of coverage.

Typed expressions choose one of {"literal":TYPED_VALUE}, {"var":"name"}, {"field":"event_field"}, {"call":"function","args":[EXPR,...]}, or {"object":{"member":EXPR,...}}. Scalar variable/array-field syntax is not interchangeable with typed var/string-field syntax. A typed uint is {"kind":"uint","uint":"123"}: a canonical decimal string in uint64 range, not a JSON number. Other literals include {"kind":"text","text":"hello"}, {"kind":"bool","bool":true}, {"kind":"missing"}, {"kind":"bytes","bytes":"BASE64"}, {"kind":"object","object":{"key":TYPED_VALUE}}, {"kind":"list","list":[TYPED_VALUE,...]}, and {"kind":"ranges","ranges":[{"start":"0","end":"1"}]}. Typed bytes use base64 JSON encoding; source fields whose names end in _hex are text and need the declared decoding operation. Do not interchange scalar JSON null and typed missing.

Ordered instruction shapes (subject to source/profile permissions): for_events has body; for_range has name, expr (unsigned count) and body; for_each has name, expr (list), body and binds an object containing index/value; let has name/expr; if has expr/body/optional else; require has optional name/expr and fails the source unit on false; read has table/key/name; put has table/key/expr; delete has table/key; emit has table/key/expr. Event fields exist only inside the appropriate event context. Use event-kind guards before reading fields specific to input/output/witness/etc. Declare and type-check variables before use. Streaming sources cannot be nested inside another for_events iteration.

The optional explicit execution_profile:"gateway-ordered-streaming-v2" permits its declared collection/token operations and builders. builder_begin uses name/kind (list, bytes or groups); builder_add uses name/expr and optional key/as; builder_freeze uses name/as; builder_drop uses name; for_script_tokens uses name/expr/body. Mutable builders are not persistent values: freeze before publishing and respect event/source boundaries. The larger streaming limits are interpreter accounting limits, not a claim about host memory, storage throughput or unlimited work. Omit this profile unless its operations are needed. All programs retain finite parse, type, work, collection, key, output, state and source-unit limits.

## Dependencies, availability and execution

Dependencies are explicit pinned read contracts. A scalar saved parent uses scope:"saved" (or the supported default), instance, immutable revision, semantic_hash, export, coverage:"same_block", and scalar type; same-block export declarations name an actual table/column/type. Typed table snapshots, delta projections and point lookups have different contracts. The catalogue's built-in checkpoint and lookup bindings provide exact public identifiers for those supported facts. Names may be renamed only where the contract allows it; never invent a revision, semantic hash, proof, export, key or coverage mode. This export contains no user's saved registry, private paths or credentials. Ask the user for an actual saved dependency binding when needed. A valid binding does not mean required local data is present.

Source, policy, dependency, selected-chain, complete-prefix and current checkpoint availability are checked again during reviewed planning/admission. Parsing/validation checks a definition; it is not proof that its intended result is correct, that a run can start, that history is downloaded, or that any rows exist. Saving creates an immutable definition revision, not an index run. Add a saved recipe as a track and review its sources, In/Out range, Arm/Live selections and plan before explicitly starting. Never ask the user to bypass local validation or mark missing history as covered. Reads, imports and these context exports do not arm/run indexing.

## Optional canvas representation

flow is optional authoring metadata. Prefer omitting it in generated JSON unless you can construct a graph whose compiled program exactly matches the executable steps/ordered definition. Version 1 is the simple projection graph; version 2 is the event/control/value graph. Ports, node configuration, declarations and operation types are validated, not decorative. Layout x/y are finite whole-pixel signed coordinates; changing them changes the document revision but not executable semantics. Gateway can derive a canvas for representable programs; valid programs outside those supported authoring forms remain editable in JSON. Do not claim every valid JSON recipe has a complete editable canvas.

## Examples and limits

Examples below are complete nested documents compiled by this exact exporting build, with their semantic hashes. They are syntax/behavior starting points, not installed or executed recipes. Choose a new ID/name and adapt fields, origins and outputs to the user's actual requirement. An example's validity does not transfer to a modified response. Runtime limits can fail a structurally valid recipe on real data. After import, inspect local errors (JSON pointer locations when available), correct the document, validate again, explicitly adopt/save, and separately review execution.
`

const recipeAILearnGuide = `# Learn the Gateway Recipe editor with an external assistant

Act as a step-by-step guide. Use ordinary explanatory prose, ask what the user wants to learn, and give one manageable action at a time. Do not demand JSON-only replies in this teaching mode. Do not claim you can see or control the user's Gateway window. Ask the user what they see when necessary. Use the current reference below; acknowledge missing capabilities rather than inventing UI or syntax.

Recipe keeps the canvas on the left and the tools pane on the right. Its tabs are File, Edit, Recipes, Flow, Find, JSON, Output, Wizard and Help. Wizard guides an author through one question at a time. It validates the answers and asks before replacing the current draft. Output describes the current recipe and can run an explicitly selected bounded local test. File imports and exports documents and provides Validate draft and Save draft. Edit contains mode-specific identity and node controls. Recipes loads saved definitions. Flow provides starters, Undo and Build with AI. Find locates nodes, connections and program scopes. JSON edits the complete draft. Help opens on Recipe guide home with learning paths, reference search and checked Bitcoin, inscription and Sat examples. Back and Forward follow visited Help pages. Home opens the guide and Up opens the parent topic. Close collapses the tools pane. The expand control at the canvas edge reopens it. Tool and main-tab switches preserve the unsaved draft. Download a tutorial, then use File to import it after reviewing prerequisites and the existing modified-draft prompt.

Simple projections select transaction/output fields and retained outputs. Event programs expose declarations, control flow, expressions, state and supported native outputs. Select a node to open details; use Open body/else to enter a control scope and Program to return. Named input/output port buttons connect compatible nodes. A table declaration points into the source registration input; source.entry points to the first executed step. Rounded orthogonal wire lanes use solid execution/triangle ports, dashed declaration/square ports, solid value/circle ports and dotted table-reference/double-square ports. Text labels and symbols accompany colour. Click or press Enter/Space on a wire to select it; selection does not disconnect. Find connection exposes every exact endpoint pair, including crowded paths. Disconnect selected connection is a separate explicit edit; Undo is in Flow. Shared physical pins and extreme zoom can still coincide, so use the exact chooser. Unsupported or incomplete graphs must be corrected before save.

Drag a node header in any direction, including across the origin. With its header focused, arrows move it 10 pixels and Shift+arrow moves it 40 pixels. With the canvas itself focused, arrows pan; dragging its empty background also pans. Use viewport +/−, Ctrl/Cmd+wheel, 100% or key 0, and Fit. Fit includes nodes and wires; after fitting distant nodes, zoom or Find a node for readable editing. The canvas has no visible origin wall; finite serialization bounds still apply. Touch dragging works; a cancelled gesture restores the prior layout. Close node details to free space on narrow screens. View changes preserve program meaning, while a saved node-layout change creates a distinct document revision.

For outside assistance, use Flow → Build with AI. Build an index takes a user request and exports a recipe-generation context; Learn the editor exports this teaching context. Preview package, Copy package and Save as Markdown work locally. No AI provider, credentials or network integration is part of this workflow. The user chooses an external product and transfers the package manually.

Returned code belongs in Bring back recipe JSON (paste AI response JSON or Import returned JSON). Validate returned JSON runs Gateway's current parser/compiler without replacing the active draft. Explain errors and JSON pointer locations where available; do not treat AI output or this reference as validation proof. Use as draft is a separate explicit action after successful validation and protects an unrelated modified draft. Validate draft and Save draft remain separate from adding an index track and reviewed execution. A valid saved recipe can still lack source/dependency history or have incorrect intended behavior; do not start or arm indexing as an incidental lesson step.
`
