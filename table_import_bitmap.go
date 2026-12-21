package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A historical outcome is an observation under its recorded rule set. In
// particular a saved winner, a selected-chain replay and an unresolved parent
// are different things. Import never runs an old evaluator or promotes
// presumed winners into a current Table calculation.
func (j *import079Job) convertBitmap() error {
	if err := j.detachedReplays(); err != nil {
		return err
	}
	registry, e := bitmapReadProfileDocument(j.ctx, j.source)
	if e != nil {
		return e
	}
	found := map[string]bool{}
	profiles := func(i bitmapProfileInstance) error {
		if found[i.ID] && !i.Draft {
			return nil
		}
		if !i.Draft {
			found[i.ID] = true
		}
		w := j.writer("bitmap_profiles", "Bitmap profiles", "Original interpretations and rule answers as inert data. Each generation stays separate.", "instance label kind rules_hash start_height district_instance district_hash draft classification profile rule_answers", "instance")
		return w.row(i.ID, i.Label, i.Kind, i.ProfileHash, i.StartHeight, i.DistrictInstance, i.DistrictProfileHash, i.Draft, i.Classification, i.Profile, i.Rules)
	}
	for _, i := range append(registry.Instances, registry.Drafts...) {
		if e = profiles(i); e != nil {
			return e
		}
	}
	dir := filepath.Join(j.source, "indexes", "bitmap-development-v1")
	entries, e := os.ReadDir(dir)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, entry := range entries {
		id := entry.Name()
		if !entry.IsDir() || id == "parent-evidence" {
			continue
		}
		if !bitmapConsumerID(id) || id == bitmapReplayParcelID {
			j.note("Unmapped Bitmap generation remains at source: " + id)
			continue
		}
		i, err := bitmapResolvedInstance(j.ctx, j.source, id)
		if err != nil {
			return err
		}
		if err = profiles(i); err != nil {
			return err
		}
		if e = j.event("Check Bitmap", i.Label, 0, -1); e != nil {
			return e
		}
		h, err := readBitmapDevelopmentHead(j.ctx, j.source, id)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		if h != nil {
			if err = j.bitmapCheckpoint(i, h); err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
		}
		pending, err := readBitmapPending(j.ctx, j.source, id, h)
		if err != nil {
			return err
		}
		if pending != nil {
			if e = j.anchor(pending.Height, pending.BlockHash); e != nil {
				return e
			}
			for _, r := range pending.Candidates {
				if r.RevealHeight != pending.Height || r.RevealHash != pending.BlockHash {
					return fmt.Errorf("pending Bitmap record attached to wrong block")
				}
				if e = j.bitmapRow(i, r, true, pending.Note); e != nil {
					return e
				}
			}
			if e = j.stateCheckpoint("pending · "+id, pending.Height, pending.BlockHash, pending.Digest, len(pending.Candidates), nil, pending.Note); e != nil {
				return e
			}
		}
		if id == bitmapReplayParcelLegacyID {
			if err = j.bitmapDiscovery(i); err != nil {
				return err
			}
		}
	}
	return nil
}
func (j *import079Job) bitmapCheckpoint(i bitmapProfileInstance, h *bitmapDevelopmentHead) error {
	if e := j.anchor(h.Height, h.BlockHash); e != nil {
		return e
	}
	if h.SegmentStart < 0 || h.Height < h.SegmentStart {
		return fmt.Errorf("invalid Bitmap segment")
	}
	if h.Height > h.SegmentStart {
		if e := j.anchor(h.Height-1, h.PreviousBlockHash); e != nil {
			return e
		}
	}
	dir := filepath.Join(bitmapDevelopmentDir(j.source, i.ID), "pages")
	tree := func(root string) *ordinalTree { return newOrdinalTree(dir, root).withContext(j.ctx) }
	blocks := tree(h.BlockRoot)
	candidates := tree(h.CandidateRoot)
	winners := tree(h.WinnerRoot)
	targets := tree(h.TargetRoot)
	var total, win uint64
	if i.Kind != "chain" {
		err := import079Walk(candidates, func(k ordinalKV) error {
			var c bitmapDevelopmentCandidate
			if json.Unmarshal(k.Value, &c) != nil || bitmapCandidateKey(c) != k.Key || c.RevealHeight < h.SegmentStart || c.RevealHeight > h.Height || c.Kind != i.Kind {
				return fmt.Errorf("incorrect Bitmap candidate identity")
			}
			if total >= h.CandidateCount {
				return fmt.Errorf("too many Bitmap candidates")
			}
			if c.District != nil {
				target := bitmapTargetKey(*c.District, c.Transaction)
				var check bitmapDevelopmentCandidate
				ok, e := targets.get(target+k.Key, &check)
				if e != nil || !ok || indexDigest(c) != indexDigest(check) {
					return fmt.Errorf("target direction differs for candidate %s", k.Key)
				}
				if c.Selection == "selected" {
					ok, e = winners.get(target, &check)
					if e != nil || !ok || indexDigest(c) != indexDigest(check) || c.Eligibility != "eligible" {
						return fmt.Errorf("winner direction differs for candidate %s", k.Key)
					}
					win++
				}
			} else if c.Selection == "selected" {
				return fmt.Errorf("selected observation has no target")
			}
			total++
			if e := j.bitmapRow(i, c, false, ""); e != nil {
				return e
			}
			return j.event("Read Bitmap candidates", i.Label, int64(total), int64(h.CandidateCount))
		})
		if err != nil {
			return err
		}
		if total != h.CandidateCount || win != h.WinnerCount {
			return fmt.Errorf("candidate or winner totals differ")
		}
	}
	coverage := j.writer("bitmap_coverage", "Bitmap evaluation receipts", "Evaluated heights in the original profile, including checked empty heights. Pending evidence does not extend this coverage.", "instance height block_hash candidates source_winners source_winner_ids complete rules_hash chain_hash dependency_commitment", "height instance")
	coverage.span(h.SegmentStart, h.Height)
	var last int64 = -1
	var evaluated, selected uint64
	err := import079Walk(blocks, func(k ordinalKV) error {
		var b bitmapDevelopmentBlock
		if json.Unmarshal(k.Value, &b) != nil || k.Key != fmt.Sprintf("%016x", b.Height) || b.Height < h.SegmentStart || b.Height > h.Height || b.CandidateCount < 0 || (last < 0 && b.Height != h.SegmentStart) || (last >= 0 && b.Height != last+1) || !b.BlockEvaluated || !b.CompleteScope {
			return fmt.Errorf("invalid Bitmap block assessment")
		}
		if e := j.anchor(b.Height, b.BlockHash); e != nil {
			return e
		}
		last = b.Height
		evaluated += uint64(b.CandidateCount)
		selected += uint64(len(b.WinnerBlocators) + len(b.OrderedWinnerIDs))
		return coverage.row(i.ID, b.Height, b.BlockHash, b.CandidateCount, b.WinnerBlocators, b.OrderedWinnerIDs, b.CompleteScope, i.ProfileHash, b.ChainHash, b.DependencyCommitment)
	})
	if err != nil {
		return err
	}
	if last != h.Height || i.Kind != "chain" && (evaluated != total || selected != win) {
		return fmt.Errorf("Bitmap block receipts disagree with the saved profile")
	}
	return j.stateCheckpoint(i.ID, h.Height, h.BlockHash, h.Commitment, h.CandidateCount, nil, struct {
		Winners           uint64
		Profile, District string
		Chain             *bitmapChainState
	}{h.WinnerCount, h.ProfileHash, h.DistrictInstance, h.ChainState})
}
func (j *import079Job) bitmapRow(i bitmapProfileInstance, r bitmapDevelopmentCandidate, pending bool, note string) error {
	if e := j.anchor(r.RevealHeight, r.RevealHash); e != nil {
		return e
	}
	if r.TxIndex < 0 || r.Blocator != "" && r.Blocator != inscriptionCoordinate(uint32(r.TxIndex), r.InscriptionIndex, r.RevealHeight) {
		return errors.New("incorrect Bitmap reveal identity")
	}
	id := r.ID
	if j.flags[r.RevealHeight]&import079Raw != 0 {
		v, e := j.sourceBlock(r.RevealHeight)
		if e != nil {
			return e
		}
		if r.TxIndex >= len(v.Transactions) {
			return fmt.Errorf("reveal outside its retained block")
		}
		actual := fmt.Sprintf("%si%d", v.Transactions[r.TxIndex].TxID, r.InscriptionIndex)
		if id != "" && id != actual {
			return fmt.Errorf("Bitmap reveal transaction differs")
		}
		id = actual
	}
	evidence := "No parent proof required"
	outcome := r.Selection
	if i.Kind == "parcel" {
		evidence = "No saved parent proof"
		pending = pending || r.Eligibility == "unresolved" || len(r.UnresolvedDependencies) > 0
		if r.Provenance != nil && !pending {
			if id != "" && r.Provenance.ChildID != "" && id != r.Provenance.ChildID {
				return errors.New("Parcel child ID differs from reveal")
			}
			var e error
			evidence, e = j.parentProof(i, r)
			if e == nil && id == "" && r.Provenance.ReplayVersion == 3 {
				id = r.Provenance.ChildID
			}
			if e != nil {
				if j.ctx.Err() != nil {
					return j.ctx.Err()
				}
				var writeErr *import079EvidenceError
				if errors.As(e, &writeErr) {
					return e
				}
				pending = true
				note = "Unresolved parent evidence. " + e.Error()
				evidence = "Proof unavailable"
			}
		} else if r.Eligibility == "eligible" || r.Selection == "selected" {
			pending = true
		}
	}
	if pending {
		outcome = "pending"
		j.note("Some Bitmap evidence is pending. Pending candidates are historical observations only, with no current winner or completed coverage.")
	}
	layer, title := "districts", "Bitmap Districts"
	if i.Kind == "parcel" {
		layer, title = "parcels", "Bitmap Parcels"
	}
	w := j.writer(layer, title, "Source decisions by interpretation. A pending result is never a winner. A checked receipt is historical evidence, separate from a current rules evaluation.", "district parcel inscription_id coordinate outcome reason evidence height block_hash tx_index inscription_ordinal instance rules_hash source_selection eligibility content content_hash declared_parents parent_positions proof dependencies review_note recorded_rules source_record", "district inscription_id coordinate")
	w.span(r.RevealHeight, r.RevealHeight)
	pos := r.Blocator
	if pos == "" {
		pos = r.RevealCoordinate
	}
	return w.row(r.District, r.Transaction, import079Optional(id), pos, outcome, r.Reason, evidence, r.RevealHeight, r.RevealHash, r.TxIndex, r.InscriptionIndex, i.ID, i.ProfileHash, r.Selection, r.Eligibility, r.Content, r.ContentHash, r.Parents, r.ParentBlocators, r.Provenance, r.UnresolvedDependencies, note, r.RuleResults, r)
}

