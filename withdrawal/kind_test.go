package withdrawal_test

import (
	"errors"
	"testing"

	"github.com/aosanya/mwanachama-backend-custody/withdrawal"
)

func TestOnlyADelegationOfTheDeclaredKindLetsAnAdultWithdraw(t *testing.T) {
	for name, declared := range map[string]string{"another kind": "minder", "no kind declared": ""} {
		w := newWorld(t)
		services := w.services()
		services.DelegateKind = declared

		_, err := withdrawal.Eraser{}.Withdraw(w.ctx, services, w.adult, w.member)

		if !errors.Is(err, withdrawal.ErrNotResponsible) {
			t.Errorf("%s: err = %v, want ErrNotResponsible", name, err)
		}
		if !w.actorExists(t) {
			t.Errorf("%s: the member was erased", name)
		}
	}
}
