package main

// Copies use exactly the same writers as reviewed tracks. Bind a complete,
// immutable recipe revision before starting the worker. No workspace path,
// track title or program supplied by the browser is a storage path.
import (
	"./internal/updateapply"
	"bytes"
	"context"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	copyDirectory       = "recipes-v1"
	copyDefinitions     = "definitions"
	maxStreamDefinition = 128 << 10
	maxSavedStreams     = 512
)

type streamManifest struct {
	Contract   string           `json:"contract"`
	ID         string           `json:"id"`
	Revision   string           `json:"revision"`
	Definition streamDefinition `json:"definition"`
}
type streamCard struct {
	Options []indexOption `json:"options,omitempty"`
	streamManifest
	Stateful bool   `json:"stateful"`
	KeyType  string `json:"key_type,omitempty"`
	Reviewed bool   `json:"reviewed"`
	Path     string `json:"path"`
}

func (p tableStorePin) programRoot() string {
	return filepath.Join(p.path, p.namespace, tableFieldDirectory)
}

// Keep every bit of the revision while leaving room for segment names on
// Windows. Use one case throughout, including on case-insensitive volumes.
func revisionFolder(rev string) string {
	b, e := hex.DecodeString(rev)
	if e != nil || len(b) != 32 {
		panic("invalid compiled index revision")
	}
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

func (p tableStorePin) indexDataRoot(id string) string {
	root := p.programRoot()
	if prog := p.programs[id]; prog != nil {
		return filepath.Join(root, copyDirectory, revisionFolder(prog.hash))
	}
	return root
}
func (p tableStorePin) coinSlot() *tableStateSlot {
	if p.legacyTransactions && p.customState() != nil {
		return &p.app.recipeOutputs
	}
	return &p.app.currentOutputs
}
func (p tableStorePin) definitionsRoot() string {
	return filepath.Join(p.programRoot(), copyDirectory, copyDefinitions)
}
func (prog *indexProgram) manifest() streamManifest {
	return streamManifest{indexV1Contract, prog.id, prog.hash, prog.definition}
}
func (prog *indexProgram) card(reviewed bool) streamCard {
	var p tableStorePin
	if !reviewed {
		p.programs = indexBindings{prog.id: prog}
	}
	path := statePath(p)
	if prog.id == timelineColumns {
		path = p.rangesRoot()
	} else if isLocator(prog.id) {
		path = locatorPath(p, prog.id, "")
		if p.packedLocator(prog.id) {
			path = p.rangesRoot()
		}
	}
	c := streamCard{Options: prog.options, streamManifest: prog.manifest(), Reviewed: reviewed, Stateful: prog.stateful(), Path: filepath.ToSlash(filepath.Join(timelineNamespace, path))}
	if prog.keyed != nil {
		c.KeyType = "number"
		if prog.keyed.width == 36 {
			c.KeyType = "outpoint"
		}
	}
	return c
}

func (p tableStorePin) loadProgram(rev string) (*indexProgram, error) {
	if !recipeStoreHashValid(rev) {
		return nil, errors.New("select a saved index revision")
	}
	path := filepath.Join(p.definitionsRoot(), rev+".json")
	raw, e := recipeStoreReadBounded(path, maxStreamDefinition)
	if e != nil {
		return nil, e
	}
	var m streamManifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if recipeValidateJSON(raw) != nil || dec.Decode(&m) != nil || m.Revision != rev {
		return nil, errors.New("the saved index definition has changed")
	}
	if m.Contract != indexV1Contract {
		return nil, errors.New("this index requires a different reader contract. Its saved data has been preserved")
	}
	prog, e := compileIndex(m.Definition)
	if e != nil || prog.hash != rev || prog.id != m.ID {
		return nil, errors.New("the saved index no longer matches its revision")
	}
	return prog, nil
}

// Catalogs are bounded. A single damaged copy is reported separately and
// cannot suppress the reviewed definitions or obstruct the live job.
func (p tableStorePin) programIDs() ([]string, error) {
	path := p.definitionsRoot()
	if e := updateapply.CheckPath(path); e != nil {
		return nil, e
	}
	root, e := os.Open(path)
	if os.IsNotExist(e) {
		return []string{}, nil
	}
	if e != nil {
		return nil, e
	}
	defer root.Close()
	list, e := root.ReadDir(maxSavedStreams + 1)
	if e != nil && e != io.EOF {
		return nil, e
	}
	if len(list) > maxSavedStreams {
		return nil, fmt.Errorf("too many saved recipes. The limit is %d", maxSavedStreams)
	}
	ids := []string{}
	for _, entry := range list {
		if id, ok := strings.CutSuffix(entry.Name(), ".json"); ok && recipeStoreHashValid(id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}
func (p tableStorePin) saveProgram(ctx context.Context, prog *indexProgram) error {
	if e := p.writable(); e != nil {
		return e
	}
	// A byte-for-byte copy is allowed, and is still in its own namespace.
	if _, e := p.loadProgram(prog.hash); e == nil {
		return nil
	} else if !os.IsNotExist(e) {
		return e
	}
	ids, e := p.programIDs()
	if e != nil {
		return e
	}
	if len(ids) >= maxSavedStreams {
		return fmt.Errorf("at most %d saved revisions per Table folder", maxSavedStreams)
	}
	raw, e := json.Marshal(prog.manifest())
	if e != nil || len(raw) > maxStreamDefinition {
		return errors.New("reduce this recipe to 128 KiB")
	}
	if e = p.save(ctx, filepath.Join(p.definitionsRoot(), prog.hash+".json"), raw); e != nil {
		return e
	}
	_, e = p.loadProgram(prog.hash)
	return e
}
func (p *tableStorePin) bindProgram(id, rev string) error {
	prog, e := p.loadProgram(rev)
	if e != nil {
		return fmt.Errorf("reopen the saved recipe: %w", e)
	}
	if prog.id != id {
		return errors.New("the selected recipe uses another type of storage")
	}
	if p.programs == nil {
		p.programs = indexBindings{}
	}
	if prog.stateful() && p.customState() != nil {
		return errors.New("one custom state can run at a time. Stop the other state recipe first")
	}
	if p.programs[id] != nil {
		return errors.New("choose one revision of each storage type per run")
	}
	p.programs[id] = prog
	return nil
}
