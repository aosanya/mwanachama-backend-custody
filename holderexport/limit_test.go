package holderexport_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPhotosOverTheCapAreRefusedAndUntilExportsOlderWorkFirst(t *testing.T) {
	w := seeded(t)
	w.photos.held["f-kept"] = strings.Repeat("x", 600)
	w.record("work", "page=3", `{"photos":["f-newer"],"landed":{"at":"2026-11-20T10:00:00Z"}}`, "2026-11-20T10:00:00.000000000Z")
	w.photos.held["f-newer"] = strings.Repeat("y", 600)

	refused := w.get(t, w.member, "")
	if refused.Code != http.StatusRequestEntityTooLarge || !strings.Contains(refused.Body.String(), "until") {
		t.Fatalf("status %d body %s", refused.Code, refused.Body)
	}
	if len(w.audit.entries) != 0 {
		t.Fatal("a refused export was logged")
	}

	older := w.get(t, w.member, "?until=2026-11-10")
	if older.Code != http.StatusOK {
		t.Fatalf("status %d body %s", older.Code, older.Body)
	}
	files := unzip(t, older.Body.Bytes())
	var m manifest
	decode(t, files["manifest.json"], &m)
	if _, newer := files["photos/f-newer.jpg"]; newer || len(files["photos/f-kept.jpg"]) != 600 || m.Until != "2026-11-10" || m.Counts["work"] != 2 {
		t.Fatalf("until export: %v manifest %+v", keys(files), m)
	}
}

func TestAMissingCapRefusesWithAServiceError(t *testing.T) {
	w := seeded(t)
	w.deps.Config.LargestPhotosBytes = 0
	if rec := w.get(t, w.member, ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestAnExportIsLoggedWithCountsAndNoMemberData(t *testing.T) {
	w := seeded(t)
	w.get(t, w.member, "")
	if len(w.audit.entries) != 1 {
		t.Fatalf("entries: %v", w.audit.entries)
	}
	e := w.audit.entries[0]
	if e.instance != "instance-1" || e.actor != w.guardian || e.action != "holder.export" || e.subject != "records=3 photos=1 bytes=6" {
		t.Fatalf("entry: %+v", e)
	}
	if strings.Contains(e.subject, w.member) {
		t.Fatal("entry names the member")
	}
}

func TestASecondExportInsideTheIntervalIsRefusedWithTheTimeTheNextIsAllowed(t *testing.T) {
	w := seeded(t)
	if rec := w.get(t, w.member, ""); rec.Code != http.StatusOK {
		t.Fatalf("first export: %d", rec.Code)
	}
	w.clock.at = w.clock.at.Add(20 * time.Minute)
	rec := w.get(t, w.member, "")
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "2026-12-03T11:00:00Z") || rec.Header().Get("Retry-After") != "2400" {
		t.Fatalf("status %d retry %q body %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body)
	}
	if len(w.audit.entries) != 1 {
		t.Fatal("a refused export was logged")
	}
}

func TestTheIntervalIsASettingAndTheDefaultIsOneHour(t *testing.T) {
	w := seeded(t)
	w.deps.Config.MinutesBetween = 10
	w.get(t, w.member, "")
	w.clock.at = w.clock.at.Add(11 * time.Minute)
	if rec := w.get(t, w.member, ""); rec.Code != http.StatusOK {
		t.Fatalf("after the set interval: %d", rec.Code)
	}

	d := seeded(t)
	d.get(t, d.member, "")
	d.clock.at = d.clock.at.Add(61 * time.Minute)
	if rec := d.get(t, d.member, ""); rec.Code != http.StatusOK {
		t.Fatalf("after the default hour: %d", rec.Code)
	}
}

func TestAFailedExportDoesNotUseUpTheHour(t *testing.T) {
	w := seeded(t)
	w.photos.held["f-kept"] = strings.Repeat("x", 2000)
	if rec := w.get(t, w.member, ""); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d", rec.Code)
	}
	if rec := w.get(t, w.member, "?until=2026-10-15"); rec.Code != http.StatusOK {
		t.Fatalf("retry: %d", rec.Code)
	}
}
