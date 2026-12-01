package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestRecipeHelpReference(t *testing.T) {
	h, err := buildRecipeHelpReference()
	if err != nil {
		t.Fatal(err)
	}
	if h.Version != 1 || h.StandardVersion != 1 || h.ApplicationVersion != appVersion || !validHash(h.SourceSHA256) || !validHash(h.ReferenceSHA256) {
		t.Fatal("reference identity")
	}
	if !reflect.DeepEqual(h.Catalogue, recipeCatalogue()) {
		t.Fatal("catalogue drift")
	}
	if len(h.Tutorials) != 4 {
		t.Fatal("tutorial set", len(h.Tutorials))
	}
	for _, tutorial := range h.Tutorials {
		t.Run(tutorial.ID, func(t *testing.T) {
			d, err := parseRecipe(tutorial.Recipe)
			if err != nil {
				t.Fatal(err)
			}
			p, err := compileRecipe(d)
			if err != nil || p.semanticHash() != tutorial.SemanticHash {
				t.Fatal("uncompilable tutorial", err)
			}
			if _, _, err := recipeRegistryCompile(tutorial.Recipe); err != nil {
				t.Fatal("registry cannot validate tutorial", err)
			}
			if d.Flow != nil || len(tutorial.Prerequisites) == 0 || len(tutorial.Steps) < 5 || len(tutorial.Expected) == 0 || len(tutorial.Limitations) == 0 {
				t.Fatal("incomplete tutorial")
			}
		})
	}
	raw, err := recipeHelpJSON()
	if err != nil || len(raw) > recipeHelpMaxBytes {
		t.Fatal("reference bounds", err)
	}
	t.Logf("Help reference %d bytes; coverage: %+v", len(raw), h.Coverage)
}

func TestRecipeHelpTutorialBehavior(t *testing.T) {
	h, err := buildRecipeHelpReference()
	if err != nil {
		t.Fatal(err)
	}
	for _, tutorial := range h.Tutorials {
		t.Run(tutorial.ID, func(t *testing.T) {
			d, err := parseRecipe(tutorial.Recipe)
			if err != nil {
				t.Fatal(err)
			}
			p, err := compileRecipe(d)
			if err != nil {
				t.Fatal(err)
			}
			switch tutorial.ID {
			case "tutorial-bitcoin":
				rows, err := p.evaluate(map[string]any{"txid": "demo-tx", "height": json.Number("7")})
				if err != nil {
					t.Fatal(err)
				}
				if len(rows["transactions"]) != 1 || rows["transactions"]["demo-tx"]["txid"] != "demo-tx" || rows["transactions"]["demo-tx"]["height"] != json.Number("7") {
					t.Fatal("unexpected transaction tutorial rows", rows)
				}
			case "tutorial-inscriptions":
				script := inscriptionTestScript([]byte{1}, []byte("text/plain"), nil, []byte("hello"))
				block := inscriptionTestBlock(inscriptionTestTx(script))
				inventory, err := extractInscriptionOccurrences(block)
				if err != nil {
					t.Fatal(err)
				}
				rows, err := p.evaluateInscriptionBlock(context.Background(), block, &inventory)
				if err != nil {
					t.Fatal(err)
				}
				if len(rows["reveals"]) != 1 {
					t.Fatal("matching reveal omitted", rows)
				}
				for _, row := range rows["reveals"] {
					if row["content_type"] != "text/plain" {
						t.Fatal(row)
					}
				}
				rows, err = p.evaluate(map[string]any{"ref": "sample", "height": json.Number("792435"), "content_type": "text/html"})
				if err != nil || len(rows["reveals"]) != 0 {
					t.Fatal("nonmatching reveal retained", rows, err)
				}
			case "tutorial-output-values":
				block := recipeCoordinatorSource(t)[0]
				count := 0
				err = p.evaluateOrderedSparseInto(context.Background(), block, func(row recipeRowProposal) error {
					count++
					if row.Table != "outputs" || row.Key != outputCoordinate(0, 0, 0) || row.Value["ref"] != outputCoordinate(0, 0, 0) || row.Value["block_hash"] != genesisHashDisplay || row.Value["value_sats"] != json.Number("5000000000") {
						t.Fatal("invalid output row", row)
					}
					return nil
				})
				if err != nil || count != 1 {
					t.Fatal("output fixture produced no checked rows", count, err)
				}
			case "tutorial-sats":
				ctx := context.Background()
				root := t.TempDir()
				g, err := openRecipeSatGeneration(root, p)
				if err != nil {
					t.Fatal(err)
				}
				if err = g.create(ctx); err != nil {
					t.Fatal(err)
				}
				native, err := openIndexStore(root, "sat-state")
				if err != nil {
					t.Fatal(err)
				}
				native.retainSatHistory = true
				blocks := recipeCoordinatorSource(t)
				for height := int64(0); height <= 1; height++ {
					if err = g.apply(ctx, blocks[height], orderedGenerationTestGuard); err != nil {
						t.Fatal(height, err)
					}
					if err = native.appendBlock(blocks[height], 0, "pruned"); err != nil {
						t.Fatal(err)
					}
				}
				point, ready, err := g.prefixSnapshot(ctx)
				if err != nil || !ready || point.Height != 1 {
					t.Fatal("bounded Sat tutorial prefix", point, ready, err)
				}
				snapshot, head, err := g.snapshot(ctx)
				if err != nil {
					t.Fatal(err)
				}
				got, firstErr := snapshot.readBatch(snapshot.head.Commitment)
				want, secondErr := native.readBatch(native.head.Commitment)
				if firstErr != nil || secondErr != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(head.Native, native.head) {
					t.Fatal("tutorial FIFO physical result differs from native fixture", firstErr, secondErr)
				}
			}
		})
	}
}

