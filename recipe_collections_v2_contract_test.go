package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// These tests enter through the authored JSON contract and normal event runner.
// The test sink copies its borrowed values just like a physical sink must do;
// source mutation is deliberate only where it probes builder input ownership.
const recipeCollectionsV2TestProfile = "gateway-ordered-streaming-v2"

type recipeCollectionsV2TestState struct {
	values    map[recipeStateKey]recipeOrderedValue
	aborted   bool
	unbounded bool
}

func recipeCollectionsV2TestCopy(v recipeOrderedValue) (recipeOrderedValue, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	var copy recipeOrderedValue
	err = json.Unmarshal(data, &copy)
	return copy, err
}

func (s *recipeCollectionsV2TestState) ReadOrdered(_ context.Context, key recipeStateKey) (recipeOrderedValue, error) {
	if value, ok := s.values[key]; ok {
		return recipeCollectionsV2TestCopy(value)
	}
	return recipeOrderedValue{Kind: "missing"}, nil
}

func (s *recipeCollectionsV2TestState) PutOrdered(_ context.Context, key recipeStateKey, value recipeOrderedValue) error {
	copy, err := recipeCollectionsV2TestCopy(value)
	if err == nil {
		if s.values == nil {
			s.values = map[recipeStateKey]recipeOrderedValue{}
		}
		s.values[key] = copy
	}
	return err
}

func (s *recipeCollectionsV2TestState) DeleteOrdered(_ context.Context, key recipeStateKey) error {
	delete(s.values, key)
	return nil
}
func (s *recipeCollectionsV2TestState) AbortOrdered() {
	s.aborted = true
	s.values = nil
}
func (s *recipeCollectionsV2TestState) unboundedOrderedEmits() bool { return s.unbounded }

type recipeCollectionsV2TestOutput struct {
	key   string
	value recipeOrderedValue
}

func recipeCollectionsV2TestJSON(body string) []byte {
	return []byte(`{"steps":[{"op":"for_events","body":[` + body + `]}]}`)
}

func recipeCollectionsV2TestProgram(t *testing.T, body string) recipeOrderedProgram {
	t.Helper()
	p, err := parseOrderedRecipeProgram(recipeCollectionsV2TestJSON(body), true, recipeCollectionsV2TestProfile)
	if err != nil {
		t.Fatalf("compile v2 contract: %v", err)
	}
	return p
}

func recipeCollectionsV2TestRun(ctx context.Context, p recipeOrderedProgram, state *recipeCollectionsV2TestState, events []map[string]recipeOrderedValue, hook func(string)) ([]recipeCollectionsV2TestOutput, error) {
	var outputs []recipeCollectionsV2TestOutput
	err := recipeOrderedExecuteStateStream(ctx, p, state, func(yield func(map[string]recipeOrderedValue) error) error {
		for _, event := range events {
			if err := yield(event); err != nil {
				return err
			}
		}
		return nil
	}, func(_ string, key string, value recipeOrderedValue) error {
		copy, err := recipeCollectionsV2TestCopy(value)
		if err != nil {
			return err
		}
		outputs = append(outputs, recipeCollectionsV2TestOutput{key, copy})
		if hook != nil {
			hook(key)
		}
		return nil
	})
	return outputs, err
}

func recipeCollectionsV2TestEmit(key, expression string) string {
	return fmt.Sprintf(`{"op":"emit","table":"result","key":{"literal":{"kind":"text","text":%q}},"expr":%s}`, key, expression)
}

