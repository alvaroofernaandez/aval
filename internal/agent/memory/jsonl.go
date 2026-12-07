package memory

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

// SchemaVersion is the version of the JSONL interchange format: a header line
// {"aval_memory":1} and then one observation per line.
const SchemaVersion = 1

type header struct {
	Version int `json:"aval_memory"`
}

// WriteJSONL writes obs as a versioned JSONL stream.
func WriteJSONL(w io.Writer, obs []Observation) error {
	enc := json.NewEncoder(w)
	if err := enc.Encode(header{SchemaVersion}); err != nil {
		return err
	}
	for _, o := range obs {
		if err := enc.Encode(withDefaults(o)); err != nil {
			return err
		}
	}
	return nil
}

// ReadJSONL reads a stream written by WriteJSONL. Anything else, including a
// newer version, is ErrSchema.
func ReadJSONL(r io.Reader) ([]Observation, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 16<<20)
	if !sc.Scan() {
		return nil, fmt.Errorf("%w: no header line", ErrSchema)
	}
	var h header
	if err := json.Unmarshal(sc.Bytes(), &h); err != nil || h.Version != SchemaVersion {
		return nil, fmt.Errorf("%w: want header {\"aval_memory\":%d}", ErrSchema, SchemaVersion)
	}
	var out []Observation
	for n := 2; sc.Scan(); n++ {
		var o Observation
		if err := json.Unmarshal(sc.Bytes(), &o); err != nil {
			return nil, fmt.Errorf("%w: line %d: %v", ErrSchema, n, err)
		}
		if err := validate(o); err != nil {
			return nil, fmt.Errorf("%w: line %d: %v", ErrSchema, n, err)
		}
		out = append(out, withDefaults(o))
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSchema, err)
	}
	return out, nil
}

// identity is the hash of everything an observation says about itself.
func identity(o Observation) string {
	o = withDefaults(o)
	sum := sha256.Sum256([]byte(strings.Join([]string{o.Project, o.Type, o.Scope, o.Title, o.Content, o.TopicKey}, "\x00")))
	return hex.EncodeToString(sum[:])
}

// Import saves into s every observation of obs that s does not hold yet and
// reports how many it added. Running it twice adds nothing the second time.
func Import(ctx context.Context, s Store, obs []Observation) (int, error) {
	have, err := s.Export(ctx, "")
	if err != nil {
		return 0, err
	}
	known := make(map[string]bool, len(have))
	for _, o := range have {
		known[identity(o)] = true
	}
	added := 0
	for _, o := range obs {
		id := identity(o)
		if known[id] {
			continue
		}
		if _, err := s.Save(ctx, o); err != nil {
			return added, err
		}
		known[id] = true
		added++
	}
	return added, nil
}

// Digest is the identity of the observations of a store: how many and an
// order-independent hash of their content, for comparing two stores.
func Digest(obs []Observation) (count int, hash string) {
	ids := make([]string, len(obs))
	for i, o := range obs {
		ids[i] = identity(o)
	}
	slices.Sort(ids)
	sum := sha256.Sum256([]byte(strings.Join(ids, "\n")))
	return len(obs), hex.EncodeToString(sum[:])
}
