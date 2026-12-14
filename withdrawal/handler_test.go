package withdrawal_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aosanya/mwanachama-backend-custody/withdrawal"
)

func (w *world) route(caller string, known bool) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST "+withdrawal.Path, withdrawal.Handler{
		Services: func(context.Context, string) (withdrawal.Services, bool) { return w.services(), known },
		Caller:   func(*http.Request) string { return caller },
	})
	return mux
}

func (w *world) post(caller string, known bool, member string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/instances/i1/members/"+member+"/withdrawal", nil)
	w.route(caller, known).ServeHTTP(rec, req)
	return rec
}

func TestTheRouteErasesThenAnswersAlreadyDone(t *testing.T) {
	w := newWorld(t)
	first := w.post(w.adult, true, w.member)
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), "erased") {
		t.Fatalf("first: %d %s", first.Code, first.Body)
	}
	second := w.post(w.adult, true, w.member)
	if second.Code != http.StatusOK || !strings.Contains(second.Body.String(), "already done") {
		t.Fatalf("second: %d %s", second.Code, second.Body)
	}
}

func TestTheRouteGivesAStrangerAndAnUnknownMemberOneAnswer(t *testing.T) {
	w := newWorld(t)
	stranger := w.post(w.stranger, true, w.member)
	unknown := w.post(w.adult, true, "no-such-member")
	if stranger.Code != http.StatusNotFound || stranger.Body.String() != unknown.Body.String() || unknown.Code != http.StatusNotFound {
		t.Fatalf("stranger %d %s, unknown %d %s", stranger.Code, stranger.Body, unknown.Code, unknown.Body)
	}
}

func TestTheRouteAnswersNotFoundForAnUnknownInstance(t *testing.T) {
	w := newWorld(t)
	if rec := w.post(w.adult, false, w.member); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown instance: %d", rec.Code)
	}
}

func TestTheRouteAnswersServerErrorWhenAStepFailsAndDoesNotNameTheStep(t *testing.T) {
	w := newWorld(t)
	w.codes.err = context.DeadlineExceeded
	rec := w.post(w.adult, true, w.member)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "sign-in code") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