func TestRecipeCollectionsV2ExplicitProfileFence(t *testing.T) {
	for name, body := range map[string]string{
		"begin":  `{"op":"builder_begin","name":"b","kind":"list"},{"op":"builder_drop","name":"b"}`,
		"add":    `{"op":"builder_add","name":"b","expr":{"literal":{"kind":"uint","uint":"1"}}}`,
		"freeze": `{"op":"builder_freeze","name":"b","as":"v"}`,
		"drop":   `{"op":"builder_drop","name":"b"}`,
		"tokens": `{"op":"for_script_tokens","name":"t","expr":{"literal":{"kind":"bytes","bytes":""}},"body":[]}`,
		"find":   `{"op":"let","name":"v","expr":{"call":"grouped_find","args":[{"literal":{"kind":"list","list":[]}},{"literal":{"kind":"text","text":"x"}}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseOrderedRecipeProgram(recipeCollectionsV2TestJSON(body), true); err == nil {
				t.Fatal("v2 feature admitted without explicit execution profile")
			}
			if _, err := parseOrderedRecipeProgram(recipeCollectionsV2TestJSON(body), true, "gateway-ordered-streaming-v3"); err == nil {
				t.Fatal("unknown execution profile admitted")
			}
		})
	}
	oldBody := `{"op":"let","name":"v","expr":{"literal":{"kind":"uint","uint":"1"}}}`
	for _, field := range []string{`"as":""`, `"kind":""`} {
		body := strings.Replace(oldBody, `"op":"let"`, `"op":"let",`+field, 1)
		if _, err := parseOrderedRecipeProgram(recipeCollectionsV2TestJSON(body), true); err == nil {
			t.Fatal("empty v2 structural field relaxed old-profile JSON admission", field)
		}
	}
	v1, err := parseOrderedRecipeProgram(recipeCollectionsV2TestJSON(oldBody), true)
	if err != nil || recipeProtocolPrimitivesProfile != "gateway-script-bytes-list-primitives-v1" {
		t.Fatal("existing v1 profile changed", err)
	}
	v2 := recipeCollectionsV2TestProgram(t, oldBody)
	if recipeResumeProgramID(v1) == recipeResumeProgramID(v2) {
		t.Fatal("explicit execution profile did not distinguish program identity")
	}
	if err := recipeResumeProgramValidate(v2); err == nil {
		t.Fatal("event-local builders/profile admitted to experimental persisted continuation")
	}
	// Adding optional v2 fields must not add empty fields to old AST identity.
	raw, err := json.Marshal(v1)
	if err != nil || bytes.Contains(raw, []byte(`"ExecutionProfile"`)) || bytes.Contains(raw, []byte(`"execution_profile"`)) || bytes.Contains(raw, []byte(`"As"`)) || bytes.Contains(raw, []byte(`"Kind"`)) {
		t.Fatalf("v1 AST wire identity gained optional v2 fields: %s (%v)", raw, err)
	}
	object := map[string]recipeOrderedValue{}
	for i := 0; i < 65; i++ {
		object[fmt.Sprint(i)] = rovUint(uint64(i))
	}
	if err := recipeOrderedCheck(recipeOrderedValue{Kind: "object", Object: object}, 0); err == nil {
		t.Fatal("v2 silently relaxed the old typed-object limit")
	}
}

func TestRecipeCollectionsV2OwnedSnapshots(t *testing.T) {
	for _, kind := range []string{"list", "bytes", "groups"} {
		t.Run(kind, func(t *testing.T) {
			payload := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
				"nested": {Kind: "list", List: []recipeOrderedValue{rovBytes([]byte{1, 2}), {Kind: "ranges", Ranges: recipeOrderedRanges{{Start: 3, End: 5}}}}},
			}}
			if kind == "bytes" {
				payload = rovBytes([]byte{1, 2})
			}
			original, err := recipeCollectionsV2TestCopy(payload)
			if err != nil {
				t.Fatal(err)
			}
			key := ""
			if kind == "groups" {
				key = `,"key":{"literal":{"kind":"text","text":"raw"}}`
			}
			body := fmt.Sprintf(`{"op":"builder_begin","name":"b","kind":%q},
                {"op":"builder_add","name":"b","expr":{"field":"payload"}%s},
                %s,
                {"op":"builder_freeze","name":"b","as":"first"},
                {"op":"let","name":"alias","expr":{"var":"first"}},
                {"op":"put","table":"snapshots","key":{"literal":{"kind":"text","text":"first"}},"expr":{"var":"first"}},
                {"op":"builder_begin","name":"b","kind":%q},
                {"op":"builder_add","name":"b","expr":{"field":"payload"}%s},
                {"op":"builder_freeze","name":"b","as":"second"},
                %s,%s,%s`, kind, key, recipeCollectionsV2TestEmit("mutate", `{"literal":{"kind":"bool","bool":true}}`), kind, key,
				recipeCollectionsV2TestEmit("first", `{"var":"first"}`), recipeCollectionsV2TestEmit("alias", `{"var":"alias"}`), recipeCollectionsV2TestEmit("second", `{"var":"second"}`))
			state := &recipeCollectionsV2TestState{}
			outputs, err := recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, body), state, []map[string]recipeOrderedValue{{"payload": payload}}, func(key string) {
				if key != "mutate" {
					return
				}
				if kind == "bytes" {
					payload.Bytes[0] = 99
				} else {
					payload.Object["nested"].List[0].Bytes[0] = 99
					payload.Object["nested"].List[1].Ranges[0].Start = 4
					payload.Object["extra"] = rovText("later")
				}
			})
			if err != nil || state.aborted || len(outputs) != 4 {
				t.Fatalf("owned snapshots: outputs=%d aborted=%v err=%v", len(outputs), state.aborted, err)
			}
			want := original
			if kind == "list" {
				want = recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{original}}
			} else if kind == "groups" {
				want = recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{{Kind: "object", Object: map[string]recipeOrderedValue{
					"key": rovText("raw"), "value": {Kind: "list", List: []recipeOrderedValue{original}},
				}}}}
			}
			for _, value := range []recipeOrderedValue{outputs[1].value, outputs[2].value, state.values[recipeStateKey{Table: "snapshots", Key: "first"}]} {
				if !reflect.DeepEqual(value, want) {
					t.Fatalf("input mutation or builder reuse changed an earlier snapshot: got=%+v want=%+v", value, want)
				}
			}
			if reflect.DeepEqual(outputs[3].value, want) {
				t.Fatal("new builder failed to observe later input")
			}
		})
	}
}

func TestRecipeCollectionsV2LengthsAndEmptyFreeze(t *testing.T) {
	for _, kind := range []string{"list", "bytes", "groups"} {
		t.Run(kind, func(t *testing.T) {
			key := ""
			if kind == "groups" {
				key = `,"key":{"literal":{"kind":"text","text":"k"}}`
			}
			expr := `{"literal":{"kind":"bytes","bytes":"AQI="}}`
			body := fmt.Sprintf(`{"op":"builder_begin","name":"b","kind":%q},
                {"op":"builder_freeze","name":"b","as":"empty"},
                {"op":"builder_begin","name":"b","kind":%q},
                {"op":"builder_add","name":"b","expr":%s,"as":"a"%s},
                {"op":"builder_add","name":"b","expr":%s,"as":"b"%s},
                {"op":"builder_freeze","name":"b","as":"full"},%s,%s,%s`, kind, kind, expr, key, expr, key,
				recipeCollectionsV2TestEmit("empty", `{"var":"empty"}`),
				recipeCollectionsV2TestEmit("positions", `{"object":{"first":{"var":"a"},"second":{"var":"b"}}}`),
				recipeCollectionsV2TestEmit("full", `{"var":"full"}`))
			out, err := recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, body), &recipeCollectionsV2TestState{}, []map[string]recipeOrderedValue{{}}, nil)
			if err != nil || len(out) != 3 {
				t.Fatal("empty/length contract", len(out), err)
			}
			if kind == "bytes" {
				if out[0].value.Kind != "bytes" || len(out[0].value.Bytes) != 0 || !bytes.Equal(out[2].value.Bytes, []byte{1, 2, 1, 2}) {
					t.Fatal("byte collector changed concatenation")
				}
			} else if out[0].value.Kind != "list" || out[0].value.List == nil || len(out[0].value.List) != 0 {
				t.Fatal("empty collection was not a valid empty typed list")
			}
			second := uint64(1)
			if kind == "bytes" {
				second = 2
			}
			if out[1].value.Object["first"].Kind != "uint" || out[1].value.Object["first"].Uint != 0 || out[1].value.Object["second"].Uint != second {
				t.Fatal("add did not return the previous length", out[1].value)
			}
		})
	}
}

func TestRecipeCollectionsV2LifecycleAndAbort(t *testing.T) {
	begin := `{"op":"builder_begin","name":"b","kind":"list"}`
	freeze := `{"op":"builder_freeze","name":"b","as":"v"}`
	drop := `{"op":"builder_drop","name":"b"}`
	add := `{"op":"builder_add","name":"b","expr":{"literal":{"kind":"uint","uint":"1"}}}`
	for name, body := range map[string]string{
		"duplicate_begin":    begin + "," + begin,
		"double_freeze":      begin + "," + freeze + "," + freeze,
		"add_after_freeze":   begin + "," + freeze + "," + add,
		"drop_after_freeze":  begin + "," + freeze + "," + drop,
		"add_after_drop":     begin + "," + drop + "," + add,
		"double_drop":        begin + "," + drop + "," + drop,
		"live_at_exit":       begin,
		"groups_without_key": `{"op":"builder_begin","name":"b","kind":"groups"},` + add + "," + drop,
		"list_with_key":      begin + `,{"op":"builder_add","name":"b","key":{"literal":{"kind":"text","text":"k"}},"expr":{"literal":{"kind":"uint","uint":"1"}}},` + drop,
		"nontext_group_key":  `{"op":"builder_begin","name":"b","kind":"groups"},{"op":"builder_add","name":"b","key":{"literal":{"kind":"uint","uint":"1"}},"expr":{"literal":{"kind":"uint","uint":"1"}}},` + drop,
		"nonbytes_chunk":     `{"op":"builder_begin","name":"b","kind":"bytes"},` + add + "," + drop,
	} {
		t.Run(name, func(t *testing.T) {
			// A preceding write is a private proposal and must become unpublishable.
			body = `{"op":"put","table":"stage","key":{"literal":{"kind":"text","text":"x"}},"expr":{"literal":{"kind":"uint","uint":"1"}}},` + body
			p, err := parseOrderedRecipeProgram(recipeCollectionsV2TestJSON(body), true, recipeCollectionsV2TestProfile)
			if err != nil {
				// A statically recognizable lifecycle misuse may fail compilation.
				return
			}
			state := &recipeCollectionsV2TestState{}
			if _, err = recipeCollectionsV2TestRun(context.Background(), p, state, []map[string]recipeOrderedValue{{}, {}}, nil); err == nil || !state.aborted || len(state.values) != 0 {
				t.Fatal("invalid builder lifecycle survived or published staged state", err, state.aborted)
			}
		})
	}
	valid := strings.Join([]string{begin, drop, begin, add, freeze}, ",")
	if _, err := recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, valid), &recipeCollectionsV2TestState{}, []map[string]recipeOrderedValue{{}, {}}, nil); err != nil {
		t.Fatal("terminal operation did not release the builder name/event state", err)
	}
}

func TestRecipeCollectionsV2ScriptPrepassAndScope(t *testing.T) {
	loop := `{"op":"for_script_tokens","name":"token","expr":{"field":"script"},"body":[` + recipeCollectionsV2TestEmit("body", `{"var":"token"}`) + `],"else":[` + recipeCollectionsV2TestEmit("malformed", `{"var":"token"}`) + `]}`
	body := `{"op":"let","name":"token","expr":{"literal":{"kind":"text","text":"prior"}}},` + loop + "," + recipeCollectionsV2TestEmit("restored", `{"var":"token"}`)
	p := recipeCollectionsV2TestProgram(t, body)
	for _, test := range []struct {
		name   string
		script []byte
		count  int
		bad    bool
	}{
		{"empty", nil, 0, false},
		{"pushes_and_opcodes", []byte{0, 1, 'a', 76, 0, 77, 1, 0, 'b', 81, 255}, 6, false},
		{"truncated_pushdata_width", []byte{0, 1, 'a', 77, 1}, 0, true},
		{"truncated_pushdata_body", []byte{0, 1, 'a', 76, 2, 'b'}, 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			out, err := recipeCollectionsV2TestRun(context.Background(), p, &recipeCollectionsV2TestState{}, []map[string]recipeOrderedValue{{"script": rovBytes(test.script)}}, nil)
			want := test.count + 1
			if test.bad {
				want++
			}
			if err != nil || len(out) != want || out[len(out)-1].value.Kind != "text" || out[len(out)-1].value.Text != "prior" {
				t.Fatalf("script loop/scope: outputs=%d want=%d err=%v", len(out), want, err)
			}
			if test.bad {
				if out[0].key != "malformed" || out[0].value.Object["value"].Object["state"].Text != "malformed" {
					t.Fatal("late syntax error executed body or lost malformed wrapper", out[0])
				}
				return
			}
			for i := 0; i < test.count; i++ {
				if out[i].key != "body" || out[i].value.Object["index"].Uint != uint64(i) || out[i].value.Object["value"].Object["state"].Text != "token" {
					t.Fatal("token order/wrapper changed", i, out[i])
				}
			}
			if test.count > 0 {
				first := out[1].value.Object["value"].Object
				later := out[3].value.Object["value"].Object
				if !bytes.Equal(first["data"].Bytes, []byte{'a'}) || first["offset"].Uint != 1 || first["end"].Uint != 3 || !bytes.Equal(later["data"].Bytes, []byte{'b'}) || later["offset"].Uint != 5 || later["end"].Uint != 9 {
					t.Fatal("streamed token data or prior token snapshot changed")
				}
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	observed := &recipeCancelOnCheckContext{Context: ctx, cancel: cancel, remaining: 100}
	out, err := recipeCollectionsV2TestRun(observed, p, &recipeCollectionsV2TestState{}, []map[string]recipeOrderedValue{{"script": rovBytes(bytes.Repeat([]byte{0}, 10000))}}, nil)
	if !errors.Is(err, context.Canceled) || len(out) != 0 {
		t.Fatal("prepass cancellation executed body or became malformed content", err, len(out))
	}
}

func recipeCollectionsV2TestGroup(key string, values ...recipeOrderedValue) recipeOrderedValue {
	if values == nil {
		values = []recipeOrderedValue{}
	}
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"key": rovText(key), "value": {Kind: "list", List: values},
	}}
}

func recipeCollectionsV2TestFind(entries, key string) string {
	// Only present results can be embedded in authored object expressions.
	return `{"object":{"found":{"call":"grouped_find","args":[` + entries + `,{"literal":{"kind":"text","text":` + fmt.Sprintf("%q", key) + `}}]}}}`
}

func recipeCollectionsV2TestPresent(entries, key string) string {
	return `{"call":"present","args":[{"call":"grouped_find","args":[` + entries + `,{"literal":{"kind":"text","text":` + fmt.Sprintf("%q", key) + `}}]}]}`
}

func TestRecipeCollectionsV2GroupsOrderAndRoundTrip(t *testing.T) {
	keys := []string{"", "00", "0", "é", "e\u0301"}
	for i := 0; i < 70; i++ {
		keys = append(keys, fmt.Sprintf("tag-%d", i))
	}
	items := make([]recipeOrderedValue, 0, len(keys)+2)
	want := recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{}}
	for i, key := range keys {
		items = append(items, recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"key": rovText(key), "value": rovUint(uint64(i))}})
		want.List = append(want.List, recipeCollectionsV2TestGroup(key, rovUint(uint64(i))))
	}
	for _, n := range []uint64{1000, 1001} {
		items = append(items, recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"key": rovText("00"), "value": rovUint(n)}})
		bucket := want.List[1].Object["value"]
		bucket.List = append(bucket.List, rovUint(n))
		want.List[1].Object["value"] = bucket
	}
	item := `{"call":"get","args":[{"var":"item"},{"literal":{"kind":"text","text":"value"}}]}`
	body := `{"op":"builder_begin","name":"groups","kind":"groups"},
        {"op":"for_each","name":"item","expr":{"field":"items"},"body":[
          {"op":"builder_add","name":"groups","key":{"call":"get","args":[` + item + `,{"literal":{"kind":"text","text":"key"}}]},"expr":{"call":"get","args":[` + item + `,{"literal":{"kind":"text","text":"value"}}]}}
        ]},
        {"op":"builder_freeze","name":"groups","as":"entries"},` + strings.Join([]string{
		recipeCollectionsV2TestEmit("groups", `{"var":"entries"}`),
		recipeCollectionsV2TestEmit("indexed", recipeCollectionsV2TestFind(`{"var":"entries"}`, "00")),
		recipeCollectionsV2TestEmit("absent", recipeCollectionsV2TestPresent(`{"var":"entries"}`, "absent")),
	}, ",")
	out, err := recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, body), &recipeCollectionsV2TestState{}, []map[string]recipeOrderedValue{{"items": {Kind: "list", List: items}}}, nil)
	if err != nil || len(out) != 3 {
		t.Fatal("grouping beyond the old object member bound", len(out), err)
	}
	if !reflect.DeepEqual(out[0].value, want) || !reflect.DeepEqual(out[1].value.Object["found"], want.List[1].Object["value"]) || out[2].value.Kind != "bool" || out[2].value.Bool {
		t.Fatal("group encounter order, duplicate order, exact keys or missing changed")
	}
	// The copying sink has deliberately performed a JSON round trip, stripping
	// any private lookup index. The fallback must have identical semantics.
	fallback := strings.Join([]string{
		recipeCollectionsV2TestEmit("present", recipeCollectionsV2TestFind(`{"field":"entries"}`, "00")),
		recipeCollectionsV2TestEmit("absent", recipeCollectionsV2TestPresent(`{"field":"entries"}`, "absent")),
	}, ",")
	again, err := recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, fallback), &recipeCollectionsV2TestState{}, []map[string]recipeOrderedValue{{"entries": out[0].value}}, nil)
	if err != nil || len(again) != 2 || !reflect.DeepEqual(again[0].value, out[1].value) || !reflect.DeepEqual(again[1].value, out[2].value) {
		t.Fatal("deserialized grouped lookup differs from sealed lookup", err)
	}
	empty := recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{recipeCollectionsV2TestGroup("00")}}
	again, err = recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, fallback), &recipeCollectionsV2TestState{}, []map[string]recipeOrderedValue{{"entries": empty}}, nil)
	if err != nil || len(again) != 2 || again[0].value.Object["found"].Kind != "list" || again[0].value.Object["found"].List == nil || len(again[0].value.Object["found"].List) != 0 {
		t.Fatal("present empty bucket collapsed into missing", err)
	}
}

func TestRecipeCollectionsV2GroupedFindRejectsMalformedSuffix(t *testing.T) {
	valid := recipeCollectionsV2TestGroup("wanted", rovUint(7))
	for name, tail := range map[string]recipeOrderedValue{
		"duplicate":         recipeCollectionsV2TestGroup("wanted", rovUint(8)),
		"scalar":            rovUint(1),
		"missing_key":       {Kind: "object", Object: map[string]recipeOrderedValue{"value": {Kind: "list", List: []recipeOrderedValue{}}}},
		"nontext_key":       {Kind: "object", Object: map[string]recipeOrderedValue{"key": rovUint(1), "value": {Kind: "list", List: []recipeOrderedValue{}}}},
		"nonlist_value":     {Kind: "object", Object: map[string]recipeOrderedValue{"key": rovText("other"), "value": rovUint(2)}},
		"unexpected_member": {Kind: "object", Object: map[string]recipeOrderedValue{"key": rovText("other"), "value": {Kind: "list", List: []recipeOrderedValue{}}, "extra": rovUint(1)}},
	} {
		t.Run(name, func(t *testing.T) {
			body := recipeCollectionsV2TestEmit("lookup", recipeCollectionsV2TestFind(`{"field":"entries"}`, "wanted"))
			state := &recipeCollectionsV2TestState{}
			out, err := recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, body), state, []map[string]recipeOrderedValue{{"entries": {Kind: "list", List: []recipeOrderedValue{valid, tail}}}}, nil)
			if err == nil || len(out) != 0 || !state.aborted {
				t.Fatal("lookup returned early before validating suffix", err, len(out), state.aborted)
			}
		})
	}
	// A normal immutable list transformation cannot carry a trusted private
	// index from its prefix and thereby bypass validation of the new suffix.
	body := `{"op":"builder_begin","name":"g","kind":"groups"},
        {"op":"builder_add","name":"g","key":{"literal":{"kind":"text","text":"wanted"}},"expr":{"literal":{"kind":"uint","uint":"7"}}},
        {"op":"builder_freeze","name":"g","as":"frozen"},
        {"op":"let","name":"changed","expr":{"call":"list_append","args":[{"var":"frozen"},{"field":"tail"}]}},` + recipeCollectionsV2TestEmit("lookup", recipeCollectionsV2TestFind(`{"var":"changed"}`, "wanted"))
	state := &recipeCollectionsV2TestState{}
	out, err := recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, body), state, []map[string]recipeOrderedValue{{"tail": valid}}, nil)
	if err == nil || len(out) != 0 || !state.aborted {
		t.Fatal("list transformation retained an invalid trusted group index", err)
	}
}

func TestRecipeCollectionsV2GroupedFindCancellation(t *testing.T) {
	entries := recipeOrderedValue{Kind: "list", List: make([]recipeOrderedValue, 10000)}
	for i := range entries.List {
		entries.List[i] = recipeCollectionsV2TestGroup(fmt.Sprint(i), rovUint(uint64(i)))
	}
	body := recipeCollectionsV2TestEmit("lookup", recipeCollectionsV2TestFind(`{"field":"entries"}`, "0"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	observed := &recipeCancelOnCheckContext{Context: ctx, cancel: cancel, remaining: 100}
	state := &recipeCollectionsV2TestState{}
	out, err := recipeCollectionsV2TestRun(observed, recipeCollectionsV2TestProgram(t, body), state, []map[string]recipeOrderedValue{{"entries": entries}}, nil)
	if !errors.Is(err, context.Canceled) || len(out) != 0 || !state.aborted {
		t.Fatal("fallback validation ignored cancellation or returned an early match", err, len(out))
	}
}

func recipeCollectionsV2TestMachine() *recipeOrderedMachine {
	return &recipeOrderedMachine{ctx: context.Background(), vars: map[string]recipeOrderedValue{}, executionProfile: recipeCollectionsV2TestProfile}
}

func TestRecipeCollectionsV2TerminalOperationsDoNotRefundBudgets(t *testing.T) {
	for _, terminal := range []string{`{"op":"builder_drop","name":"b"}`, `{"op":"builder_freeze","name":"b","as":"v"}`} {
		body := `{"op":"builder_begin","name":"b","kind":"list"},{"op":"builder_add","name":"b","expr":{"literal":{"kind":"uint","uint":"1"}}},` + terminal
		steps := recipeCollectionsV2TestProgram(t, body).Steps[0].Body
		baseline := recipeCollectionsV2TestMachine()
		if err := baseline.exec(steps, 1); err != nil {
			t.Fatal(err)
		}
		for _, resource := range []string{"work", "allocated_bytes", "owned_bytes"} {
			t.Run(terminal+"/"+resource, func(t *testing.T) {
				m := recipeCollectionsV2TestMachine()
				state, err := m.streamingState()
				if err != nil {
					t.Fatal(err)
				}
				// Inject a nearly exhausted ledger, not a large allocation or a
				// billion-iteration loop. Exactly one measured cycle fits; two
				// cannot fit if a terminal operation preserves spent resources.
				switch resource {
				case "work":
					if baseline.work == 0 {
						t.Fatal("builder cycle was uncharged")
					}
					m.work = recipeStreamingMaxWork - baseline.work*2 + 1
				case "allocated_bytes":
					if baseline.streamState.allocatedBytes == 0 {
						t.Fatal("builder allocation was uncharged")
					}
					state.allocatedBytes = recipeStreamingMaxAllocatedBytes - baseline.streamState.allocatedBytes*2 + 1
				case "owned_bytes":
					if baseline.streamState.ownedBytes == 0 {
						t.Fatal("builder ownership was uncharged")
					}
					state.ownedBytes = recipeStreamingMaxOwnedBytes - baseline.streamState.ownedBytes*2 + 1
				}
				if err = m.exec(steps, 1); err != nil {
					t.Fatal("the first bounded cycle should fit", err)
				}
				if err = m.exec(steps, 1); !errors.Is(err, errRecipeStateBudget) {
					t.Fatal("terminal operation refunded cumulative resource use", resource, err)
				}
			})
		}
	}
}

func TestRecipeCollectionsV2SourceEventsShareCumulativeLedger(t *testing.T) {
	p := recipeCollectionsV2TestProgram(t, `{"op":"builder_begin","name":"b","kind":"list"},{"op":"builder_add","name":"b","expr":{"literal":{"kind":"uint","uint":"1"}}},{"op":"builder_drop","name":"b"}`)
	m := recipeCollectionsV2TestMachine()
	var lastWork int
	var lastAllocated, lastOwned uint64
	m.source = func(yield func(map[string]recipeOrderedValue) error) error {
		for i := 0; i < 3; i++ {
			if err := yield(map[string]recipeOrderedValue{}); err != nil {
				return err
			}
			if m.work <= lastWork || m.streamState.allocatedBytes <= lastAllocated || m.streamState.ownedBytes <= lastOwned {
				return fmt.Errorf("v2 source event reset the cumulative resource ledger at event %d", i)
			}
			lastWork, lastAllocated, lastOwned = m.work, m.streamState.allocatedBytes, m.streamState.ownedBytes
		}
		return nil
	}
	if err := m.exec(p.Steps, 0); err != nil {
		t.Fatal(err)
	}
}

func TestRecipeCollectionsV2AmortizedConstructionAndIndexedLookup(t *testing.T) {
	for _, kind := range []string{"list", "bytes", "groups"} {
		t.Run(kind, func(t *testing.T) {
			key := ""
			if kind == "groups" {
				key = `,"key":{"var":"key"}`
			}
			begin := recipeCollectionsV2TestProgram(t, fmt.Sprintf(`{"op":"builder_begin","name":"b","kind":%q}`, kind)).Steps[0].Body
			add := recipeCollectionsV2TestProgram(t, `{"op":"builder_add","name":"b","expr":{"var":"input"}`+key+`}`).Steps[0].Body
			freeze := recipeCollectionsV2TestProgram(t, `{"op":"builder_freeze","name":"b","as":"result"}`).Steps[0].Body
			measure := func(n int) (int, uint64, int) {
				m := recipeCollectionsV2TestMachine()
				m.vars["input"] = rovBytes([]byte{42})
				if err := m.exec(begin, 1); err != nil {
					t.Fatal(err)
				}
				for i := 0; i < n; i++ {
					m.vars["key"] = rovText(fmt.Sprint(i))
					if err := m.exec(add, 1); err != nil {
						t.Fatal(err)
					}
				}
				if err := m.exec(freeze, 1); err != nil {
					t.Fatal(err)
				}
				work, allocated := m.work, m.streamState.allocatedBytes
				if kind != "groups" {
					return work, allocated, 0
				}
				for i := 0; i < 1000; i++ {
					found, err := m.eval(roCall("grouped_find", roVar("result"), roLit(rovText("0"))), 0)
					if err != nil || found.Kind != "list" || len(found.List) != 1 || !bytes.Equal(found.List[0].Bytes, []byte{42}) {
						t.Fatal("indexed lookup failed", err)
					}
				}
				return work, allocated, m.work - work
			}
			w1, b1, lookup1 := measure(512)
			w2, b2, lookup2 := measure(1024)
			if w1 <= 0 || b1 == 0 || w2 > w1*3+64 || b2 > b1*3+4096 {
				t.Fatalf("doubling input approached quadratic construction: work %d/%d allocated %d/%d", w1, w2, b1, b2)
			}
			if kind == "groups" && (lookup1 == 0 || lookup2 > lookup1+1000 || lookup2 > 20000) {
				t.Fatalf("sealed lookup scanned all groups: 1000 lookups cost %d/%d", lookup1, lookup2)
			}
		})
	}
}

func TestRecipeCollectionsV2ByteAndLiveBuilderBounds(t *testing.T) {
	m := recipeCollectionsV2TestMachine()
	m.vars["input"] = recipeOrderedValue{Kind: "bytes", Bytes: make([]byte, recipeStreamingMaxByteValue)}
	body := `{"op":"builder_begin","name":"b","kind":"bytes"},{"op":"builder_add","name":"b","expr":{"var":"input"}}`
	if err := m.exec(recipeCollectionsV2TestProgram(t, body).Steps[0].Body, 1); err != nil {
		t.Fatal("maximum byte value rejected", err)
	}
	m.vars["input"] = rovBytes([]byte{1})
	add := recipeCollectionsV2TestProgram(t, `{"op":"builder_add","name":"b","expr":{"var":"input"}}`).Steps[0].Body
	if err := m.exec(add, 1); !errors.Is(err, errRecipeStateBudget) {
		t.Fatal("byte builder crossed declared maximum", err)
	}
	if err := m.exec(recipeCollectionsV2TestProgram(t, `{"op":"builder_freeze","name":"b","as":"result"}`).Steps[0].Body, 1); err != nil || len(m.vars["result"].Bytes) != recipeStreamingMaxByteValue {
		t.Fatal("failed add changed the prior builder value", err)
	}
	for _, count := range []int{recipeStreamingMaxBuilders, recipeStreamingMaxBuilders + 1} {
		var steps []string
		for i := 0; i < count; i++ {
			steps = append(steps, fmt.Sprintf(`{"op":"builder_begin","name":"b%d","kind":"list"}`, i))
		}
		for i := 0; i < count; i++ {
			steps = append(steps, fmt.Sprintf(`{"op":"builder_drop","name":"b%d"}`, i))
		}
		_, err := recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, strings.Join(steps, ",")), &recipeCollectionsV2TestState{}, []map[string]recipeOrderedValue{{}}, nil)
		if count == recipeStreamingMaxBuilders && err != nil || count > recipeStreamingMaxBuilders && !errors.Is(err, errRecipeStateBudget) {
			t.Fatal("live-builder bound differs from its declared limit", count, err)
		}
	}
}

func TestRecipeCollectionsV2CanceledAddIsAtomic(t *testing.T) {
	m := recipeCollectionsV2TestMachine()
	begin := recipeCollectionsV2TestProgram(t, `{"op":"builder_begin","name":"b","kind":"list"},{"op":"builder_add","name":"b","expr":{"literal":{"kind":"uint","uint":"7"}}}`).Steps[0].Body
	if err := m.exec(begin, 1); err != nil {
		t.Fatal(err)
	}
	items := make([]recipeOrderedValue, 4096)
	for i := range items {
		items[i] = rovBytes([]byte{byte(i)})
	}
	m.vars["incoming"] = recipeOrderedValue{Kind: "list", List: items}
	m.vars["position"] = rovText("unchanged")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.ctx = &recipeCancelOnCheckContext{Context: ctx, cancel: cancel, remaining: 100}
	add := recipeCollectionsV2TestProgram(t, `{"op":"builder_add","name":"b","expr":{"var":"incoming"},"as":"position"}`).Steps[0].Body
	if err := m.exec(add, 1); !errors.Is(err, context.Canceled) {
		t.Fatal("nested incoming subtree ignored cancellation", err)
	}
	if m.vars["position"].Kind != "text" || m.vars["position"].Text != "unchanged" {
		t.Fatal("failed append published an output position")
	}
	// Probe internal append atomicity without resuming a failed public event.
	// The public runner separately aborts its stage on all execution errors.
	m.ctx = context.Background()
	freeze := recipeCollectionsV2TestProgram(t, `{"op":"builder_freeze","name":"b","as":"result"}`).Steps[0].Body
	if err := m.exec(freeze, 1); err != nil || len(m.vars["result"].List) != 1 || m.vars["result"].List[0].Uint != 7 {
		t.Fatal("canceled append altered the previously owned prefix", err)
	}
}

func TestRecipeCollectionsV2TokenVariablesKeepIndependentSnapshots(t *testing.T) {
	body := `{"op":"let","name":"first","expr":{"literal":{"kind":"text","text":"unset"}}},
        {"op":"for_script_tokens","name":"token","expr":{"field":"script"},"body":[
          {"op":"if","expr":{"call":"eq","args":[{"call":"get","args":[{"var":"token"},{"literal":{"kind":"text","text":"index"}}]},{"literal":{"kind":"uint","uint":"0"}}]},"body":[{"op":"let","name":"first","expr":{"var":"token"}}]},
          {"op":"let","name":"last","expr":{"var":"token"}}
        ]},` + recipeCollectionsV2TestEmit("first", `{"var":"first"}`) + "," + recipeCollectionsV2TestEmit("last", `{"var":"last"}`)
	script := []byte{1, 'a', 1, 'b'}
	out, err := recipeCollectionsV2TestRun(context.Background(), recipeCollectionsV2TestProgram(t, body), &recipeCollectionsV2TestState{}, []map[string]recipeOrderedValue{{"script": rovBytes(script)}}, nil)
	if err != nil || len(out) != 2 {
		t.Fatal("retaining token variables", err)
	}
	if out[0].value.Object["index"].Uint != 0 || !bytes.Equal(out[0].value.Object["value"].Object["data"].Bytes, []byte{'a'}) || out[1].value.Object["index"].Uint != 1 || !bytes.Equal(out[1].value.Object["value"].Object["data"].Bytes, []byte{'b'}) {
		t.Fatal("later token evaluation mutated an earlier variable")
	}
}

func TestRecipeCollectionsV2MaximumGroupedPayloadShape(t *testing.T) {
	// This generic value shape covers 250k retained payload entries and 125k
	// distinct two-value tag groups. It proves collection capacity/linear work,
	// not protocol/source admission or a whole-chain inventory claim.
	const count = 250000
	m := recipeCollectionsV2TestMachine()
	m.vars["input"] = rovBytes(nil)
	begin := recipeCollectionsV2TestProgram(t, `{"op":"builder_begin","name":"payload","kind":"list"},{"op":"builder_begin","name":"groups","kind":"groups"}`).Steps[0].Body
	add := recipeCollectionsV2TestProgram(t, `{"op":"builder_add","name":"payload","expr":{"var":"input"}},{"op":"builder_add","name":"groups","key":{"var":"key"},"expr":{"var":"input"}}`).Steps[0].Body
	freeze := recipeCollectionsV2TestProgram(t, `{"op":"builder_freeze","name":"payload","as":"payload"},{"op":"builder_freeze","name":"groups","as":"groups"}`).Steps[0].Body
	if err := m.exec(begin, 1); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		m.vars["key"] = rovText(fmt.Sprint(i / 2))
		if err := m.exec(add, 1); err != nil {
			t.Fatalf("bounded payload shape stopped at item %d: %v", i, err)
		}
	}
	if err := m.exec(freeze, 1); err != nil {
		t.Fatal("bounded payload freeze", err)
	}
	if len(m.vars["payload"].List) != count || len(m.vars["groups"].List) != count/2 {
		t.Fatal("maximum collection shape lost entries")
	}
	combined := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"payload": m.vars["payload"], "groups": m.vars["groups"]}}
	remaining, visits := recipeOrderedMaxWork, 0
	err := recipeOrderedCheckVisit(combined, 0, &remaining, func(recipeOrderedValue) error { visits++; return nil })
	nodes := recipeOrderedMaxWork - remaining
	// The charge visitor additionally sees object field names. Those visits
	// consume work, while the historical structural node cap counts values.
	if err != nil || nodes != 875003 || visits != 1125005 {
		t.Fatal("maximum shape violates unchanged structural value bound", nodes, visits, err)
	}
	// The v2 builder allowance does not silently enlarge persisted JSON rows.
	remaining = recipeStateHardValueBytes
	if err := recipeResumeValueBudget(combined, 0, &remaining); !errors.Is(err, errRecipeStateBudget) {
		t.Fatal("large transient value bypassed the existing persisted-row bound", err)
	}
	t.Logf("250000 payload items/125000 groups: %d structural nodes, %d charged visits, %d work, %d charged allocated bytes", nodes, visits, m.work, m.streamState.allocatedBytes)
}