func TestRecipeHelpExplanationsCoverCurrentReference(t *testing.T) {
	raw, err := recipeAIReferenceSources.ReadFile("ui/shell/recipe-help-content.js")
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	start := bytes.Index(raw, []byte("\nreturn "))
	end := bytes.LastIndex(raw, []byte(";\n});"))
	if start < 0 || end <= start {
		t.Fatal("help data wrapper changed")
	}
	var content struct {
		Articles []struct {
			ID, Title, Section, Summary string
			Blocks                      []json.RawMessage
		} `json:"articles"`
		Functions  map[string]string `json:"functionDescriptions"`
		Fields     map[string]string `json:"sourceFields"`
		Syntax     map[string]string `json:"fieldDescriptions"`
		Arguments  map[string]string `json:"argumentDescriptions"`
		Sources    map[string]string `json:"sourceDescriptions"`
		Operations map[string]string `json:"operationDescriptions"`
		Nodes      map[string]string `json:"nodeDescriptions"`
	}
	if err = json.Unmarshal(raw[start+len("\nreturn "):end], &content); err != nil {
		t.Fatal(err)
	}
	if len(content.Articles) < 30 {
		t.Fatal("substantive help articles missing")
	}
	ids := map[string]bool{}
	for _, a := range content.Articles {
		if a.ID == "" || a.Title == "" || a.Summary == "" || len(a.Blocks) < 1 || ids[a.ID] {
			t.Fatal("invalid/duplicate article", a.ID)
		}
		ids[a.ID] = true
	}
	for _, id := range []string{"start-here", "first-index", "metadata", "metadata-inspector", "metadata-types", "nodes", "ports-wires", "variables", "tutorial-bitcoin", "tutorial-inscriptions", "tutorial-sats", "menus-file", "menus-edit", "menus-recipes", "menus-flow", "menus-find", "menus-json", "menus-help"} {
		if !ids[id] {
			t.Fatal("missing article", id)
		}
	}
	checkFunction := func(f recipeFunctionCapability) {
		if len(content.Functions[f.Name]) < 25 {
			t.Errorf("function meaning undocumented: %s", f.Name)
		}
		for _, a := range f.Arguments {
			if content.Arguments[a.Name] == "" {
				t.Errorf("argument undocumented: %s.%s", f.Name, a.Name)
			}
		}
	}
	checkField := func(f recipeFieldCapability) {
		path := strings.Join(f.Path, ".")
		if len(content.Fields[path]) < 20 {
			t.Errorf("source field undocumented: %s", path)
		}
	}
	catalogue := recipeCatalogue()
	for _, f := range catalogue.Functions {
		checkFunction(f)
	}
	for _, s := range catalogue.Sources {
		if len(content.Sources[s.ID]) < 25 {
			t.Errorf("source undocumented: %s", s.ID)
		}
		for _, f := range s.Fields {
			checkField(f)
		}
		for _, f := range s.Functions {
			checkFunction(f)
		}
		for _, op := range s.Steps {
			if content.Operations[op] == "" {
				t.Errorf("operation undocumented: %s", op)
			}
		}
		for _, state := range s.StateSources {
			for _, f := range state.Fields {
				checkField(f)
			}
			for _, f := range state.Functions {
				checkFunction(f)
			}
		}
	}
	for group, v := range recipeHelpSyntax() {
		if fields, ok := v.([]map[string]string); ok {
			for _, field := range fields {
				if content.Syntax[group+"."+field["name"]] == "" {
					t.Errorf("structural field undocumented: %s.%s", group, field["name"])
				}
			}
		}
	}
	// These names are also checked against actual Go node admission: additions
	// cannot be claimed as documented merely by listing them in prose.
	for name := range content.Nodes {
		version := 2
		if name == "outputs" || name == "project" || name == "retain" {
			version = 1
		}
		n := recipeFlowNode{Kind: name}
		if err := recipeFlowNodeConfig(n, version); err != nil {
			t.Errorf("documented node no longer admitted: %s: %v", name, err)
		}
	}
	nodeSource, err := recipeAIReferenceSources.ReadFile("recipe_flow_program.go")
	if err != nil {
		t.Fatal(err)
	}
	declarations := strings.Split(string(nodeSource), "config, ok :=")[0]
	for _, match := range regexp.MustCompile(`"([a-z_]+)": "[^"]*"`).FindAllStringSubmatch(declarations, -1) {
		if content.Nodes[match[1]] == "" {
			t.Errorf("admitted canvas node undocumented: %s", match[1])
		}
	}
}

