package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"./internal/updateapply"
)

// The catalogue is a reference, never evidence that a user ran an index.
// Keep it frozen even where the current build has replacement definitions.
type migration079Inventory struct {
	CatalogueRevision              string
	Catalogue                      []migration079Definition
	RegistryStatus, RegistrySHA256 string
	RegistryRevision               uint64
	DraftCount                     int
	Registered                     []migration079Definition
	Observed                       []migration079Observed
}
type migration079Definition struct {
	ID           string
	Dependencies []string
	Bitmap       *migration079Profile `json:",omitempty"`
}
type migration079Profile struct {
	Kind, Label, Schema, ProfileHash          string
	StartHeight                               int64
	ConfigurationRevision                     uint64
	Answers                                   map[string]int
	ProducerID, ProducerHash, AttachedChainID string
}
type migration079Observed struct {
	ID, Path, Status string
	HeadSHA256       string            `json:",omitempty"`
	Checkpoint       *migration079Head `json:",omitempty"`
}
type migration079Head struct {
	Height                                                 int64
	Commitment, RuleHash, BlockHash, DependencyFingerprint string
	MatchesHeader                                          bool
}

func migration079Bitmap(i bitmapProfileInstance) migration079Definition {
	d := migration079Definition{ID: i.ID, Bitmap: &migration079Profile{
		Kind: i.Kind, Label: i.Label, Schema: i.Profile.FingerprintSchema, ProfileHash: i.ProfileHash,
		StartHeight: i.StartHeight, ConfigurationRevision: bitmapEffectiveConfigurationRevision(i), Answers: i.Rules,
		ProducerID: i.DistrictInstance, ProducerHash: i.DistrictProfileHash, AttachedChainID: i.ChainInstance,
	}}
	if i.DistrictInstance != "" {
		d.Dependencies = append(d.Dependencies, i.DistrictInstance)
	}
	if i.Kind != "chain" {
		d.Dependencies = append(d.Dependencies, "blocks")
	}
	return d
}

func migration079Catalogue() ([]migration079Definition, error) {
	var out []migration079Definition
	add := func(id string, deps ...string) { out = append(out, migration079Definition{ID: id, Dependencies: deps}) }
	add("headers")
	add("blocks", "headers")
	for _, id := range []string{"tx-locator", "txo-spender", "utxo-state", "address-history", "sat-state", "inscriptions"} {
		add(id, "blocks")
	}
	add("address-state", "utxo-state")
	add("satline", "tx-locator", "txo-spender", "blocks")
	add("bitmap", "inscriptions")
	add("bitmap-compatibility", "bitmap")
	add("inscription-tx-locator", "inscriptions")
	add("inscription-numbering", "inscriptions")
	for _, id := range []string{"bitmap-districts", "bitmap-parcels", "bitmap-chain",
		"bitmap-districts-standard-v1", "bitmap-parcels-standard-v1", "bitmap-parcels-standard-v1-replay",
		"bitmap-districts-canonical", "bitmap-parcels-canonical", "bitmap-districts-canonical-v2", "bitmap-parcels-canonical-v2",
		"bitmap-district-chain-dev-v1", "bitmap-parcel-chain-dev-v1"} {
		i, err := bitmapResolvedInstance(context.Background(), "", id)
		if err != nil {
			return nil, err
		}
		out = append(out, migration079Bitmap(i))
	}
	return out, nil
}

// Inspect only validated, local metadata. A named registry can exist without
// any saved results. A folder can survive deletion of its profile.
func migration079Inspect(root string, headers []byte) (*migration079Inventory, error) {
	catalogue, err := migration079Catalogue()
	if err != nil {
		return nil, err
	}
	r := &migration079Inventory{CatalogueRevision: "60a085a", Catalogue: catalogue, RegistryStatus: "absent"}
	path := bitmapProfilePath(root)
	if err = updateapply.CheckPath(path); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || info.Size() > 16<<20 {
			return nil, fmt.Errorf("unsupported Bitmap registry file")
		}
		data, err := recipeStoreReadBounded(path, 16<<20)
		if err != nil {
			return nil, err
		}
		r.RegistrySHA256 = recipeStoreHash(data)
		doc, err := bitmapReadProfileDocument(context.Background(), root)
		if err != nil {
			// A damaged optional registry must not authorize any identities.
			r.RegistryStatus = "invalid or unsupported"
		} else {
			r.RegistryStatus = "validated"
			r.RegistryRevision = doc.Revision
			r.DraftCount = len(doc.Drafts)
			for _, i := range doc.Instances {
				r.Registered = append(r.Registered, migration079Bitmap(i))
			}
		}
		again, err := recipeStoreReadBounded(path, 16<<20)
		if err != nil || recipeStoreHash(again) != r.RegistrySHA256 {
			return nil, fmt.Errorf("Bitmap registry changed during inventory")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	definitions := map[string]migration079Definition{}
	for _, group := range [][]migration079Definition{r.Catalogue, r.Registered} {
		for _, d := range group {
			definitions[d.ID] = d
		}
	}
	base := filepath.Join(root, "indexes", "bitmap-development-v1")
	if err := updateapply.CheckPath(base); err != nil {
		return nil, err
	}
	names, err := os.ReadDir(base)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, file := range names {
		id := file.Name()
		if _, ok := definitions[id]; !ok && bitmapCustomConsumerID(id) {
			if len(definitions) > 4096 {
				return nil, fmt.Errorf("too many Bitmap instance folders")
			}
			definitions[id] = migration079Definition{ID: id}
		}
	}
	for id, d := range definitions {
		dir := filepath.Join(root, "indexes", id)
		switch {
		case id == "headers":
			dir = filepath.Join(root, "headers")
		case d.Bitmap != nil || bitmapCustomConsumerID(id):
			dir = bitmapDevelopmentDir(root, id)
		}
		if err := updateapply.CheckPath(dir); err != nil {
			return nil, err
		}
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("expected directory for %s", id)
		}
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return nil, err
		}
		o := migration079Observed{ID: id, Path: filepath.ToSlash(rel), Status: "folder only"}
		switch {
		case id == "headers" || id == "blocks":
			o.Status = "see verified evidence"
		case d.Bitmap == nil && bitmapCustomConsumerID(id):
			o.Status = "unregistered folder"
		default:
			if err := migration079ReadHead(dir, d, headers, &o); err != nil {
				return nil, err
			}
		}
		r.Observed = append(r.Observed, o)
	}
	sort.Slice(r.Observed, func(i, j int) bool { return r.Observed[i].ID < r.Observed[j].ID })
	return r, nil
}

