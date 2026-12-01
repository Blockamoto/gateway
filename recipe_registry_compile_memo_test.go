package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

func TestRecipeRegistryCompilationMemoOwnsResults(t *testing.T) {
	raw, err := os.ReadFile("recipes/protocols/ord-inventory-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	d.ID = "memo-inventory-ownership"
	raw, _ = recipeMarshalDocument(d)
	input := append([]byte(nil), raw...)
	first, canonical, err := recipeRegistryCompile(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte(nil), canonical...)
	wantDefinition, _ := json.Marshal(first.Recipe)
	semantic, revision := first.SemanticHash, first.Revision
	first.Recipe.Tables[0].Name = "caller-changed"
	first.Recipe.Ordered[0] = '!'
	canonical[0], raw[0] = '!', '!'
	second, again, err := recipeRegistryCompile(input)
	if err != nil || second.SemanticHash != semantic || second.Revision != revision || !bytes.Equal(again, want) {
		t.Fatal("memo did not retain independent compiled meaning", err)
	}
	encoded, _ := json.Marshal(second.Recipe)
	if !bytes.Equal(encoded, wantDefinition) {
		t.Fatal("returned definition aliases an earlier caller")
	}
	second.SemanticHash = "wrong"
	if _, err = recipeResolveView(second); err == nil {
		t.Fatal("memo accepted a substituted admitted identity")
	}
	d.Source = "bitcoin.counterfeit"
	bad, _ := recipeMarshalDocument(d)
	if _, _, err = recipeRegistryCompile(bad); err == nil {
		t.Fatal("changed source bypassed compilation")
	}
	if _, _, ok := registryCompileMemo.get(recipeStoreHash(bad)); ok {
		t.Fatal("failed compilation was memoized")
	}
}

func TestRecipeRegistryCompilationMemoRetainsDiskFences(t *testing.T) {
	for _, component := range []string{"marker", "head", "receipt", "revision"} {
		t.Run(component, func(t *testing.T) {
			d, err := parseRecipe([]byte(registryRecipe))
			if err != nil {
				t.Fatal(err)
			}
			d.ID = "memo-disk-" + component
			raw, _ := recipeMarshalDocument(d)
			view, canonical, err := recipeRegistryCompile(raw)
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			if _, err = recipeRegistrySave(context.Background(), root, view, canonical, "", ""); err != nil {
				t.Fatal(err)
			}
			a := &app{dataDir: root}
			for i := 0; i < 2; i++ {
				if _, err = a.ResolveSavedRecipe(context.Background(), d.ID, view.Revision, view.SemanticHash); err != nil {
					t.Fatal(err)
				}
			}
			dir, _ := recipeRegistryDir(root, d.ID)
			paths := map[string]string{"marker": filepath.Join(dir, "initialized.json"), "head": filepath.Join(dir, "head.json"), "receipt": filepath.Join(dir, "receipts", view.Revision+".json"), "revision": filepath.Join(dir, "revisions", view.Revision+".json")}
			if component == "receipt" {
				err = os.Remove(paths[component])
			} else {
				err = os.WriteFile(paths[component], []byte(`{"schema":0}`), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = recipeRegistryRead(root, d.ID, view.Revision); err == nil {
				t.Fatal("warm memo masked changed on-disk authority")
			}
			if _, err = a.ResolveSavedRecipe(context.Background(), d.ID, view.Revision, view.SemanticHash); err == nil {
				t.Fatal("resolution ignored changed on-disk authority")
			}
		})
	}
}

func TestRecipeRegistryCompilationMemoBoundedLRU(t *testing.T) {
	m := newRecipeRegistryCompileMemo(2, 6)
	m.put("a", "aaa", "one")
	m.put("b", "bbb", "two")
	if _, _, ok := m.get("a"); !ok {
		t.Fatal("missing entry")
	}
	m.put("c", "ccc", "three")
	if _, _, ok := m.get("b"); ok {
		t.Fatal("least recently used entry retained")
	}
	m.put("oversized", "1234567", "large")
	if _, _, ok := m.get("oversized"); ok {
		t.Fatal("oversized entry retained")
	}
	m.put("a", "a", "replacement")
	if m.bytes != 4 || len(m.entries) != 2 {
		t.Fatal("replacement byte accounting", m.bytes, len(m.entries))
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); key := strconv.Itoa(i); m.put(key, "abc", "meaning"); m.get(key) }(i)
	}
	wg.Wait()
	if m.bytes > 6 || len(m.entries) > 2 || m.order.Len() != len(m.entries) {
		t.Fatal("concurrent memo exceeded its bound")
	}
}

func TestRecipeRegistryCompilationMemoConcurrentOwnership(t *testing.T) {
	d, err := parseRecipe([]byte(registryRecipe))
	if err != nil {
		t.Fatal(err)
	}
	d.ID = "memo-concurrent-ownership"
	raw, _ := recipeMarshalDocument(d)
	view, canonical, err := recipeRegistryCompile(raw)
	if err != nil {
		t.Fatal(err)
	}
	errors := make(chan error, 16)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, encoded, e := recipeRegistryCompile(raw)
			if e != nil || got.SemanticHash != view.SemanticHash || !bytes.Equal(encoded, canonical) {
				errors <- fmt.Errorf("different concurrent meaning: %v", e)
				return
			}
			got.Recipe.Tables[0].Name = "caller-only"
			encoded[0] = '!'
		}()
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	last, encoded, err := recipeRegistryCompile(raw)
	if err != nil || last.Recipe.Tables[0].Name == "caller-only" || !bytes.Equal(encoded, canonical) {
		t.Fatal("shared mutable compilation result", err)
	}
}
