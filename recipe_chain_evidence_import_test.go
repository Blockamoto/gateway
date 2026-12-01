package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func recipeChainImportProgram(t *testing.T, id, key string) *recipeProgram {
	t.Helper()
	d := recipeTablesTestProgram(t, id, 1, true).definition
	for _, binding := range recipeTablePointLookupBindings() {
		if binding.Source == recipeChainEvidenceSource && binding.Provider == "retained-raw" {
			d.Lookups = []recipeSourceLookup{binding}
			break
		}
	}
	if len(d.Lookups) != 1 {
		t.Fatal("installed chain evidence binding missing")
	}
	d.Source, d.ExecutionProfile = recipeBitcoinEventsSource, recipeOrderedStreamingProfile
	program := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: []recipeOrderedInstruction{
		{Op: "read", Name: "evidence", Table: d.Lookups[0].Name, Key: roLit(rovText(key))},
		{Op: "put", Table: "counts", Key: roLit(rovText("evidence")), Expr: roVar("evidence")},
	}}}}
	d.Ordered, _ = recipeOrderedProgramJSON(program)
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func recipeChainImportReader(t *testing.T, a *app, p *recipeProgram, block blockView) *recipeTablePointLookups {
	t.Helper()
	owned, err := recipeOrderedSourceFromBlock(context.Background(), block)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := newRecipeTablePointLookups(a, p.definition, owned)
	if err != nil {
		t.Fatal(err)
	}
	return reader
}

func recipeChainImportSet(a *app, reader *recipeTablePointLookups) *recipeTableDependencySet {
	return &recipeTableDependencySet{a: a, sources: map[string]*recipeTableDependencySource{}, lookups: reader}
}

func recipeChainImportWriteHeader(t *testing.T, a *app, height int64, header []byte) {
	t.Helper()
	file, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt(header, height*80)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
}

func TestRecipeChainEvidenceCheckedDemandOwnsRawWithoutPrefix(t *testing.T) {
	ctx := context.Background()
	a, blocks := runTestApp(t), recipeCoordinatorSource(t)
	key := "tx/1/" + blocks[1].Hash + "/0"
	d := recipeChainImportProgram(t, "chain-checked-demand", key).definition
	d.Lookups = []recipeSourceLookup{recipeChainEvidenceCheckedDemandBinding080()}
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	reader := recipeChainImportReader(t, a, p, blocks[1])
	transport, err := reader.chainTransport(ctx, d.Lookups[0])
	if err != nil {
		t.Fatal(err)
	}
	backend := transport.resolver.backend.(*recipeChainEvidenceLazyBackend)
	if err = backend.prepare(); err != nil {
		t.Fatal("on-demand evidence incorrectly required a historical producer prefix", err)
	}
	if len(reader.parentSources) != 0 || backend.capture == nil || backend.capture.ctx.Value(parcelEvidenceReadKey079{}) != true || backend.capture.ctx.Value(indexLocatorReadOnlyKey{}) != true {
		t.Fatal("on-demand source lost read-only scope or borrowed a prefix route")
	}
	value, err := reader.read(ctx, d.Lookups[0], key)
	if err != nil || value.Object["txid"].Text != blocks[1].Transactions[0].TxID || !value.Object["coinbase"].Bool {
		t.Fatal("on-demand raw metadata", value, err)
	}
	result := reader.chainFacts[recipeParentPointCacheKey(d.Lookups[0], key)]
	if len(result.Blobs) != 2 || len(result.Evidence) != 1 || result.Evidence[0].BlockHash != blocks[1].Hash {
		t.Fatal("on-demand raw facts were not owned", result.Evidence, result.Blobs)
	}
	header, err := a.readSelectedHeader(1)
	if err != nil {
		t.Fatal(err)
	}
	changed := append([]byte(nil), header...)
	changed[79] ^= 1
	recipeChainImportWriteHeader(t, a, 1, changed)
	if err = reader.recheckChainEvidenceAnchor(ctx, d.Lookups[0], "anchor/1/"+blocks[1].Hash); err == nil {
		t.Fatal("on-demand cached metadata survived a replaced selected anchor")
	}
}

