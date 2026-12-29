package main

import (
	"context"
	"errors"
	"testing"
)

func TestRetentionNoUndoIsAnExplicitChoice(t *testing.T) {
	_, _, bodies := readyFixture(t, 170)
	ctx := context.Background()
	for _, off := range []bool{false, true} {
		policy := fieldRunTrack{Amounts: true, Scripts: true, NoUndo: off}.coinPolicy()
		db := stateMemory(t)
		var saved stateHead
		for _, stop := range []int64{0, 169, 170} {
			batch, err := newStateBatch(db, saved, policy)
			if err != nil {
				t.Fatal(err)
			}
			for i := saved.tip().Height + 1; i <= stop; i++ {
				v := stateViewTest(t, bodies, i)
				p, err := batch.coins(v)
				if err != nil {
					t.Fatal(err)
				}
				if err = projectCheckedBlock(ctx, v, nil, p); err != nil {
					t.Fatal(err)
				}
			}
			saved = stateCommitTest(t, db, batch)
			if saved.tip().Height != stop || off && len(saved.Frames) != 1 {
				t.Fatalf("checkpoint at %d with %d frames", stop, len(saved.Frames))
			}
		}
		if saved.tip().Rows != 171 || saved.tip().Total != 850000000000 {
			t.Fatal(saved.tip())
		}
		it := db.NewIterator(nil, nil)
		undos, frames := 0, 0
		for it.Next() {
			k := it.Key()
			if len(k) == 5 {
				switch k[0] {
				case 'u':
					undos++
				case 'f':
					frames++
				}
			}
		}
		if e := it.Error(); e != nil {
			t.Fatal(e)
		}
		it.Release()
		if off && (undos != 0 || frames != 1) || !off && (undos != 170 || frames != 171) {
			t.Fatalf("disabled=%v undo=%d frames=%d", off, undos, frames)
		}
		r, err := newStateBatch(db, saved, policy)
		if err != nil {
			t.Fatal(err)
		}
		err = r.rewind(ctx)
		if off && !errors.Is(err, errStateBranch) || !off && err != nil {
			t.Fatal(err)
		}
		if _, err = newStateBatch(db, saved, fieldRunTrack{Amounts: true, Scripts: true, NoUndo: !off}.coinPolicy()); err == nil {
			t.Fatal("incompatible policy accepted")
		}
	}
}
