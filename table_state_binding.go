package main

import (
	"fmt"
	"strings"
)

// The engine admits one ordered writer per run. Immutable projections may
// share its source, never its state or recovery policy.
func (p tableStorePin) customState() *indexProgram {
	for _, id := range []string{keyedTrack, coinTrack} {
		if x := p.programs[id]; x != nil {
			return x
		}
	}
	return nil
}

func (p *indexProgram) keyedPolicy(depth int) statePolicy {
	return statePolicy{ID: keyedContract + "/" + p.hash, KeyBytes: p.keyed.width, Depth: depth, Amounts: true, Scripts: true}
}

func (p tableStorePin) statePolicyFor(h stateHead, t fieldRunTrack) (statePolicy, error) {
	desired := t.coinPolicy()
	if t.ID == keyedTrack {
		prog := p.programs[t.ID]
		if prog == nil || prog.keyed == nil || prog.hash != t.Recipe {
			return statePolicy{}, errStateChanged
		}
		desired = prog.keyedPolicy(desired.Depth)
	}
	if h.Revision != "" {
		if !p.acceptsState(h) {
			return statePolicy{}, errStateData
		}
		// The saved limit owns subsequent runs, including resumed jobs which
		// still carry the original pre-resize choice in their run record.
		if p.customState() != nil {
			desired.Depth = h.Policy.Depth
		}
		if len(h.Frames) > 0 && h.Policy != desired {
			return statePolicy{}, fmt.Errorf("restore the saved field choices or use another recipe revision")
		}
	}
	return desired, nil
}

// The editor can have two windows open. Check the chosen depth at review
// and again when starting a fresh job. Resuming an existing job always
// takes the current depth from its saved state instead.
func (p tableStorePin) reviewState(h stateHead, t fieldRunTrack) (statePolicy, error) {
	policy, err := p.statePolicyFor(h, t)
	if err != nil {
		return statePolicy{}, err
	}
	if t.UndoLimit != nil && policy.Depth != *t.UndoLimit {
		return statePolicy{}, fmt.Errorf("Undo changed. Refresh this recipe before reviewing the run")
	}
	return policy, nil
}

func (p tableStorePin) recoveryPolicy(h stateHead) statePolicy {
	if h.Revision != "" {
		return h.Policy
	}
	if x := p.customState(); x != nil {
		if x.keyed != nil {
			return x.keyedPolicy(utxoRecoveryTransitions)
		}
		return fieldRunTrack{ID: x.id}.coinPolicy()
	}
	return h.undoPolicy()
}

func (p statePolicy) validEmptyPolicy() bool {
	switch p.ID {
	case positionPolicy:
		return p == transactionsPolicy(p.Depth)
	case coinTrack:
		return p.KeyBytes == 36 && !p.Amounts && !p.Scripts
	}
	return strings.HasPrefix(p.ID, keyedContract+"/") && recipeStoreHashValid(strings.TrimPrefix(p.ID, keyedContract+"/")) && (p.KeyBytes == 8 || p.KeyBytes == 36) && p.Amounts && p.Scripts
}

func (t fieldRunTrack) rowLabel() string {
	if t.ID == keyedTrack {
		return "current keys"
	}
	if t.Recipe != "" {
		return "current rows"
	}
	return "unspent outputs"
}
