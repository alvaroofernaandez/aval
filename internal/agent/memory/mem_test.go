package memory

import "testing"

func TestStoreContract(t *testing.T) {
	RunStoreContract(t, func(t *testing.T) Store { return &Memory{} })
}