func migration079ReadHead(dir string, d migration079Definition, headers []byte, o *migration079Observed) error {
	path := filepath.Join(dir, "head.json")
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	o.Status = "head unavailable or unsupported"
	if !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return nil
	}
	raw, err := recipeStoreReadBounded(path, 16<<20)
	if err != nil {
		return err
	}
	o.HeadSHA256 = recipeStoreHash(raw)
	var pointer struct{ Commitment string }
	if json.Unmarshal(raw, &pointer) != nil || !recipeStoreHashValid(pointer.Commitment) {
		return nil
	}
	var h migration079Head
	if d.Bitmap != nil {
		// Read only the commitment metadata. Opening the live Bitmap store
		// would also follow state-tree page references and recovery paths.
		file := filepath.Join(dir, "commits", pointer.Commitment[:2], pointer.Commitment+".json")
		if err := updateapply.CheckPath(file); err != nil {
			return err
		}
		stat, err := os.Lstat(file)
		if err != nil || !stat.Mode().IsRegular() || stat.Size() > 16<<20 {
			return nil
		}
		data, err := recipeStoreReadBounded(file, 16<<20)
		var head bitmapDevelopmentHead
		if err != nil || json.Unmarshal(data, &head) != nil || head.Schema != 1 || head.Index != d.ID ||
			head.Commitment != pointer.Commitment || bitmapDevelopmentDigest(head) != head.Commitment ||
			head.ProfileHash != d.Bitmap.ProfileHash || bitmapProfileHash(head.Profile) != head.ProfileHash ||
			head.SegmentStart < 0 || head.Height < head.SegmentStart || !recipeStoreHashValid(head.BlockHash) ||
			head.LastBlock.Height != head.Height || head.LastBlock.BlockHash != head.BlockHash ||
			!head.LastBlock.BlockEvaluated || !head.LastBlock.CompleteScope ||
			(head.DistrictInstance != "" && head.DistrictInstance != d.Bitmap.ProducerID) ||
			(head.DependencyCommitment != "" && !recipeStoreHashValid(head.DependencyCommitment)) {
			return nil
		}
		h = migration079Head{Height: head.Height, Commitment: head.Commitment, RuleHash: head.ProfileHash, BlockHash: head.BlockHash, DependencyFingerprint: head.DependencyCommitment}
	} else {
		file := filepath.Join(dir, "commits", pointer.Commitment+".json")
		if err := updateapply.CheckPath(file); err != nil {
			return err
		}
		stat, err := os.Lstat(file)
		if err != nil || !stat.Mode().IsRegular() || stat.Size() > 64<<20 {
			return nil
		}
		data, err := recipeStoreReadBounded(file, 64<<20)
		var batch struct{ Checkpoint indexCheckpoint }
		if err != nil || json.Unmarshal(data, &batch) != nil {
			return nil
		}
		c := batch.Checkpoint
		if c.Schema != 1 || c.Network != "bitcoin-mainnet" || c.Definition != d.ID || c.Commitment != pointer.Commitment ||
			checkpointHash(c) != c.Commitment || !recipeStoreHashValid(c.RuleHash) || !recipeStoreHashValid(c.BlockHash) || c.From < 0 || c.Height < c.From || (c.DependencyFingerprint != "" && !recipeStoreHashValid(c.DependencyFingerprint)) {
			return nil
		}
		h = migration079Head{Height: c.Height, Commitment: c.Commitment, RuleHash: c.RuleHash, BlockHash: c.BlockHash, DependencyFingerprint: c.DependencyFingerprint}
	}
	if h.Height >= 0 && h.Height < int64(len(headers)/80) {
		hash := hash256(headers[h.Height*80 : h.Height*80+80])
		h.MatchesHeader = reverseHex(hash[:]) == h.BlockHash
	}
	o.Status = "checkpoint identity only"
	o.Checkpoint = &h
	return nil
}