func TestRecipeHelpStructuredResults(t *testing.T) {
	raw, err := recipeAIReferenceSources.ReadFile("ui/shell/recipe-help-content.js")
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	start := bytes.Index(raw, []byte("\nreturn "))
	end := bytes.LastIndex(raw, []byte(";\n});"))
	if start < 0 || end <= start {
		t.Fatal("help data wrapper changed")
	}
	var doc struct {
		Results  map[string]map[string]string `json:"resultDescriptions"`
		Types    map[string]map[string]string `json:"resultTypes"`
		Policies map[string]string            `json:"resultPolicies"`
	}
	if err = json.Unmarshal(raw[start+len("\nreturn "):end], &doc); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	check := func(name string, value recipeOrderedValue) {
		t.Helper()
		seen[name] = true
		if value.Kind != "object" || len(value.Object) != len(doc.Results[name]) || len(doc.Types[name]) != len(value.Object) {
			t.Fatalf("%s result shape drift: %v", name, value.Object)
		}
		for key, member := range value.Object {
			meaning, kind := doc.Results[name][key], doc.Types[name][key]
			if len(meaning) < 20 {
				t.Errorf("%s.%s missing meaning", name, key)
			}
			if strings.HasPrefix(kind, "list") {
				kind = "list"
			}
			if strings.HasSuffix(kind, " object") {
				kind = "object"
			}
			if kind != "any typed value" && kind != member.Kind {
				t.Errorf("%s.%s type drift: documented %s actual %s", name, key, kind, member.Kind)
			}
		}
	}
	machine := func() *recipeOrderedMachine {
		return &recipeOrderedMachine{ctx: context.Background(), vars: map[string]recipeOrderedValue{}}
	}
	eval := func(name string, args ...recipeOrderedValue) recipeOrderedValue {
		t.Helper()
		expressions := []recipeOrderedExpr{}
		for _, arg := range args {
			expressions = append(expressions, roLit(arg))
		}
		v, err := machine().eval(roCall(name, expressions...), 0)
		if err != nil {
			t.Fatal(name, err)
		}
		return v
	}
	cbor := eval("cbor_item", rovBytes([]byte{0xa1, 0x61, 0x61, 0x01}), rovBool(false))
	check("cbor_item", cbor)
	if cbor.Object["state"].Text != "value" || len(cbor.Object["pairs"].List) != 1 {
		t.Fatal("CBOR fixture did not produce a map pair")
	}
	check("cbor_map_pair", cbor.Object["pairs"].List[0])
	token := eval("script_token_at", rovBytes([]byte{1, 0x61}), rovUint(0))
	check("script_token_at", token)
	if token.Object["state"].Text != "token" || token.Object["end"].Uint != 2 {
		t.Fatal("token meaning drift", token)
	}
	tokens := eval("script_tokens", rovBytes([]byte{1, 0x61}))
	check("script_tokens", tokens)
	if !tokens.Object["complete"].Bool || len(tokens.Object["tokens"].List) != 1 {
		t.Fatal("token list meaning drift")
	}
	check("bytes_brotli", eval("bytes_brotli", rovBytes([]byte{0xff}), rovUint(16)))
	check("bytes_arc4", eval("bytes_arc4", rovBytes([]byte{0}), rovBytes([]byte{1})))
	jsonValue := eval("json_item", rovBytes([]byte(`{"amount":1.20}`)), rovBool(false))
	check("json_item", jsonValue)
	if pairs := jsonValue.Object["pairs"].List; len(pairs) == 1 {
		check("json_pair", pairs[0])
	} else {
		t.Fatal("JSON object fixture did not produce a pair")
	}
	check("leb128_u128", eval("leb128_u128", rovBytes([]byte{0x80, 0x01}), rovUint(0)))
	split := eval("range_split", recipeOrderedValue{Kind: "ranges", Ranges: recipeOrderedRanges{{Start: 0, End: 10}}}, rovUint(3))
	check("range_split", split)
	if split.Object["taken"].Ranges[0].End != 3 || split.Object["rest"].Ranges[0].Start != 3 {
		t.Fatal("taken/rest meaning drift")
	}
	check("destination", eval("destination", rovBytes([]byte{0x6a})))
	check("payment_destination", eval("payment_destination", rovBytes([]byte{0x6a})))
	m := machine()
	loop := recipeOrderedInstruction{Op: "for_each", Name: "item", Expr: roLit(recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{rovText("a")}}), Body: []recipeOrderedInstruction{{Op: "let", Name: "captured", Expr: roVar("item")}}}
	if err = m.exec([]recipeOrderedInstruction{loop}, 0); err != nil {
		t.Fatal(err)
	}
	check("for_each", m.vars["captured"])
	m = machine()
	m.executionProfile = recipeOrderedStreamingProfile
	loop = recipeOrderedInstruction{Op: "for_script_tokens", Name: "item", Expr: roLit(rovBytes([]byte{1, 0x61})), Body: []recipeOrderedInstruction{{Op: "let", Name: "captured", Expr: roVar("item")}}}
	if err = m.exec([]recipeOrderedInstruction{loop}, 0); err != nil {
		t.Fatal(err)
	}
	check("for_script_tokens", m.vars["captured"])
	check("script_token_at", m.vars["captured"].Object["value"])
	m = machine()
	m.executionProfile = recipeOrderedStreamingProfile
	instructions := []recipeOrderedInstruction{{Op: "builder_begin", Name: "groups", Kind: "groups"}, {Op: "builder_add", Name: "groups", Key: roLit(rovText("key")), Expr: roLit(rovUint(1))}, {Op: "builder_freeze", Name: "groups", As: "frozen"}}
	if err = m.exec(instructions, 0); err != nil {
		t.Fatal(err)
	}
	if len(m.vars["frozen"].List) != 1 {
		t.Fatal("groups builder fixture")
	}
	check("groups_builder_entry", m.vars["frozen"].List[0])
	for name := range doc.Results {
		if !seen[name] {
			t.Errorf("structured result explanation lacks actual-runtime coverage: %s", name)
		}
	}
	c := recipeCatalogue()
	functions := append([]recipeFunctionCapability{}, c.Functions...)
	for _, s := range c.Sources {
		functions = append(functions, s.Functions...)
		for _, state := range s.StateSources {
			functions = append(functions, state.Functions...)
		}
	}
	for _, f := range functions {
		for _, kind := range f.Result.Types {
			if (kind == "object" || kind == "list") && doc.Results[f.Name] == nil && doc.Policies[f.Name] == "" {
				t.Errorf("structured function result undocumented: %s", f.Name)
			}
		}
	}
}

func TestRecipeHelpHTTPReadOnly(t *testing.T) {
	root := t.TempDir()
	a := &app{dataDir: root}
	for _, tc := range []struct {
		method, path, remote string
		want                 int
	}{{"GET", "/api/v1/index/recipes/help-reference", "127.0.0.1:1", 200}, {"POST", "/api/v1/index/recipes/help-reference", "127.0.0.1:1", 405}, {"GET", "/api/v1/index/recipes/help-reference?prompt=x", "127.0.0.1:1", 400}, {"GET", "/api/v1/index/recipes/help-reference", "203.0.113.1:1", 403}} {
		r := httptest.NewRequest(tc.method, "http://127.0.0.1"+tc.path, nil)
		r.RemoteAddr = tc.remote
		w := httptest.NewRecorder()
		a.handleIndexAPI(w, r)
		if w.Code != tc.want {
			t.Fatal(tc, w.Code, w.Body.String())
		}
		if tc.want == http.StatusOK && w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("help must not be cached across builds")
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 || a.indexRunState.Run != nil || a.indexRunState.Configured {
		t.Fatal("help changed profile", entries, err)
	}
}
