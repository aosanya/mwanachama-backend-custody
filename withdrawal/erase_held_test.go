package withdrawal_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	actor "github.com/aosanya/mwanachama-backend-actor"
	"github.com/aosanya/mwanachama-backend-actor/models"

	"github.com/aosanya/mwanachama-backend-custody/withdrawal"
)

func TestErasingWhatIsHeldDoesTheWithdrawalStepsAndLeavesTheAccount(t *testing.T) {
	w := newWorld(t)

	if err := withdrawal.EraseHeld(w.ctx, w.services(), w.member); err != nil {
		t.Fatalf("EraseHeld: %v", err)
	}

	want := []string{"find", "photo", "photo", "records", "codes"}
	if !reflect.DeepEqual(w.trail.steps, want) {
		t.Fatalf("steps %v, want %v", w.trail.steps, want)
	}
	if !w.actorExists(t) {
		t.Fatal("EraseHeld erased the account too")
	}
}

func TestAFailedStepOfErasingWhatIsHeldIsReported(t *testing.T) {
	w := newWorld(t)
	w.photos.err = errors.New("down")

	err := withdrawal.EraseHeld(w.ctx, w.services(), w.member)

	var failed withdrawal.StepError
	if !errors.As(err, &failed) {
		t.Fatalf("no step error: %v", err)
	}
}

type fakeLeaders struct {
	led     map[string][]models.Group
	leaders map[string][]models.GroupLeader
	err     error
}

func (f fakeLeaders) ListLedGroups(_ context.Context, actorID string) ([]models.Group, error) {
	return f.led[actorID], f.err
}

func (f fakeLeaders) ListGroupLeaders(_ context.Context, groupID string) ([]models.GroupLeader, error) {
	return f.leaders[groupID], f.err
}

func TestTheOnlyLeaderOfAGroupIsRefusedBeforeAnythingIsErased(t *testing.T) {
	l := fakeLeaders{
		led:     map[string][]models.Group{"ann": {{ID: "g1"}}},
		leaders: map[string][]models.GroupLeader{"g1": {{ActorID: "ann"}}},
	}

	if err := withdrawal.RefuseWhileSoleLeader(context.Background(), l, "ann"); !errors.Is(err, actor.ErrSoleGroupLeader) {
		t.Fatalf("err = %v, want ErrSoleGroupLeader", err)
	}
}

func TestALeaderWithAnotherLeaderOrNoGroupMayBeErased(t *testing.T) {
	l := fakeLeaders{
		led:     map[string][]models.Group{"ann": {{ID: "g1"}}},
		leaders: map[string][]models.GroupLeader{"g1": {{ActorID: "ann"}, {ActorID: "bea"}}},
	}

	if err := withdrawal.RefuseWhileSoleLeader(context.Background(), l, "ann"); err != nil {
		t.Fatalf("with a second leader: %v", err)
	}
	if err := withdrawal.RefuseWhileSoleLeader(context.Background(), l, "cy"); err != nil {
		t.Fatalf("leading nothing: %v", err)
	}
}

func TestAFailureToFindTheLeadersRefusesTheErase(t *testing.T) {
	err := withdrawal.RefuseWhileSoleLeader(context.Background(), fakeLeaders{err: errors.New("down")}, "ann")

	var failed withdrawal.StepError
	if !errors.As(err, &failed) {
		t.Fatalf("err = %v, want a step error", err)
	}
}
