//go:build unix

package api

// WithPeerUID makes the server accept only uid, as if the test ran as another user.
func WithPeerUID(o Options, uid int) Options {
	o.peerUID = func() int { return uid }
	return o
}

// WithConnClosed calls f each time the server is done with a connection.
func WithConnClosed(o Options, f func()) Options {
	o.connClosed = f
	return o
}

// WithPollers calls f(root, true) when a repository poller starts and
// f(root, false) when it stops.
func WithPollers(o Options, f func(root string, started bool)) Options {
	o.pollHook = f
	return o
}

// WithRunPoller calls f(true) when the runs poller starts and f(false) when it stops.
func WithRunPoller(o Options, f func(started bool)) Options {
	o.runPollHook = f
	return o
}
