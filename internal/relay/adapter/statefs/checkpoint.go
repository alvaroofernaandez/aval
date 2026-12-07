package statefs

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// A handoff is checkpoints/<chain>/<epoch>.json; the file <epoch>.adopted
// exists once a chat took it and holds that chat's name.

// PutCheckpoint stores text as the next handoff of chain and returns its
// epoch, the count of handoffs the chain has now.
func (s Store) PutCheckpoint(chain, text string, at time.Time) (int, error) {
	dir, err := s.path("checkpoints", chain)
	if err != nil {
		return 0, err
	}
	epoch := newestEpoch(dir) + 1
	raw, err := json.Marshal(relay.Handoff{Epoch: epoch, Text: text, At: at})
	if err != nil {
		return 0, err
	}
	return epoch, writeAtomic(filepath.Join(dir, strconv.Itoa(epoch)+".json"), append(raw, '\n'))
}

// CheckpointState is the newest epoch of chain and whether it still waits for
// a chat to adopt it. A chain with no handoff is epoch 0, not pending.
func (s Store) CheckpointState(chain string) (epoch int, pending bool) {
	dir, err := s.path("checkpoints", chain)
	if err != nil {
		return 0, false
	}
	epoch = newestEpoch(dir)
	if epoch == 0 {
		return 0, false
	}
	_, err = os.Stat(filepath.Join(dir, strconv.Itoa(epoch)+".adopted"))
	return epoch, err != nil
}

// AdoptCheckpoint hands the newest handoff of chain to adopter, once: the
// first caller wins. A later caller gets adoptedBy, the first one's name, and
// no handoff. found is false when the chain has no handoff at all.
func (s Store) AdoptCheckpoint(chain, adopter string) (h relay.Handoff, adoptedBy string, found bool, err error) {
	dir, err := s.path("checkpoints", chain)
	if err != nil {
		return relay.Handoff{}, "", false, err
	}
	epoch := newestEpoch(dir)
	if epoch == 0 {
		return relay.Handoff{}, "", false, nil
	}
	name := strconv.Itoa(epoch)
	// Link a finished file into place: the name appears with its content or
	// not at all, and a second link fails.
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return relay.Handoff{}, "", false, err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.WriteString(adopter)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return relay.Handoff{}, "", false, werr
	}
	adopted := filepath.Join(dir, name+".adopted")
	if lerr := os.Link(tmp.Name(), adopted); errors.Is(lerr, fs.ErrExist) {
		first, rerr := os.ReadFile(adopted)
		return relay.Handoff{}, string(first), true, rerr
	} else if lerr != nil {
		return relay.Handoff{}, "", false, lerr
	}
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return relay.Handoff{}, "", false, err
	}
	err = json.Unmarshal(raw, &h)
	return h, "", err == nil, err
}

// newestEpoch is the highest epoch with a handoff file in dir, 0 when none.
func newestEpoch(dir string) int {
	ents, _ := os.ReadDir(dir)
	newest := 0
	for _, e := range ents {
		if n, ok := strings.CutSuffix(e.Name(), ".json"); ok {
			if v, err := strconv.Atoi(n); err == nil {
				newest = max(newest, v)
			}
		}
	}
	return newest
}
