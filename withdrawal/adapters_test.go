package withdrawal_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"

	"github.com/aosanya/mwanachama-backend-custody/withdrawal"
)

type fakeCatalog struct {
	holder string
	paths  []string
	err    error
}

func (f *fakeCatalog) EraseRecordsOfHolder(_ context.Context, holderID string, filePaths ...string) (catmodels.ErasedRecords, error) {
	f.holder, f.paths = holderID, filePaths
	return catmodels.ErasedRecords{Count: 2, FileIDs: []string{"f1", "f2"}}, f.err
}

func (f *fakeCatalog) ListRecordsOfHolder(_ context.Context, subjectID, holderID, _ string) ([]catmodels.Record, error) {
	return []catmodels.Record{{Doc: `{"photos":["` + holderID + `-` + subjectID + `"],"other":["no"]}`}}, f.err
}

func TestTheCatalogAdapterFindsThePhotosOfTheHolderInEverySubject(t *testing.T) {
	records := withdrawal.CatalogRecords{Catalog: &fakeCatalog{}, Subjects: []string{"a", "b"}, PhotoPaths: []string{"photos"}}
	ids, err := records.PhotoIDsOfHolder(context.Background(), "m1")
	if err != nil || !reflect.DeepEqual(ids, []string{"m1-a", "m1-b"}) {
		t.Fatalf("ids = %v, err = %v", ids, err)
	}
}

type fakeFiles struct{ err error }

func (f fakeFiles) DeleteFile(context.Context, string) (mwanachamafiles.File, error) {
	return mwanachamafiles.File{}, f.err
}

func TestTheCatalogAdapterErasesTheHolderAndAnswersTheFileIDsAtThePhotoPaths(t *testing.T) {
	catalog := &fakeCatalog{}
	ids, err := withdrawal.CatalogRecords{Catalog: catalog, PhotoPaths: []string{"photos"}}.EraseRecordsOfHolder(context.Background(), "m1")
	if err != nil || !reflect.DeepEqual(ids, []string{"f1", "f2"}) {
		t.Fatalf("ids = %v, err = %v", ids, err)
	}
	if catalog.holder != "m1" || !reflect.DeepEqual(catalog.paths, []string{"photos"}) {
		t.Fatalf("the catalog was asked for %q at %v", catalog.holder, catalog.paths)
	}
}

func TestTheCatalogAdapterAnswersTheCatalogFailure(t *testing.T) {
	boom := errors.New("boom")
	if _, err := (withdrawal.CatalogRecords{Catalog: &fakeCatalog{err: boom}}).EraseRecordsOfHolder(context.Background(), "m1"); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the catalog's", err)
	}
}

func TestADeletedPhotoThatIsAlreadyGoneCountsAsDeleted(t *testing.T) {
	if err := (withdrawal.StoredPhotos{Files: fakeFiles{err: mwanachamafiles.ErrFileGone}}).DeleteFile(context.Background(), "f1"); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	boom := errors.New("boom")
	if err := (withdrawal.StoredPhotos{Files: fakeFiles{err: boom}}).DeleteFile(context.Background(), "f1"); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the files backend's", err)
	}
}
