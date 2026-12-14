package withdrawal_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/aosanya/mwanachama-backend-custody/withdrawal"
)

func TestAResponsibleAdultErasesInOrderThenRevokes(t *testing.T) {
	w := newWorld(t)
	outcome, err := w.withdraw(w.adult, w.member)
	if err != nil || outcome != withdrawal.Erased {
		t.Fatalf("outcome %v, err %v", outcome, err)
	}
	want := []string{"find", "photo", "photo", "records", "codes", "actor", "revoke"}
	if !reflect.DeepEqual(w.trail.steps, want) {
		t.Fatalf("steps %v, want %v", w.trail.steps, want)
	}
	if !reflect.DeepEqual(w.photos.deleted, []string{"photo-1", "photo-2"}) {
		t.Fatalf("photos deleted %v", w.photos.deleted)
	}
	if !reflect.DeepEqual(w.records.holders, []string{w.member}) {
		t.Fatalf("records erased for %v", w.records.holders)
	}
	if w.actorExists(t) {
		t.Fatal("the member's actor is still there")
	}
	if got := w.delegationNow(t); got.RevokedBy != withdrawal.Note || got.RevokedAt == "" {
		t.Fatalf("delegation not revoked as the note: %+v", got)
	}
}

func TestAStrangerGetsTheAnswerOfAnUnknownMember(t *testing.T) {
	w := newWorld(t)
	_, strangerErr := w.withdraw(w.stranger, w.member)
	_, unknownErr := w.withdraw(w.adult, "no-such-member")
	if !errors.Is(strangerErr, withdrawal.ErrNotResponsible) || !errors.Is(unknownErr, withdrawal.ErrNotResponsible) {
		t.Fatalf("stranger %v, unknown %v", strangerErr, unknownErr)
	}
	if len(w.trail.steps) != 0 || !w.actorExists(t) {
		t.Fatalf("something was erased: %v", w.trail.steps)
	}
}

func TestARevokedDelegationIsNotResponsibility(t *testing.T) {
	w := newWorld(t)
	if _, err := w.um.RevokeDelegation(w.ctx, w.delegation.ID, "someone"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.withdraw(w.adult, w.member); !errors.Is(err, withdrawal.ErrNotResponsible) {
		t.Fatalf("revoked delegation was honoured: %v", err)
	}
}

func TestAFailedStepLeavesTheDelegationSoTheAdultCanRetry(t *testing.T) {
	cases := map[string]func(w *world){
		"records": func(w *world) { w.records.err = errors.New("down") },
		"photo":   func(w *world) { w.photos.err = errors.New("down") },
		"codes":   func(w *world) { w.codes.err = errors.New("down") },
	}
	for step, fail := range cases {
		t.Run(step, func(t *testing.T) {
			w := newWorld(t)
			fail(w)
			_, err := w.withdraw(w.adult, w.member)
			var failed withdrawal.StepError
			if !errors.As(err, &failed) {
				t.Fatalf("no step error: %v", err)
			}
			if got := w.delegationNow(t); got.RevokedAt != "" {
				t.Fatal("delegation revoked after a failed step")
			}
			if !w.actorExists(t) {
				t.Fatal("actor erased after an earlier step failed")
			}
			w.records.err, w.photos.err, w.codes.err = nil, nil, nil
			if outcome, err := w.withdraw(w.adult, w.member); err != nil || outcome != withdrawal.Erased {
				t.Fatalf("retry: %v %v", outcome, err)
			}
		})
	}
}

func TestARetryAfterAFailedPhotoDeleteLeavesNoPhotoBehind(t *testing.T) {
	w := newWorld(t)
	w.photos.failOn = "photo-2"
	if _, err := w.withdraw(w.adult, w.member); err == nil {
		t.Fatal("the failed photo delete did not fail the withdrawal")
	}
	w.photos.failOn = ""
	if outcome, err := w.withdraw(w.adult, w.member); err != nil || outcome != withdrawal.Erased {
		t.Fatalf("retry: %v %v", outcome, err)
	}
	for _, id := range []string{"photo-1", "photo-2"} {
		if !slices.Contains(w.photos.deleted, id) {
			t.Fatalf("%s was left behind, deleted %v", id, w.photos.deleted)
		}
	}
}

func TestARetryAfterTheActorWasErasedButTheRevokeFailedFinishes(t *testing.T) {
	w := newWorld(t)
	if _, err := w.um.EraseActor(w.ctx, w.member, "earlier"); err != nil {
		t.Fatal(err)
	}
	if outcome, err := w.withdraw(w.adult, w.member); err != nil || outcome != withdrawal.Erased {
		t.Fatalf("outcome %v, err %v", outcome, err)
	}
	if w.delegationNow(t).RevokedBy != withdrawal.Note {
		t.Fatal("delegation not revoked on the retry")
	}
}

func TestTheSecondCallAnswersAlreadyDoneAndTouchesNothing(t *testing.T) {
	w := newWorld(t)
	if _, err := w.withdraw(w.adult, w.member); err != nil {
		t.Fatal(err)
	}
	before := len(w.trail.steps)
	outcome, err := w.withdraw(w.adult, w.member)
	if err != nil || outcome != withdrawal.AlreadyDone {
		t.Fatalf("outcome %v, err %v", outcome, err)
	}
	if len(w.trail.steps) != before {
		t.Fatalf("second call erased again: %v", w.trail.steps[before:])
	}
}

func TestAStrangerAfterSuccessStillGetsTheUnknownAnswer(t *testing.T) {
	w := newWorld(t)
	if _, err := w.withdraw(w.adult, w.member); err != nil {
		t.Fatal(err)
	}
	if _, err := w.withdraw(w.stranger, w.member); !errors.Is(err, withdrawal.ErrNotResponsible) {
		t.Fatalf("stranger after success: %v", err)
	}
}
