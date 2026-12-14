package holderexport_test

import (
	"net/http"
	"strings"
	"testing"
)

type manifest struct {
	Format   int            `json:"format"`
	HolderID string         `json:"holder_id"`
	Counts   map[string]int `json:"counts"`
	Photos   []struct {
		FileID string `json:"file_id"`
	} `json:"photos"`
	Left []struct {
		FileID string `json:"file_id"`
		Kind   string `json:"kind"`
		Scope  string `json:"scope"`
		Reason string `json:"reason"`
	} `json:"photos_left_out"`
	Until string `json:"until"`
}

func seeded(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.record("work", "page=1", `{"photos":["f-kept"],"landed":{"at":"2026-11-01T10:00:00Z"}}`, "2026-11-01T10:00:00.000000000Z")
	w.record("work", "page=2", `{"photos":["f-gone"],"files_removed_at":"2026-12-01T00:00:00Z","landed":{"at":"2026-10-01T10:00:00Z"}}`, "2026-10-01T10:00:00.000000000Z")
	w.record("mark", "page=1", `{"score":3}`, "2026-11-02T10:00:00.000000000Z")
	w.photos.held["f-kept"] = "pixels"
	return w
}

func TestAGuardianGetsEveryRecordAndTheStoredPhotos(t *testing.T) {
	w := seeded(t)
	rec := w.get(t, w.member, "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("status %d type %q body %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	files := unzip(t, rec.Body.Bytes())
	if string(files["photos/f-kept.jpg"]) != "pixels" {
		t.Fatalf("photo missing: %v", keys(files))
	}
	var records map[string][]map[string]any
	decode(t, files["records.json"], &records)
	if len(records["work"]) != 2 || len(records["mark"]) != 1 {
		t.Fatalf("records: %v", records)
	}
	var m manifest
	decode(t, files["manifest.json"], &m)
	if m.Format != 1 || m.HolderID != w.member || m.Counts["work"] != 2 || len(m.Photos) != 1 {
		t.Fatalf("manifest: %+v", m)
	}
}

func TestAPhotoAlreadyDeletedIsListedAsRemoved(t *testing.T) {
	w := seeded(t)
	var m manifest
	decode(t, unzip(t, w.get(t, w.member, "").Body.Bytes())["manifest.json"], &m)
	if len(m.Left) != 1 || m.Left[0].FileID != "f-gone" || m.Left[0].Reason != "removed" || m.Left[0].Kind != "work" || m.Left[0].Scope != "page=2" {
		t.Fatalf("left out: %+v", m.Left)
	}
}

func TestAPhotoWithNoBytesIsListedAsUnavailableAndTheExportCompletes(t *testing.T) {
	w := seeded(t)
	delete(w.photos.held, "f-kept")
	rec := w.get(t, w.member, "")
	var m manifest
	decode(t, unzip(t, rec.Body.Bytes())["manifest.json"], &m)
	reasons := map[string]string{}
	for _, l := range m.Left {
		reasons[l.FileID] = l.Reason
	}
	if rec.Code != http.StatusOK || reasons["f-kept"] != "unavailable" || reasons["f-gone"] != "removed" {
		t.Fatalf("status %d reasons %v", rec.Code, reasons)
	}
}

func TestANonGuardianAndAnUnknownMemberGetTheSameAnswer(t *testing.T) {
	w := seeded(t)
	w.caller = w.stranger
	stranger := w.get(t, w.member, "")
	w.caller = w.guardian
	unknown := w.get(t, "no-such-member", "")
	if stranger.Code != http.StatusNotFound || unknown.Code != stranger.Code || unknown.Body.String() != stranger.Body.String() {
		t.Fatalf("stranger %d %q, unknown %d %q", stranger.Code, stranger.Body, unknown.Code, unknown.Body)
	}
	if strings.Contains(stranger.Body.String(), w.member) {
		t.Fatal("answer names the member")
	}
	if len(w.audit.entries) != 0 {
		t.Fatal("a refused call was logged as an export")
	}
}

func TestNoCallerIsRefusedBeforeAnythingIsRead(t *testing.T) {
	w := seeded(t)
	w.caller = ""
	if rec := w.get(t, w.member, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestABadUntilNamesTheParameter(t *testing.T) {
	w := seeded(t)
	rec := w.get(t, w.member, "?until=yesterday")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "until") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}
}

func keys(m map[string][]byte) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	return out
}
