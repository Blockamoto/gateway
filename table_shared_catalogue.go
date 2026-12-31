package main

import (
	"fmt"
	"slices"
	"strings"
)

// The logical owner of a section is independent of the file that contains
// it. Reviewed roles use their track ID. A private copy also carries its
// complete immutable recipe revision. No recipe text becomes a file name.
type historyOwner struct {
	Recipe string `json:",omitempty"`
	Head   locatorHead
}

func (p tableStorePin) packedLocator(id string) bool {
	return !p.legacyTransactions && isLocator(id)
}

func (p tableStorePin) revisionFor(id string) string {
	if x := p.programs[id]; x != nil {
		return x.hash
	}
	return ""
}

func (b *transactionsBook) lookup(id, recipe string) locatorHead {
	if id == locatorSpenders && recipe == "" {
		return b.Spends
	}
	for i := range b.Lookups {
		x := &b.Lookups[i]
		if x.Head.ID == id && x.Recipe == recipe {
			return x.Head
		}
	}
	h := locatorHead{Version: locatorFormat, ID: id}
	h.Revision = h.digest()
	return h
}

func (b *transactionsBook) putLookup(h locatorHead, recipe string) {
	if h.ID == locatorSpenders && recipe == "" {
		b.Spends = h
		return
	}
	for i := range b.Lookups {
		x := &b.Lookups[i]
		if x.Head.ID == h.ID && x.Recipe == recipe {
			if len(h.Pieces) == 0 && len(h.Runs) == 0 {
				b.Lookups = slices.Delete(b.Lookups, i, i+1)
			} else {
				x.Head = h
			}
			return
		}
	}
	if len(h.Pieces) != 0 || len(h.Runs) != 0 {
		b.Lookups = append(b.Lookups, historyOwner{recipe, h})
		slices.SortFunc(b.Lookups, func(a, b historyOwner) int {
			if c := strings.Compare(a.Head.ID, b.Head.ID); c != 0 {
				return c
			}
			return strings.Compare(a.Recipe, b.Recipe)
		})
	}
}

// Each locator uses an independent, immutable section ID even when another
// recipe writes identical results. Shared column blobs are content-addressed
// separately. Never let reclamation of one lookup release another owner's key.
func (b *transactionsBook) locatorSections() (map[string]bool, error) {
	used := make(map[string]bool)
	add := func(h locatorHead) error {
		for _, set := range [][]locatorPiece{h.Pieces, h.Runs} {
			for _, r := range set {
				if used[r.Name] {
					return fmt.Errorf("shared index contains a duplicate section: %w", errLocatorDamage)
				}
				used[r.Name] = true
			}
		}
		return nil
	}
	if err := add(b.Spends); err != nil {
		return nil, err
	}
	for _, o := range b.Lookups {
		if err := add(o.Head); err != nil {
			return nil, err
		}
	}
	return used, nil
}

func (b *transactionsBook) validLookups() bool {
	if len(b.Lookups) > maxSavedStreams+len(locatorIDs) {
		return false
	}
	prev := ""
	for _, o := range b.Lookups {
		key := o.Head.ID + "@" + o.Recipe
		if key <= prev || len(o.Head.Pieces) == 0 || !o.Head.valid() ||
			o.Head.ID == locatorSpenders && o.Recipe == "" || o.Recipe != "" && !recipeStoreHashValid(o.Recipe) {
			return false
		}
		prev = key
	}
	_, err := b.locatorSections()
	return err == nil
}

func locatorRole(id string) byte {
	switch id {
	case locatorSpenders:
		return outputSpend
	case locatorTransactions:
		return 0x10
	case locatorInputs:
		return 0x20
	case locatorOutputs:
		return 0x40
	}
	return 0
}