func (j *import079Job) hashAt(h int64) (string, error) { t, e := j.target(h); return t.HashDisplay, e }

// Preserve detached evidence without invoking the retired inscription
// extractor. Receipt links and raw blocks are authenticated for import.
// No saved claim is described as a fresh interpretation of reveal bytes.
func (j *import079Job) parentProof(i bitmapProfileInstance, r bitmapDevelopmentCandidate) (string, error) {
	p := r.Provenance
	if p == nil || !p.Verified || !validHash(p.EvidenceHash) || r.District == nil {
		return "", fmt.Errorf("missing parent commitment")
	}
	// Both the Sat evidence and replay formats depend on the selected
	// District at the reveal height under that exact generation of the rules.
	if r.Transaction == nil || i.Kind != "parcel" || i.DistrictInstance == "" || !validHash(i.DistrictProfileHash) {
		return "", errors.New("Parcel has no District binding")
	}
	d, e := bitmapHeadAt(j.ctx, j.source, i.DistrictInstance, r.RevealHeight)
	if e != nil || d == nil || d.BlockHash != r.RevealHash || d.ProfileHash != i.DistrictProfileHash || !d.LastBlock.BlockEvaluated || !d.LastBlock.CompleteScope {
		return "", errors.New("missing District source at reveal height")
	}
	var parent bitmapDevelopmentCandidate
	ok, e := newOrdinalTree(filepath.Join(bitmapDevelopmentDir(j.source, i.DistrictInstance), "pages"), d.WinnerRoot).withContext(j.ctx).get(bitmapTargetKey(*r.District, nil), &parent)
	if e != nil || !ok || parent.Selection != "selected" || parent.Eligibility != "eligible" || parent.Kind != "district" || parent.District == nil || *parent.District != *r.District || parent.RevealHeight > r.RevealHeight || j.anchor(parent.RevealHeight, parent.RevealHash) != nil {
		return "", errors.New("selected District parent is unavailable")
	}
	if p.ParentBlocator != "" {
		if !r.SelectedParentDeclared || len(r.ParentBlocators) != 1 || r.ParentBlocators[0] != p.ParentBlocator ||
			parent.Blocator != p.ParentBlocator || parent.ID != "" && parent.ID != p.ParentID {
			return "", errors.New("saved District and declared parent positions differ")
		}
	} else if !isInscriptionID(p.ParentID) || parent.ID != p.ParentID || !slices.Contains(r.Parents, p.ParentID) {
		return "", errors.New("saved District and declared parent identities differ")
	}
	if p.ReplayVersion == 0 {
		if p.Snapshot.Height != r.RevealHeight-1 {
			return "", errors.New("Sat receipt is outside the reveal context")
		}
		if e := verifyBitmapParentEvidence(j.ctx, j.source, p); e != nil {
			return "", fmt.Errorf("source evaluation receipt could not be authenticated")
		}
		if p.ChildBlocator != "" && (p.ChildBlocator != r.Blocator || p.ChildBlockHash != r.RevealHash) {
			return "", fmt.Errorf("evaluation receipt child differs")
		}
		if e := j.anchor(p.Snapshot.Height, p.Snapshot.BlockHash); e != nil {
			return "", e
		}
		file := bitmapParentReceiptPathV2(j.source, p.EvidenceHash)
		if p.ParentBlocator == "" {
			file = filepath.Join(j.source, "indexes", "bitmap-development-v1", "parent-evidence", p.EvidenceHash[:2], p.EvidenceHash+".json")
		}
		b, e := import079Read(file, 16<<20)
		if e != nil {
			return "", fmt.Errorf("source proof is unavailable")
		}
		if e = j.evidence(p.EvidenceHash, b); e != nil {
			return "", e
		}
		return "Historical Sat evaluation receipt checked", nil
	}
	if p.ReplayVersion != 3 || i.ID != bitmapReplayParcelLegacyID || !r.SelectedParentDeclared || p.ChildBlocator != r.Blocator || p.ChildBlockHash != r.RevealHash || r.Transaction == nil {
		return "", errors.New("unrecognized Parcel proof binding")
	}
	if (p.RelationState != "verified" && p.RelationState != "rejected") || (r.Eligibility == "eligible") != (p.RelationState == "verified") {
		return "", errors.New("conflicting parent proof outcome")
	}
	if i.DistrictInstance != bitmapStandardDistrictID {
		return "", errors.New("incorrect v3 District generation")
	}
	var receipt parcelReplayReceipt079
	e = import079JSON(parcelReplayReceiptPath079(j.source, p.EvidenceHash), 1<<20, &receipt)
	if e != nil || receipt.Schema != 3 || indexDigest(receipt) != p.EvidenceHash || receipt.ChildID != p.ChildID || receipt.ParentID != p.ParentID || receipt.ChildBlocator != p.ChildBlocator || receipt.ParentBlocator != p.ParentBlocator || receipt.State != p.RelationState || len(receipt.Blocks) == 0 || len(receipt.Blocks) > parcelReplayMaxBlocks079 {
		return "", errors.New("missing or inconsistent v3 proof receipt")
	}
	if receipt.Negative != nil {
		if p.EvaluationKind != "local-selected-raw-no-spend-attestation-v1" || p.ScanFrom == nil || p.ScanThrough == nil || *p.ScanFrom != receipt.Negative.Point.Height || *p.ScanThrough != receipt.Negative.Through {
			return "", errors.New("local negative evidence is incomplete")
		}
	} else if p.EvaluationKind != "selected-chain-satpoint-replay-v3" || p.ScanFrom != nil || p.ScanThrough != nil {
		return "", errors.New("unknown proof route")
	}
	if !j.checkedReplays[p.EvidenceHash] {
		if err := j.checkReplay(p.EvidenceHash, receipt); err != nil {
			return "", err
		}
	}
	return "0.7.9 replay receipt and chain anchors checked", nil
}

