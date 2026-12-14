package holderexport

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/aosanya/mwanachama-backend-actor/delegated"
)

const dateLayout = "2006-01-02"

const notFoundBody = "not found\n"

type handler struct {
	Deps
	mu   sync.Mutex
	last map[string]time.Time
}

const Route = "GET /holders/{holder_id}/export"

func NewHandler(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(Route, &handler{Deps: d, last: map[string]time.Time{}})
	return mux
}

func (h *handler) interval() time.Duration {
	minutes := h.Config.MinutesBetween
	if minutes <= 0 {
		minutes = DefaultMinutesApart
	}
	return time.Duration(minutes) * time.Minute
}

func (h *handler) nextAllowed(holderID string, now time.Time) (time.Time, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if at, ok := h.last[holderID]; ok && now.Before(at.Add(h.interval())) {
		return at.Add(h.interval()), false
	}
	return time.Time{}, true
}

func (h *handler) markExported(holderID string, now time.Time) {
	h.mu.Lock()
	h.last[holderID] = now
	h.mu.Unlock()
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	holderID := r.PathValue("holder_id")
	caller, instanceID := h.Identify(r)
	if caller == "" {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	now := h.Now()
	guardian, err := delegated.IsDelegate(r.Context(), h.Delegations, caller, holderID, h.DelegateKind, now)
	if err != nil {
		http.Error(w, "try again later", http.StatusServiceUnavailable)
		return
	}
	if !guardian {
		http.Error(w, notFoundBody, http.StatusNotFound)
		return
	}
	until := r.URL.Query().Get("until")
	if _, err := time.Parse(dateLayout, until); until != "" && err != nil {
		http.Error(w, "until must be a date written YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	if h.Config.LargestPhotosBytes <= 0 {
		http.Error(w, "the export is not set up", http.StatusServiceUnavailable)
		return
	}
	if next, ok := h.nextAllowed(holderID, now); !ok {
		w.Header().Set("Retry-After", fmt.Sprint(int(next.Sub(now).Seconds())))
		http.Error(w, "the next export is allowed at "+next.UTC().Format(time.RFC3339), http.StatusTooManyRequests)
		return
	}
	h.export(w, r, holderID, instanceID, caller, until, now)
}

func (h *handler) export(w http.ResponseWriter, r *http.Request, holderID, instanceID, caller, until string, now time.Time) {
	p, err := h.plan(r.Context(), holderID, until)
	if err != nil {
		http.Error(w, "try again later", http.StatusServiceUnavailable)
		return
	}
	if p.oversize {
		http.Error(w, fmt.Sprintf("the photos are larger than %d bytes; repeat with until set to an earlier date to export older work first", h.Config.LargestPhotosBytes), http.StatusRequestEntityTooLarge)
		return
	}
	h.markExported(holderID, now)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "export-"+holderID+"-"+now.UTC().Format(dateLayout)+".zip"))
	delivered, err := h.write(r.Context(), w, p, holderID, instanceID, caller, until, now)
	if err != nil {
		return
	}
	h.stampExported(r.Context(), delivered, now)
	subject := fmt.Sprintf("records=%d photos=%d bytes=%d", len(p.records), len(p.kept), p.bytes)
	_, _ = h.Audit.Record(r.Context(), instanceID, caller, AuditAction, subject)
}
