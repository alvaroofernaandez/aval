package secrets_test

import (
	"reflect"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

// old-key belongs to another project: the keychain is shared, so it has no state here.
func TestStatesCrossTheManifestWithTheKeychain(t *testing.T) {
	es := []secrets.Entry{
		{Var: "API_KEY", Name: "app-api", Pending: "the deploy needs it"},
		{Var: "DB_URL", Name: "app-db", Env: "prod"},
		{Var: "TOKEN", Name: "app-token"},
	}
	got := secrets.States(es, []string{"old-key", "app-db", "app-api"})
	want := []secrets.Status{
		{Name: "app-api", Var: "API_KEY", State: secrets.StatePending, Reason: "the deploy needs it"},
		{Name: "app-db", Var: "DB_URL", Env: "prod", State: secrets.StateStored},
		{Name: "app-token", Var: "TOKEN", State: secrets.StateMissing},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("States =\n%+v\nwant\n%+v", got, want)
	}
}