// A proof may survive independently of the evaluated District or Parcel
// checkpoint. Verify its bytes and reveal coordinates without executing
// the retired indexer or treating the relationship as a current winner.
func (j *import079Job) checkReplay(hash string, receipt parcelReplayReceipt079) error {
	if !validHash(hash) || receipt.Schema != 3 || indexDigest(receipt) != hash || receipt.Ord != ordParentReference || len(receipt.Blocks) == 0 || len(receipt.Blocks) > parcelReplayMaxBlocks079 || receipt.State != "verified" && receipt.State != "rejected" {
		return errors.New("invalid v3 Parcel receipt")
	}
	if neg := receipt.Negative; neg != nil && (!validHash(neg.Attestation) || receipt.State != "rejected" || verifyParcelScanAttestation079(j.ctx, j.source, neg, j.hashAt) != nil) {
		return errors.New("local no-spend evidence incomplete")
	}
	parent, ok1 := parseBODCoordinate(receipt.ParentBlocator)
	child, ok2 := parseBODCoordinate(receipt.ChildBlocator)
	if !ok1 || !ok2 || !bitmapValidInscriptionBlocator(receipt.ParentBlocator) || !bitmapValidInscriptionBlocator(receipt.ChildBlocator) || parent.Height > child.Height || (parent.Height == child.Height && parent.TxIndex >= child.TxIndex) {
		return errors.New("invalid parent or child position")
	}
	match := func(v blockView, c bodCoordinate, id string) bool {
		return c.TxIndex >= 0 && c.TxIndex < len(v.Transactions) && fmt.Sprintf("%si%d", v.Transactions[c.TxIndex].TxID, c.InscriptionIndex) == id
	}
	parentSeen, childSeen := false, false
	last := int64(-1)
	var total int64
	for _, ref := range receipt.Blocks {
		if err := j.ctx.Err(); err != nil {
			return err
		}
		if ref.Height <= last || ref.Height > child.Height || !validHash(ref.SHA256) || j.anchor(ref.Height, ref.Hash) != nil {
			return errors.New("invalid detached block anchor")
		}
		last = ref.Height
		raw, e := import079Read(parcelReplayBlockPath079(j.source, ref.SHA256), rawSegmentBlockBytes)
		total += int64(len(raw))
		if e != nil || total > parcelReplayMaxBytes079 || import079Sum(raw) != ref.SHA256 {
			return errors.New("detached block bytes are unavailable")
		}
		t, _ := j.target(ref.Height)
		v, e := parseBlockAtTarget(t, raw, "Parcel evidence", false)
		if e != nil {
			return fmt.Errorf("detached block %d did not verify", ref.Height)
		}
		if ref.Height == parent.Height {
			parentSeen = match(v, parent, receipt.ParentID)
		}
		if ref.Height == child.Height {
			childSeen = match(v, child, receipt.ChildID)
		}
		if j.flags[ref.Height]&import079Raw != 0 {
			if hex.EncodeToString(j.bodies[ref.Height].Digest[:]) != ref.SHA256 {
				return errors.New("detached and retained block disagree")
			}
		} else if e = j.evidence(ref.SHA256, raw); e != nil {
			return e
		}
	}
	if !parentSeen || !childSeen {
		return errors.New("parent or child reveal transaction is absent or differs")
	}
	if neg := receipt.Negative; neg != nil {
		// Preserve the signed observation, never the private authentication key.
		var a parcelScanAttestation079
		if e := import079JSON(parcelScanAttestationPath079(j.source, neg.Attestation), 1<<20, &a); e != nil || indexDigest(a) != neg.Attestation {
			return errors.New("local attestation changed")
		}
		data, _ := json.Marshal(a)
		if e := j.evidence(neg.Attestation, data); e != nil {
			return e
		}
	}
	data, _ := json.Marshal(receipt)
	return j.evidence(hash, data)
}

