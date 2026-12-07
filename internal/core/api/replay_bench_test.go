//go:build unix

package api_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// BenchmarkReplay times an attach: from the subscribe request to the last
// replayed byte reaching the client, over the real socket. The acceptance
// bound for api.DefaultReplayMax is 50 ms per op.
func BenchmarkReplay(b *testing.B) {
	for _, size := range []int{16 << 10, 64 << 10, api.DefaultReplayMax, 1 << 20} {
		b.Run(fmt.Sprintf("%dKiB", size>>10), func(b *testing.B) {
			var fs fakes
			sock := start(b, api.Options{Spawn: fs.spawn, ReplayMax: size})
			c := dial(b, sock)
			var r api.RunResult
			if err := c.Call("run", api.RunParams{Command: []string{"yes"}, Cwd: "/w"}, &r); err != nil {
				b.Fatal(err)
			}
			fs.term(0).sink.Output(bytes.Repeat([]byte("y\n"), size/2))
			b.SetBytes(int64(size))
			b.ResetTimer()
			for range b.N {
				sub := dial(b, sock)
				if err := sub.SubscribeReplay(); err != nil {
					b.Fatal(err)
				}
				for got := 0; got < size; {
					e, err := sub.Next()
					if err != nil {
						b.Fatal(err)
					}
					got += len(e.Data)
				}
				sub.Close()
			}
		})
	}
}
