package holderexport_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	filemodels "github.com/aosanya/mwanachama-backend-files/models"

	"github.com/aosanya/mwanachama-backend-custody/holderexport"
)

type fakeCatalog struct{ asked []string }

func (f *fakeCatalog) ListRecordsOfHolder(_ context.Context, subject, holder, scope string) ([]catmodels.Record, error) {
	f.asked = append(f.asked, subject+"/"+holder+"/"+scope)
	return []catmodels.Record{{SubjectID: subject, HolderID: holder}}, nil
}

func TestTheCatalogAdapterAsksEverySubjectForTheExactHolder(t *testing.T) {
	c := &fakeCatalog{}
	got, err := holderexport.CatalogRecords{Catalog: c, Subjects: []string{"work", "mark"}}.ListRecords(context.Background(), "m1")
	if err != nil || len(got) != 2 || strings.Join(c.asked, ",") != "work/m1/,mark/m1/" {
		t.Fatalf("got %v asked %v err %v", got, c.asked, err)
	}
}

type fakeFiles struct {
	file     filemodels.File
	versions []filemodels.Version
	err      error
}

func (f fakeFiles) GetFile(context.Context, string) (filemodels.File, error) { return f.file, f.err }
func (f fakeFiles) ListVersions(context.Context, string) ([]filemodels.Version, error) {
	return f.versions, nil
}

type fakeBytes map[string]string

func (f fakeBytes) Get(_ context.Context, key string) (io.ReadCloser, error) {
	if c, ok := f[key]; ok {
		return io.NopCloser(strings.NewReader(c)), nil
	}
	return nil, errors.New("no bytes")
}

func TestTheFilesAdapterTakesTheCurrentVersionOnly(t *testing.T) {
	files := fakeFiles{
		file: filemodels.File{ID: "f", CurrentVersion: 2},
		versions: []filemodels.Version{
			{FileID: "f", Number: 1, ContentType: "image/jpeg", Size: 3, StorageKey: "k1"},
			{FileID: "f", Number: 2, ContentType: "image/png", Size: 5, StorageKey: "k2"},
		},
	}
	photo, err := holderexport.FilePhotos{Files: files, Bytes: fakeBytes{"k1": "old", "k2": "newer"}}.Find(context.Background(), "f")
	if err != nil || photo.Size != 5 || photo.ContentType != "image/png" {
		t.Fatalf("photo %+v err %v", photo, err)
	}
	rc, err := photo.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	content, _ := io.ReadAll(rc)
	if string(content) != "newer" {
		t.Fatalf("content %q", content)
	}
}

func TestAMissingFileIsUnavailable(t *testing.T) {
	_, err := holderexport.FilePhotos{Files: fakeFiles{err: errors.New("file not found")}, Bytes: fakeBytes{}}.Find(context.Background(), "f")
	if !errors.Is(err, holderexport.ErrPhotoUnavailable) {
		t.Fatalf("err %v", err)
	}
}