type import079EvidenceError struct{ error }

func (j *import079Job) evidence(id string, b []byte) error {
	if err := import079Put(filepath.Join(import079Dir(j.root), "evidence", id[:2], id+".data"), b, j.compare); err != nil {
		return &import079EvidenceError{err}
	}
	return nil
}

// Preserve detached evidence even if a migrating user only ever ran a
// bounded lookup. A matching file here never arms a Parcel index.
func (j *import079Job) detachedReplays() error {
	dir := filepath.Join(j.source, "indexes", "bitmap-parent-replay-v3", "receipts")
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	j.checkedReplays = make(map[string]bool)
	var n int64
	return import079CheckTree(j.ctx, dir, func(rel string, _ os.FileInfo) error {
		id := strings.TrimSuffix(filepath.Base(rel), ".json")
		if !validHash(id) || rel != id[:2]+"/"+id+".json" {
			j.note("Non-standard Parcel proof files remain at source.")
			return nil
		}
		if err := j.event("Check Parcel proof", "Check original block bindings", n, -1); err != nil {
			return err
		}
		if !j.compare {
			if err := j.space(); err != nil {
				return err
			}
		}
		n++
		w := j.writer("parcel_proofs", "Parcel parent proofs", "Detached 0.7.9 evidence only. A receipt records an earlier relationship, separate from District selection and Parcel coverage.", "child_id parent_id child_position parent_position source_relation evidence proof_hash block_count detail reference negative blocks", "child_id parent_id proof_hash")
		var receipt parcelReplayReceipt079
		err := import079JSON(parcelReplayReceiptPath079(j.source, id), 1<<20, &receipt)
		if err != nil || indexDigest(receipt) != id || receipt.Schema != 3 {
			j.note("A damaged Parcel receipt was left at source. Its relationship is pending.")
			return w.row(nil, nil, nil, nil, nil, "pending", id, nil, "Missing or invalid receipt", nil, nil, nil)
		}
		status, detail := "checked", "Original receipt, block commitments, positions and chain anchors checked"
		if err = j.checkReplay(id, receipt); err != nil {
			if j.ctx.Err() != nil {
				return j.ctx.Err()
			}
			var writeErr *import079EvidenceError
			if errors.As(err, &writeErr) {
				return err
			}
			status, detail = "pending", err.Error()
			j.note("A detached Parcel receipt has incomplete supporting evidence. No winner inferred.")
		} else {
			if len(j.checkedReplays) < 131072 {
				j.checkedReplays[id] = true
			}
			c, _ := parseBODCoordinate(receipt.ChildBlocator)
			w.span(c.Height, c.Height)
		}
		return w.row(receipt.ChildID, receipt.ParentID, receipt.ChildBlocator, receipt.ParentBlocator, receipt.State, status, id, len(receipt.Blocks), detail, receipt.Ord, receipt.Negative, receipt.Blocks)
	})
}

