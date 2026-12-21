package main

import (
	"./internal/fieldhost"
	"encoding/json"
	"errors"
	"fmt"
)

func (v fieldRunView) approvalKey(root string) string {
	key := []string{root, v.Store, v.ID}
	for _, r := range v.Tracks {
		if r.Formula != "" {
			key = append(key, indexDigest(r.fieldRunTrack))
		}
	}
	return indexDigest(key)
}

// Browser drafts stay in that browser. Only the selected, isolated recipe
// crosses this boundary. Even authenticated plans must be compiled, checked
// for exact fingerprint equality and sandboxed again on each new worker.
func (v *fieldRunView) bindBooks(q fieldRunRequest) error {
	requested := map[string]bool{}
	for _, t := range q.Tracks {
		if t.Formula != "" {
			requested[t.ID] = true
		}
	}
	if len(requested) != len(q.Books) {
		return errors.New("verify every selected formula before starting")
	}
	plans := map[string]string{}
	for _, t := range v.Tracks {
		if t.Formula == "" {
			continue
		}
		value := v.books[t.ID]
		if requested[t.ID] {
			value = q.Books[t.ID]
		}
		var p struct {
			Data struct {
				Format      string
				Runtime     string
				Fingerprint string
			}
		}
		raw := []byte(value)
		if len(raw) == 0 || len(raw) > 2<<20 || recipeValidateJSON(raw) != nil || json.Unmarshal(raw, &p) != nil ||
			p.Data.Format != "gateway.table/1" || p.Data.Runtime != "quickjs-wasm-0.32.0/table-js-1" || p.Data.Fingerprint != t.Formula {
			return fmt.Errorf("review the current Table recipe and dependencies")
		}
		plans[t.ID] = value
	}
	v.books = plans
	return nil
}
func (v *fieldRunView) restoreBooks(root string, approval []byte) error {
	if len(approval) > 0 {
		raw, e := fieldhost.Protect(approval, v.approvalKey(root), true)
		if e != nil {
			return e
		}
		if json.Unmarshal(raw, &v.books) != nil {
			return errors.New("could not verify the approved formulas. Review Table")
		}
	}
	return v.bindBooks(fieldRunRequest{})
}
