package holderexport_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	actor "github.com/aosanya/mwanachama-backend-actor"
	actormodels "github.com/aosanya/mwanachama-backend-actor/models"
	mwanachamaaudit "github.com/aosanya/mwanachama-backend-audit"
	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/aosanya/mwanachama-backend-custody/holderexport"
)

type world struct {
	um       actor.UserManager
	guardian string
	member   string
	stranger string
	records  *fakeRecords
	photos   *fakePhotos
	audit    *fakeAudit
	clock    *fakeClock
	deps     holderexport.Deps
	caller   string
	handler  http.Handler
}

type fakeClock struct{ at time.Time }

func (c *fakeClock) now() time.Time { return c.at }

type fakeRecords struct {
	byHolder map[string][]catmodels.Record
	puts     int
}

func (f *fakeRecords) ListRecords(_ context.Context, holderID string) ([]catmodels.Record, error) {
	return f.byHolder[holderID], nil
}

func (f *fakeRecords) PutRecord(_ context.Context, r catmodels.Record) (catmodels.Record, error) {
	records := f.byHolder[r.HolderID]
	for i := range records {
		if records[i].ID == r.ID {
			records[i] = r
		}
	}
	f.puts++
	return r, nil
}

type fakePhotos struct{ held map[string]string }

func (f *fakePhotos) Find(_ context.Context, fileID string) (holderexport.Photo, error) {
	content, ok := f.held[fileID]
	if !ok {
		return holderexport.Photo{}, holderexport.ErrPhotoUnavailable
	}
	return holderexport.Photo{
		FileID:      fileID,
		ContentType: "image/jpeg",
		Size:        int64(len(content)),
		Open:        func(context.Context) (io.ReadCloser, error) { return io.NopCloser(bytes.NewBufferString(content)), nil },
	}, nil
}

type loggedExport struct{ instance, actor, action, subject string }

type fakeAudit struct{ entries []loggedExport }

func (f *fakeAudit) Record(_ context.Context, instanceID, actorID, action, subject string) (mwanachamaaudit.Entry, error) {
	f.entries = append(f.entries, loggedExport{instanceID, actorID, action, subject})
	return mwanachamaaudit.Entry{}, nil
}

const custodianKind = "custodian"

func newWorld(t *testing.T) *world {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := actor.SpecFor("holderexport")
	if err != nil {
		t.Fatal(err)
	}
	if err := actor.Provision(db, s); err != nil {
		t.Fatal(err)
	}
	um, err := actor.NewUserManager(db, s)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, name := range []string{"guardian", "member", "stranger", "registrar"} {
		a, err := um.CreateActor(context.Background(), actor.Actor{DisplayName: name})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = a.ID
	}
	d, err := um.CreateDelegation(context.Background(), ids["registrar"], actormodels.DelegationGrant{DelegateID: ids["guardian"], SubjectID: ids["member"], Kind: custodianKind})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := um.AcceptDelegation(context.Background(), d.ID, ids["guardian"]); err != nil {
		t.Fatal(err)
	}
	w := &world{um: um, guardian: ids["guardian"], member: ids["member"], stranger: ids["stranger"], caller: ids["guardian"],
		records: &fakeRecords{byHolder: map[string][]catmodels.Record{}},
		photos:  &fakePhotos{held: map[string]string{}},
		audit:   &fakeAudit{},
		clock:   &fakeClock{at: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)},
	}
	w.deps = holderexport.Deps{
		Delegations:  um,
		DelegateKind: custodianKind,
		Records:      w.records,
		Writer:       w.records,
		Photos:       w.photos,
		Audit:        w.audit,
		Config:       holderexport.Config{PhotoPaths: []string{"photos"}, LargestPhotosBytes: 1000},
		Identify:     func(*http.Request) (string, string) { return w.caller, "instance-1" },
		Now:          w.clock.now,
	}
	return w
}

func (w *world) record(kind, scope, doc, created string) {
	w.records.byHolder[w.member] = append(w.records.byHolder[w.member], catmodels.Record{
		ID: kind + scope, SubjectID: kind, HolderID: w.member, ScopeID: scope, Doc: doc, CreatedAt: created, LastUpdated: created, Changes: created,
	})
}

func (w *world) get(t *testing.T, holder, query string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/holders/"+holder+"/export"+query, nil)
	rec := httptest.NewRecorder()
	if w.handler == nil {
		w.handler = holderexport.NewHandler(w.deps)
	}
	w.handler.ServeHTTP(rec, req)
	return rec
}

func unzip(t *testing.T, body []byte) map[string][]byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	out := map[string][]byte{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	return out
}

func decode(t *testing.T, raw []byte, into any) {
	t.Helper()
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("bad json %s: %v", raw, err)
	}
}
