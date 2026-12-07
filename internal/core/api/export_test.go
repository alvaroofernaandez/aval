//go:build unix

package api

// WithPeerUID makes the server accept only uid, as if the test ran as another user.
func WithPeerUID(o Options, uid int) Options {
	o.peerUID = func() int { return uid }
	return o
}
