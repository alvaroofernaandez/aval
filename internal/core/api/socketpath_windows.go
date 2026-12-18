package api

// SocketPath is where the server listens on Windows: the named pipe
// \\.\pipe\aval-core-<user SID>, one per user; env and stateDir are not used.
// Without a readable SID the name has none, and Listen fails on the same
// lookup.
func SocketPath(_ func(string) string, _ string) string {
	sid, _ := UserSID()
	return `\\.\pipe\aval-core-` + sid
}