func TestRecipeChainEvidenceImportAnchorCacheRechecksAndCancellation(t *testing.T) {
	ctx := context.Background()
	a, blocks := runTestApp(t), recipeCoordinatorSource(t)
	key := "anchor/0/" + blocks[0].Hash
	p := recipeChainImportProgram(t, "chain-import-anchor", key)
	reader := recipeChainImportReader(t, a, p, blocks[1])
	g, err := openRecipeTablesGeneration(a.dataDir, p)
	if err != nil {
		t.Fatal(err)
	}
	if err = g.create(ctx); err != nil {
		t.Fatal(err)
	}
	edit := newRecipeTablesEdit(ctx, g.profileRoot, "", p.definition.Tables)
	defer edit.AbortOrdered()
	imports := newRecipeTablesImportState(ctx, g.profileRoot, "", edit, recipeChainImportSet(a, reader))
	defer imports.AbortOrdered()
	stateKey := recipeStateKey{Table: p.definition.Lookups[0].Name, Key: key}
	want, err := imports.ReadOrdered(ctx, stateKey)
	if err != nil || want.Kind != "object" || !want.Object["ok"].Bool {
		t.Fatal("selected anchor unavailable", want, err)
	}
	root, err := imports.facts.flush()
	if err != nil || root == "" {
		t.Fatal("owned import root", root, err)
	}
	header, err := a.readSelectedHeader(0)
	if err != nil {
		t.Fatal(err)
	}
	defer recipeChainImportWriteHeader(t, a, 0, header)
	changed := append([]byte{}, header...)
	changed[79] ^= 1
	recipeChainImportWriteHeader(t, a, 0, changed)
	if value, err := imports.ReadOrdered(ctx, stateKey); err == nil || value.Kind != "" {
		t.Fatal("memory cache reused a replaced anchor", value, err)
	}
	reopenedReader := recipeChainImportReader(t, a, p, blocks[1])
	reopenedEdit := newRecipeTablesEdit(ctx, g.profileRoot, "", p.definition.Tables)
	defer reopenedEdit.AbortOrdered()
	reopened := newRecipeTablesImportState(ctx, g.profileRoot, root, reopenedEdit, recipeChainImportSet(a, reopenedReader))
	defer reopened.AbortOrdered()
	if value, err := reopened.ReadOrdered(ctx, stateKey); err == nil || value.Kind != "" {
		t.Fatal("persisted import reused a replaced anchor", value, err)
	}
	recipeChainImportWriteHeader(t, a, 0, header)
	if value, err := reopened.ReadOrdered(ctx, stateKey); err != nil || !reflect.DeepEqual(value, want) {
		t.Fatal("valid reopened anchor changed", value, want, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := reopened.ReadOrdered(canceled, stateKey); !errors.Is(err, context.Canceled) {
		t.Fatal("cached anchor ignored cancellation", err)
	}
}

func TestRecipeChainEvidenceImportPublicationFence(t *testing.T) {
	ctx := context.Background()
	a, blocks := runTestApp(t), recipeCoordinatorSource(t)
	p := recipeChainImportProgram(t, "chain-import-fence", "anchor/0/"+blocks[0].Hash)
	g, err := openRecipeTablesGeneration(a.dataDir, p)
	if err != nil {
		t.Fatal(err)
	}
	if err = g.create(ctx); err != nil {
		t.Fatal(err)
	}
	set := recipeChainImportSet(a, recipeChainImportReader(t, a, p, blocks[1]))
	before, _ := os.ReadFile(g.path("table-head.json"))
	header, err := a.readSelectedHeader(0)
	if err != nil {
		t.Fatal(err)
	}
	defer recipeChainImportWriteHeader(t, a, 0, header)
	changed := append([]byte{}, header...)
	changed[79] ^= 1
	err = g.apply(context.WithValue(ctx, recipeTableDependenciesKey{}, set), blocks[1], func(publish func() error) error {
		recipeChainImportWriteHeader(t, a, 0, changed)
		if err := set.checkRegistryLocked(ctx); err != nil {
			return err
		}
		return publish()
	})
	if err == nil {
		t.Fatal("replaced chain evidence anchor published")
	}
	after, _ := os.ReadFile(g.path("table-head.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("failed chain evidence fence changed child head")
	}
}

func TestRecipeChainEvidenceImportOwnsRawAndReopensWithoutProducer(t *testing.T) {
	ctx := context.Background()
	a, blocks := runTestApp(t), recipeCoordinatorSource(t)
	if _, err := retainVerifiedRawBlock(ctx, a.dataDir, blocks[0], nil); err != nil {
		t.Fatal(err)
	}
	key := "block/0/" + blocks[0].Hash
	p := recipeChainImportProgram(t, "chain-import-raw", key)
	g, err := openRecipeTablesGeneration(a.dataDir, p)
	if err != nil {
		t.Fatal(err)
	}
	if err = g.create(ctx); err != nil {
		t.Fatal(err)
	}
	reader := recipeChainImportReader(t, a, p, blocks[1])
	set := recipeChainImportSet(a, reader)
	if err = g.apply(context.WithValue(ctx, recipeTableDependenciesKey{}, set), blocks[1], orderedGenerationTestGuard); err != nil {
		t.Fatal(err)
	}
	_, point, err := g.snapshot(ctx)
	if err != nil || point.Imports == "" {
		t.Fatal("missing durable chain imports", point, err)
	}
	var fact recipeImportedFact
	var factKey string
	var factRef recipeImportedFactRef
	if err = recipeTablesTree(ctx, g.path("pages"), point.Imports).walk(func(kv ordinalKV) error {
		if factKey != "" {
			return fmt.Errorf("one chain key created multiple imports")
		}
		factKey = kv.Key
		if err := json.Unmarshal(kv.Value, &factRef); err != nil {
			return err
		}
		var err error
		fact, err = recipeReadImportedFact(ctx, g.profileRoot, kv.Key, factRef)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var rawBlob recipeSourceBlob
	for _, blob := range fact.Blobs {
		if blob.Role == "block" {
			rawBlob = blob
		}
	}
	if rawBlob.Hash == "" || !fact.Value.Object["ok"].Bool {
		t.Fatal("raw evidence was not owned", fact)
	}
	// This new acquisition profile has only the same selected headers; the
	// imported fact must reopen using the child's immutable evidence copies.
	unavailable := &app{dataDir: t.TempDir(), headersPath: a.headersPath, settings: a.settings, status: a.getStatus(), cacheIndex: newCacheIndex(), coverage: newCoverageState()}
	unavailable.settings.NetworkDisabled, unavailable.settings.CoreDisabled, unavailable.settings.CoreMountDisabled = true, true, true
	reopenedReader := recipeChainImportReader(t, unavailable, p, blocks[1])
	edit := newRecipeTablesEdit(ctx, g.profileRoot, point.Root, p.definition.Tables, point.BlobPins)
	defer edit.AbortOrdered()
	imports := newRecipeTablesImportState(ctx, g.profileRoot, point.Imports, edit, recipeChainImportSet(unavailable, reopenedReader))
	defer imports.AbortOrdered()
	got, err := imports.ReadOrdered(ctx, recipeStateKey{Table: p.definition.Lookups[0].Name, Key: key})
	if err != nil || !reflect.DeepEqual(got, fact.Value) {
		t.Fatal("owned chain fact still requires producer", got, fact.Value, err)
	}
	good, err := os.ReadFile(recipeSourceBlobPath(g.profileRoot, rawBlob.Hash))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(recipeSourceBlobPath(g.profileRoot, rawBlob.Hash), append(good, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = recipeReadImportedFact(ctx, g.profileRoot, factKey, factRef); err == nil {
		t.Fatal("corrupt owned raw evidence was accepted")
	}
	if err = os.WriteFile(recipeSourceBlobPath(g.profileRoot, rawBlob.Hash), good, 0600); err != nil {
		t.Fatal(err)
	}
	// Removing every blob must invoke the validator too; a checksum-valid fact
	// alone cannot replace its raw evidence and exact binding receipt.
	missing := fact
	missing.Blobs = nil
	if err = recipeCheckChainEvidenceBlobs(ctx, g.profileRoot, missing, nil); err == nil {
		t.Fatal("zero-blob chain fact acquired authority")
	}
	changed := fact
	changed.Value, err = recipeTablesCloneValue(fact.Value)
	if err != nil {
		t.Fatal(err)
	}
	changed.Value.Object["unreviewed"] = rovText(strings.Repeat("x", 2))
	if err = recipeCheckChainEvidenceBlobs(ctx, g.profileRoot, changed, nil); err == nil {
		t.Fatal("receipt failed to bind exact typed fact value")
	}
}
