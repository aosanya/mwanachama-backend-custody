package withdrawal_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	actor "github.com/aosanya/mwanachama-backend-actor"
	"github.com/aosanya/mwanachama-backend-actor/models"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/aosanya/mwanachama-backend-custody/withdrawal"
)

type trail struct{ steps []string }

func (t *trail) add(step string) { t.steps = append(t.steps, step) }

type fakeRecords struct {
	trail    *trail
	photoIDs []string
	err      error
	holders  []string
}

func (f *fakeRecords) PhotoIDsOfHolder(context.Context, string) ([]string, error) {
	f.trail.add("find")
	return slices.Clone(f.photoIDs), nil
}

func (f *fakeRecords) EraseRecordsOfHolder(_ context.Context, holderID string) ([]string, error) {
	f.trail.add("records")
	f.holders = append(f.holders, holderID)
	if f.err != nil {
		return nil, f.err
	}
	ids := f.photoIDs
	f.photoIDs = nil
	return ids, nil
}

type fakePhotos struct {
	trail   *trail
	deleted []string
	err     error
	failOn  string
}

func (f *fakePhotos) DeleteFile(_ context.Context, id string) error {
	f.trail.add("photo")
	if f.err != nil {
		return f.err
	}
	if id == f.failOn {
		return errors.New("down")
	}
	f.deleted = append(f.deleted, id)
	return nil
}

type fakeSignInCodes struct {
	trail *trail
	err   error
}

func (f *fakeSignInCodes) DeleteForMember(context.Context, string) error {
	f.trail.add("codes")
	return f.err
}

type watchedDirectory struct {
	actor.UserManager
	trail *trail
}

func (d watchedDirectory) EraseActor(ctx context.Context, id, by string) (models.ActorErasure, error) {
	d.trail.add("actor")
	return d.UserManager.EraseActor(ctx, id, by)
}

func (d watchedDirectory) RevokeDelegation(ctx context.Context, id, by string) (models.Delegation, error) {
	d.trail.add("revoke")
	return d.UserManager.RevokeDelegation(ctx, id, by)
}

type world struct {
	ctx        context.Context
	um         actor.UserManager
	trail      *trail
	records    *fakeRecords
	photos     *fakePhotos
	codes      *fakeSignInCodes
	adult      string
	member     string
	stranger   string
	delegation models.Delegation
}

const custodianKind = "custodian"

func newWorld(t *testing.T) *world {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	spec, err := actor.SpecFor("delegated")
	if err != nil {
		t.Fatal(err)
	}
	if err := actor.Provision(db, spec); err != nil {
		t.Fatal(err)
	}
	um, err := actor.NewUserManager(db, spec)
	if err != nil {
		t.Fatal(err)
	}
	tr := &trail{}
	w := &world{
		ctx: context.Background(), um: um, trail: tr,
		records: &fakeRecords{trail: tr, photoIDs: []string{"photo-1", "photo-2"}},
		photos:  &fakePhotos{trail: tr},
		codes:   &fakeSignInCodes{trail: tr},
	}
	ids := map[string]string{}
	for _, name := range []string{"adult", "member", "stranger", "organiser"} {
		a, err := um.CreateActor(w.ctx, actor.Actor{DisplayName: name})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = a.ID
	}
	w.adult, w.member, w.stranger = ids["adult"], ids["member"], ids["stranger"]
	grant := models.DelegationGrant{DelegateID: w.adult, SubjectID: w.member, Kind: custodianKind}
	if w.delegation, err = um.CreateDelegation(w.ctx, ids["organiser"], grant); err != nil {
		t.Fatal(err)
	}
	if _, err := um.AcceptDelegation(w.ctx, w.delegation.ID, w.adult); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) services() withdrawal.Services {
	return withdrawal.Services{
		Directory:    watchedDirectory{UserManager: w.um, trail: w.trail},
		Records:      w.records,
		Photos:       w.photos,
		SignInCodes:  w.codes,
		DelegateKind: custodianKind,
	}
}

func (w *world) withdraw(caller, member string) (withdrawal.Outcome, error) {
	return withdrawal.Eraser{}.Withdraw(w.ctx, w.services(), caller, member)
}

func (w *world) actorExists(t *testing.T) bool {
	t.Helper()
	_, err := w.um.GetActor(w.ctx, w.member)
	if err != nil && !errors.Is(err, actor.ErrActorNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

func (w *world) delegationNow(t *testing.T) models.Delegation {
	t.Helper()
	all, err := w.um.ListDelegationsOfKind(w.ctx, w.adult, custodianKind)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range all {
		if d.ID == w.delegation.ID {
			return d
		}
	}
	t.Fatal("delegation vanished")
	return models.Delegation{}
}
