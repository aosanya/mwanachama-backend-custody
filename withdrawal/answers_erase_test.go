package withdrawal_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/aosanya/mwanachama-backend-custody/withdrawal"
)

type fakeAnswers struct {
	trail    *trail
	fileIDs  []string
	arrived  []string
	findErr  error
	eraseErr error
	members  []string
}

func (f *fakeAnswers) FileIDsOfMember(context.Context, string) ([]string, error) {
	f.trail.add("find answers")
	return slices.Clone(f.fileIDs), f.findErr
}

func (f *fakeAnswers) EraseMember(_ context.Context, memberID string) ([]string, error) {
	f.trail.add("answers")
	f.members = append(f.members, memberID)
	if f.eraseErr != nil {
		return nil, f.eraseErr
	}
	ids := append(slices.Clone(f.fileIDs), f.arrived...)
	f.fileIDs, f.arrived = nil, nil
	return ids, nil
}

func (w *world) withdrawWithAnswers(a *fakeAnswers) (withdrawal.Outcome, error) {
	s := w.services()
	s.Answers = a
	return withdrawal.Eraser{}.Withdraw(w.ctx, s, w.adult, w.member)
}

func (w *world) nothingWasGivenUp(t *testing.T) {
	t.Helper()
	if got := w.delegationNow(t); got.RevokedAt != "" {
		t.Fatalf("the delegation was revoked: %+v", got)
	}
	if !w.actorExists(t) {
		t.Fatal("the actor was erased before everything of theirs was")
	}
}

func TestAWithdrawalDeletesTheAnswerPhotosAndThenTheAnswers(t *testing.T) {
	w := newWorld(t)
	a := &fakeAnswers{trail: w.trail, fileIDs: []string{"page-1"}}

	outcome, err := w.withdrawWithAnswers(a)

	if err != nil || outcome != withdrawal.Erased {
		t.Fatalf("outcome %v, err %v", outcome, err)
	}
	want := []string{"find", "photo", "photo", "records", "find answers", "photo", "answers", "codes", "actor", "revoke"}
	if !reflect.DeepEqual(w.trail.steps, want) {
		t.Fatalf("steps %v, want %v", w.trail.steps, want)
	}
	if !reflect.DeepEqual(a.members, []string{w.member}) {
		t.Fatalf("answers erased for %v", a.members)
	}
	if !slices.Contains(w.photos.deleted, "page-1") {
		t.Fatalf("the answer photo was kept: %v", w.photos.deleted)
	}
}

func TestAPhotoSentWhileTheAnswersWereBeingErasedIsDeletedToo(t *testing.T) {
	w := newWorld(t)
	a := &fakeAnswers{trail: w.trail, fileIDs: []string{"page-1"}, arrived: []string{"page-late"}}

	if _, err := w.withdrawWithAnswers(a); err != nil {
		t.Fatal(err)
	}

	want := []string{"photo-1", "photo-2", "page-1", "page-late"}
	if !reflect.DeepEqual(w.photos.deleted, want) {
		t.Fatalf("deleted %v, want %v", w.photos.deleted, want)
	}
}

func TestAnAnswerPhotoThatCannotBeDeletedKeepsTheAnswersForTheRetry(t *testing.T) {
	w := newWorld(t)
	w.photos.failOn = "page-1"
	a := &fakeAnswers{trail: w.trail, fileIDs: []string{"page-1"}}

	if _, err := w.withdrawWithAnswers(a); err == nil {
		t.Fatal("a photo left behind was reported as erased")
	}
	if len(a.members) != 0 {
		t.Fatal("the answers were erased, so a retry can no longer find the photo")
	}
	w.nothingWasGivenUp(t)

	w.photos.failOn = ""
	outcome, err := w.withdrawWithAnswers(a)
	if err != nil || outcome != withdrawal.Erased {
		t.Fatalf("the retry: outcome %v, err %v", outcome, err)
	}
}

func TestAFailureToEraseTheAnswersLeavesTheAdultAbleToRetry(t *testing.T) {
	for name, broken := range map[string]*fakeAnswers{
		"finding": {findErr: errors.New("down")},
		"erasing": {eraseErr: errors.New("down")},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			broken.trail = w.trail

			if _, err := w.withdrawWithAnswers(broken); err == nil {
				t.Fatal("answers that were not erased were reported as erased")
			}
			w.nothingWasGivenUp(t)
		})
	}
}
