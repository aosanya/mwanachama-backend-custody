package holderexport_test

import (
	"net/http"
	"testing"
)

func TestOnlyADelegationOfTheDeclaredKindMayExport(t *testing.T) {
	for name, declared := range map[string]string{"another kind": "minder", "no kind declared": ""} {
		w := newWorld(t)
		w.deps.DelegateKind = declared

		got := w.get(t, w.member, "")

		if got.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", name, got.Code)
		}
	}
}