// Discovery used a separate, locally authenticated provisional catalogue in
// the older replay generation. Do not copy its private key. Read it in place
// only for verification of the stopped source.
func (j *import079Job) bitmapDiscovery(i bitmapProfileInstance) error {
	dir := filepath.Join(bitmapDevelopmentDir(j.source, i.ID), "discovery-v1")
	var pointer struct {
		Commitment string `json:"commitment"`
	}
	e := import079JSON(filepath.Join(dir, "head.json"), 8192, &pointer)
	if os.IsNotExist(e) || e == nil && pointer.Commitment == "" {
		return nil
	}
	if e != nil || !validHash(pointer.Commitment) {
		return errors.New("invalid Parcel discovery head")
	}
	var h parcelDiscoveryHead079
	id := pointer.Commitment
	e = import079JSON(filepath.Join(dir, "commits", id[:2], id+".json"), 16<<20, &h)
	if e != nil || h.Schema != parcelDiscoverySchema079 || h.Index != i.ID || h.Commitment != id || parcelDiscoveryDigest079(h) != id || h.ProfileHash != i.ProfileHash || h.DistrictProfile != i.DistrictProfileHash || h.BaseHeight < i.StartHeight-1 || h.BaseHeight >= h.Height || !validHash(h.BlockRoot) || j.anchor(h.Height, h.BlockHash) != nil {
		return errors.New("invalid discovery generation")
	}
	key, e := parcelScanKey079(j.source, false)
	verified := e == nil && validParcelDiscoveryMAC079(h.MAC, parcelDiscoveryHeadMAC079(key, h))
	if !verified {
		j.note("Parcel discovery local authentication is unavailable. Discovery remains provisional.")
	}
	w := j.writer("parcel_discovery", "Parcel discovery", "Exploratory candidates only. Discovery cannot advance validated coverage.", "district parcel inscription_id coordinate height block_hash tx_index inscription_ordinal source_status reason parent_claims district_state authenticated outcome content content_hash", "district coordinate")
	w.span(h.BaseHeight+1, h.Height)
	next := h.BaseHeight + 1
	err := import079Walk(newOrdinalTree(filepath.Join(dir, "pages"), h.BlockRoot).withContext(j.ctx), func(row ordinalKV) error {
		var hash string
		if json.Unmarshal(row.Value, &hash) != nil || !validHash(hash) || row.Key != parcelDiscoveryHeightKey079(next) {
			return fmt.Errorf("invalid discovery link")
		}
		var b parcelDiscoveryBlock079
		err := import079JSON(filepath.Join(dir, "blocks", hash[:2], hash+".json"), 16<<20, &b)
		if err != nil || b.Schema != parcelDiscoverySchema079 || b.Height != next || b.ProfileHash != i.ProfileHash || b.Digest != hash || parcelDiscoveryBlockDigest079(b) != hash || len(b.Candidates) > parcelDiscoveryMaxCandidates079 || j.anchor(b.Height, b.BlockHash) != nil {
			return fmt.Errorf("damaged discovery row at height %d", next)
		}
		signed := verified && validParcelDiscoveryMAC079(b.MAC, parcelDiscoveryBlockMAC079(key, b))
		if verified && !signed {
			return fmt.Errorf("discovery authentication mismatch at height %d", next)
		}
		for _, c := range b.Candidates {
			if c.RevealHeight != b.Height || c.RevealHash != b.BlockHash {
				return fmt.Errorf("invalid discovery candidate")
			}
			if e = w.row(c.District, c.Transaction, import079Optional(c.ID), c.Blocator, b.Height, b.BlockHash, c.TxIndex, c.InscriptionIndex, c.Status, c.Reason, c.Parents, c.DistrictState, signed, "pending", c.Content, c.ContentHash); e != nil {
				return e
			}
		}
		next++
		return nil
	})
	if err != nil {
		return err
	}
	if next != h.Height+1 {
		return errors.New("incomplete discovery coverage")
	}
	return j.stateCheckpoint("Parcel discovery", h.Height, h.BlockHash, id, w.t.Rows, nil, strings.TrimSpace(h.DistrictState))
}
