package memory

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Memory is the in-memory adapter: the reference behaviour of the port.
type Memory struct {
	mu   sync.Mutex
	obs  []Observation
	next int
}

// matches reports whether every word of text is in the title or content of o.
func matches(o Observation, text string) bool {
	hay := strings.ToLower(o.Title + "\n" + o.Content)
	for _, w := range strings.Fields(strings.ToLower(text)) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

func (m *Memory) Save(ctx context.Context, o Observation) (Observation, error) {
	if err := validate(o); err != nil {
		return Observation{}, err
	}
	o = withDefaults(o)
	m.mu.Lock()
	defer m.mu.Unlock()
	if o.TopicKey != "" {
		for i, e := range m.obs {
			if e.Project == o.Project && e.TopicKey == o.TopicKey {
				o.ID = e.ID
				m.obs[i] = o
				return o, nil
			}
		}
	}
	m.next++
	o.ID = strconv.Itoa(m.next)
	m.obs = append(m.obs, o)
	return o, nil
}

func (m *Memory) Search(ctx context.Context, q Query) ([]Observation, error) {
	if strings.TrimSpace(q.Text) == "" {
		return nil, ErrEmpty
	}
	return m.find(q), nil
}

func (m *Memory) find(q Query) []Observation {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Observation
	for _, o := range slices.Backward(m.obs) {
		if (q.Project == "" || o.Project == q.Project) && (q.Type == "" || o.Type == q.Type) && matches(o, q.Text) {
			out = append(out, o)
			if q.Limit > 0 && len(out) == q.Limit {
				break
			}
		}
	}
	return out
}

func (m *Memory) Context(ctx context.Context, project string) (string, error) {
	var b strings.Builder
	for _, o := range m.find(Query{Project: project, Limit: 20}) {
		fmt.Fprintf(&b, "- [%s] %s: %s\n", o.Type, o.Title, o.Content)
	}
	return b.String(), nil
}

func (m *Memory) SessionSummary(ctx context.Context, project, summary string) (Observation, error) {
	return m.Save(ctx, Observation{Project: project, Type: TypeSummary, Title: "Session summary", Content: summary})
}

func (m *Memory) Export(ctx context.Context, project string) ([]Observation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Observation
	for _, o := range m.obs {
		if project == "" || o.Project == project {
			out = append(out, o)
		}
	}
	return out, nil
}
