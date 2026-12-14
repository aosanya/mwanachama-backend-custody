package withdrawal_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"

	"github.com/aosanya/mwanachama-backend-custody/withdrawal"
)

var heldKeys = []string{"file_id", "evidence_file_id", "picture"}

const sentHeld = `{"template":"d1","leaves":[{"index":0,"file_id":"p-0"}],"rounds":[{"id":"s1","peeks":{"a":2},"leaves":[{"index":0,"file_id":"p-0"},{"index":1,"file_id":"p-1"}],"verdicts":{"0":{"mark":true,"picture":"m-0"},"1":{"mark":false,"evidence_file_id":"e-1"}}}]}`

type fakeHeldCatalog struct {
	trail   *trail
	records []catmodels.Record
	erased  []string
	lateDoc string
}

func (f *fakeHeldCatalog) ListAllRecordsOfHolder(_ context.Context, holderID string) ([]catmodels.Record, error) {
	f.trail.add("held-find")
	var out []catmodels.Record
	for _, r := range f.records {
		if r.HolderID == holderID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeHeldCatalog) EraseRecordsOfHolder(_ context.Context, holderID string, _ ...string) (catmodels.ErasedRecords, error) {
	f.trail.add("held")
	f.erased = append(f.erased, holderID)
	var docs []string
	for _, r := range f.records {
		if r.HolderID != holderID {
			continue
		}
		if f.lateDoc != "" {
			r.Doc = f.lateDoc
		}
		docs = append(docs, r.Doc)
	}
	f.records = slices.DeleteFunc(f.records, func(r catmodels.Record) bool { return r.HolderID == holderID })
	return catmodels.ErasedRecords{Count: len(docs), Docs: docs}, nil
}

func (w *world) servicesWithHeld(c *fakeHeldCatalog) withdrawal.Services {
	s := w.services()
	s.Held = withdrawal.HeldRecords{Catalogues: []withdrawal.HeldCatalogue{{Catalog: c, FileKeys: heldKeys}}}
	return s
}

func TestAWithdrawalErasesTheChildsHeldRecordsAndEveryPictureTheyHoldBeforeTheSignInCode(t *testing.T) {
	w := newWorld(t)
	c := &fakeHeldCatalog{trail: w.trail, records: []catmodels.Record{
		{SubjectID: "br-1", HolderID: w.member, Doc: sentHeld},
		{SubjectID: "br-1", HolderID: w.stranger, Doc: sentHeld},
	}}

	outcome, err := withdrawal.Eraser{}.Withdraw(w.ctx, w.servicesWithHeld(c), w.adult, w.member)

	if err != nil || outcome != withdrawal.Erased {
		t.Fatalf("outcome %v, err %v", outcome, err)
	}
	if !reflect.DeepEqual(c.erased, []string{w.member}) || len(c.records) != 1 || c.records[0].HolderID != w.stranger {
		t.Fatalf("held-records erased for %v, left %+v", c.erased, c.records)
	}
	want := []string{"e-1", "m-0", "p-0", "p-1", "photo-1", "photo-2"}
	got := slices.Clone(w.photos.deleted)
	slices.Sort(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pictures deleted %v, want %v", got, want)
	}
	if i, j := slices.Index(w.trail.steps, "held"), slices.Index(w.trail.steps, "codes"); i < 0 || j < i {
		t.Fatalf("steps %v: the held records must go before the sign-in code", w.trail.steps)
	}
}

func TestAPictureAddedWhileTheHeldRecordsAreBeingErasedIsDeletedToo(t *testing.T) {
	w := newWorld(t)
	c := &fakeHeldCatalog{
		trail:   w.trail,
		records: []catmodels.Record{{SubjectID: "br-1", HolderID: w.member, Doc: sentHeld}},
		lateDoc: `{"leaves":[{"index":0,"file_id":"p-0"},{"index":1,"file_id":"late-1"}]}`,
	}

	if _, err := (withdrawal.Eraser{}).Withdraw(w.ctx, w.servicesWithHeld(c), w.adult, w.member); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(w.photos.deleted, "late-1") {
		t.Fatalf("pictures deleted %v: the one added during the erase was left in the files store", w.photos.deleted)
	}
	if n := countOf(w.photos.deleted, "p-0"); n != 1 {
		t.Fatalf("p-0 deleted %d times, want once", n)
	}
}

func countOf(ids []string, id string) int {
	n := 0
	for _, got := range ids {
		if got == id {
			n++
		}
	}
	return n
}

func TestACopyEraseThatFailsLeavesTheDelegationSoTheAdultCanRetry(t *testing.T) {
	w := newWorld(t)
	s := w.services()
	s.Held = withdrawal.HeldRecords{Catalogues: []withdrawal.HeldCatalogue{{Catalog: failingHeldCatalog{}, FileKeys: heldKeys}}}

	if _, err := (withdrawal.Eraser{}).Withdraw(w.ctx, s, w.adult, w.member); err == nil {
		t.Fatal("a failed held-records erase was reported as done")
	}
	if !w.actorExists(t) || w.delegationNow(t).RevokedAt != "" {
		t.Fatal("the account or delegation went after a failed held-records erase")
	}
}

type failingHeldCatalog struct{ fakeHeldCatalog }

func (failingHeldCatalog) EraseRecordsOfHolder(context.Context, string, ...string) (catmodels.ErasedRecords, error) {
	return catmodels.ErasedRecords{}, nil
}

func (failingHeldCatalog) ListAllRecordsOfHolder(context.Context, string) ([]catmodels.Record, error) {
	return nil, context.DeadlineExceeded
}
