package withdrawal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	actor "github.com/aosanya/mwanachama-backend-actor"
	"github.com/aosanya/mwanachama-backend-actor/models"
)

const Note = "consent-withdrawal"

var ErrNotResponsible = errors.New("withdrawal: no accepted responsible-adult delegation")

type Outcome int

const (
	Erased Outcome = iota + 1
	AlreadyDone
)

type Directory interface {
	ListDelegationsOfKind(ctx context.Context, actorID, kind string) ([]models.Delegation, error)
	EraseActor(ctx context.Context, actorID, erasedBy string) (models.ActorErasure, error)
	RevokeDelegation(ctx context.Context, delegationID, revokedBy string) (models.Delegation, error)
}

type Records interface {
	PhotoIDsOfHolder(ctx context.Context, holderID string) ([]string, error)
	EraseRecordsOfHolder(ctx context.Context, holderID string) (photoIDs []string, err error)
}

type Photos interface {
	DeleteFile(ctx context.Context, fileID string) error
}

type Answers interface {
	FileIDsOfMember(ctx context.Context, memberID string) ([]string, error)
	EraseMember(ctx context.Context, memberID string) ([]string, error)
}

type SignInCodes interface {
	DeleteForMember(ctx context.Context, memberID string) error
}

type Services struct {
	Directory    Directory
	Records      Records
	Held         Records
	Photos       Photos
	Answers      Answers
	SignInCodes  SignInCodes
	DelegateKind string
}

type StepError struct {
	Step string
	Err  error
}

func (e StepError) Error() string { return fmt.Sprintf("withdrawal: %s: %v", e.Step, e.Err) }

func (e StepError) Unwrap() error { return e.Err }

type Eraser struct {
	Now func() time.Time
}

func (e Eraser) Withdraw(ctx context.Context, s Services, adultID, memberID string) (Outcome, error) {
	delegation, outcome, err := e.responsibility(ctx, s.Directory, s.DelegateKind, adultID, memberID)
	if err != nil || outcome == AlreadyDone {
		return outcome, err
	}
	if err := EraseHeld(ctx, s, memberID); err != nil {
		return 0, err
	}
	if err := eraseAccount(ctx, s.Directory, memberID); err != nil {
		return 0, err
	}
	if _, err := s.Directory.RevokeDelegation(ctx, delegation.ID, Note); err != nil && !errors.Is(err, actor.ErrDelegationRevoked) {
		return 0, StepError{Step: "revoke delegation", Err: err}
	}
	return Erased, nil
}

func (e Eraser) responsibility(ctx context.Context, dir Directory, kind, adultID, memberID string) (models.Delegation, Outcome, error) {
	if adultID == "" || memberID == "" || kind == "" {
		return models.Delegation{}, 0, ErrNotResponsible
	}
	all, err := dir.ListDelegationsOfKind(ctx, adultID, kind)
	if err != nil {
		return models.Delegation{}, 0, StepError{Step: "look up delegation", Err: err}
	}
	at := e.now().UTC().Format(models.TimeLayout)
	for _, d := range all {
		if d.DelegateID != adultID || d.SubjectID != memberID {
			continue
		}
		if d.RevokedBy == Note {
			return d, AlreadyDone, nil
		}
		if d.StateAt(at) == models.DelegationAccepted {
			return d, 0, nil
		}
	}
	return models.Delegation{}, 0, ErrNotResponsible
}

func (e Eraser) now() time.Time {
	if e.Now == nil {
		return time.Now()
	}
	return e.Now()
}

func EraseHeld(ctx context.Context, s Services, memberID string) error {
	records := holding{find: s.Records.PhotoIDsOfHolder, erase: s.Records.EraseRecordsOfHolder, finding: "find photos", erasing: "erase records"}
	if err := records.eraseAfterItsPhotos(ctx, s.Photos, memberID); err != nil {
		return err
	}
	if s.Held != nil {
		held := holding{find: s.Held.PhotoIDsOfHolder, erase: s.Held.EraseRecordsOfHolder, finding: "find held photos", erasing: "erase held records"}
		if err := held.eraseAfterItsPhotos(ctx, s.Photos, memberID); err != nil {
			return err
		}
	}
	if s.Answers != nil {
		answers := holding{find: s.Answers.FileIDsOfMember, erase: s.Answers.EraseMember, finding: "find answer photos", erasing: "erase answers"}
		if err := answers.eraseAfterItsPhotos(ctx, s.Photos, memberID); err != nil {
			return err
		}
	}
	if err := s.SignInCodes.DeleteForMember(ctx, memberID); err != nil {
		return StepError{Step: "delete sign-in code", Err: err}
	}
	return nil
}

func eraseAccount(ctx context.Context, dir Directory, memberID string) error {
	if _, err := dir.EraseActor(ctx, memberID, Note); err != nil && !errors.Is(err, actor.ErrActorNotFound) {
		return StepError{Step: "erase actor", Err: err}
	}
	return nil
}

type Leaders interface {
	ListLedGroups(ctx context.Context, actorID string) ([]models.Group, error)
	ListGroupLeaders(ctx context.Context, groupID string) ([]models.GroupLeader, error)
}

func RefuseWhileSoleLeader(ctx context.Context, l Leaders, actorID string) error {
	groups, err := l.ListLedGroups(ctx, actorID)
	if err != nil {
		return StepError{Step: "find groups led", Err: err}
	}
	for _, group := range groups {
		leaders, err := l.ListGroupLeaders(ctx, group.ID)
		if err != nil {
			return StepError{Step: "find group leaders", Err: err}
		}
		if !slices.ContainsFunc(leaders, func(leader models.GroupLeader) bool { return leader.ActorID != actorID }) {
			return actor.ErrSoleGroupLeader
		}
	}
	return nil
}

type holding struct {
	find    func(ctx context.Context, memberID string) ([]string, error)
	erase   func(ctx context.Context, memberID string) ([]string, error)
	finding string
	erasing string
}

func (h holding) eraseAfterItsPhotos(ctx context.Context, photos Photos, memberID string) error {
	held, err := h.find(ctx, memberID)
	if err != nil {
		return StepError{Step: h.finding, Err: err}
	}
	if err := deletePhotos(ctx, photos, held); err != nil {
		return err
	}
	erased, err := h.erase(ctx, memberID)
	if err != nil {
		return StepError{Step: h.erasing, Err: err}
	}
	unseen := slices.DeleteFunc(erased, func(id string) bool { return slices.Contains(held, id) })
	return deletePhotos(ctx, photos, unseen)
}

func deletePhotos(ctx context.Context, photos Photos, ids []string) error {
	for _, id := range ids {
		if err := photos.DeleteFile(ctx, id); err != nil {
			return StepError{Step: "delete photo", Err: err}
		}
	}
	return nil
}
