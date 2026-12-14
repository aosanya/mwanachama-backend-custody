package holderexport_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func (w *world) stampOf(t *testing.T, kind, scope string) string {
	t.Helper()
	for _, r := range w.records.byHolder[w.member] {
		if r.SubjectID == kind && r.ScopeID == scope {
			var doc map[string]any
			if err := json.Unmarshal([]byte(r.Doc), &doc); err != nil {
				t.Fatal(err)
			}
			at, _ := doc["exported_at"].(string)
			return at
		}
	}
	t.Fatalf("no %s record at %s", kind, scope)
	return ""
}

func TestAnExportStampsExportedAtOnTheWorkItBundledPhotosFor(t *testing.T) {
	w := seeded(t)
	if rec := w.get(t, w.member, ""); rec.Code != http.StatusOK {
		t.Fatalf("export: %d %s", rec.Code, rec.Body.String())
	}
	if got := w.stampOf(t, "work", "page=1"); got != "2026-12-03T10:00:00Z" {
		t.Fatalf("exported_at on the bundled work = %q, want the export time", got)
	}
}

func TestAnExportStampsNothingElse(t *testing.T) {
	w := seeded(t)
	w.get(t, w.member, "")
	if got := w.stampOf(t, "work", "page=2"); got != "" {
		t.Errorf("work whose photo was deleted is stamped %q", got)
	}
	if got := w.stampOf(t, "mark", "page=1"); got != "" {
		t.Errorf("a mark is stamped %q", got)
	}
}

func TestAPhotoLeftOutAsUnavailableLeavesItsWorkUnstamped(t *testing.T) {
	w := seeded(t)
	delete(w.photos.held, "f-kept")
	w.get(t, w.member, "")
	if got := w.stampOf(t, "work", "page=1"); got != "" {
		t.Fatalf("work with no photo in the bundle is stamped %q", got)
	}
}

func TestARefusedOrOversizeExportStampsNothing(t *testing.T) {
	w := seeded(t)
	w.caller = w.stranger
	w.get(t, w.member, "")
	w.caller = w.guardian
	w.deps.Config.LargestPhotosBytes = 1
	w.handler = nil
	if rec := w.get(t, w.member, ""); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize export: %d", rec.Code)
	}
	if w.records.puts != 0 {
		t.Fatalf("%d records written by exports that gave nothing", w.records.puts)
	}
}

func TestAWorkWithTwoPhotosIsStampedOnce(t *testing.T) {
	w := newWorld(t)
	w.record("work", "page=1", `{"photos":["a","b"],"landed":{"at":"2026-11-01T10:00:00Z"}}`, "2026-11-01T10:00:00.000000000Z")
	w.photos.held["a"], w.photos.held["b"] = "x", "y"
	w.get(t, w.member, "")
	if w.records.puts != 1 {
		t.Fatalf("puts = %d, want 1", w.records.puts)
	}
}
