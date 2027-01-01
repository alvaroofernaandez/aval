package api

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/agentstate"
	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// Options configure a server.
type Options struct {
	StateDir string // holds the lock and the model's store
	Socket   string // where to listen; see SocketPath
	Spawn    Spawner
	Build    string // the core's build version, reported by hello; empty: "dev"

	// Spend is the session spend in USD of the agent that runs in cwd since
	// the given time; false when it is not known. Nil: spend is never reported.
	Spend func(cwd string, since time.Time) (float64, bool)
	// Usage is the 7-day spend and limit share of each provider in use; the
	// same report `aval usage --json` prints. Nil: the usage method returns [].
	Usage func() ([]ProviderUsage, error)
	// UsageWindow is the open 5-hour block of each provider in use. Nil: the
	// usage.window method returns [].
	UsageWindow func() ([]WindowUsage, error)
	// UsageWeek is the 7-day view: days, agents and weekly limits. Nil: the
	// usage.week method returns empty lists.
	UsageWeek func() (WeekUsage, error)
	// DeckDirs are the directories that may hold *.deck.json for the repository
	// at root. Nil: only <root>/docs/decks.
	DeckDirs func(root string) []string
	// DeckSpec reads the slides of a *.deck.json spec as `aval deck` does,
	// validating it; its error is the spec's, a bad request. Nil: the slides
	// are decoded without validation.
	DeckSpec func(r io.Reader) ([]DeckSlide, error)
	// DeckCheck reads and validates a *.deck.json spec as `aval deck check`
	// does and returns every problem, nil for a valid spec. Nil: decks.check
	// is internal.
	DeckCheck func(r io.Reader) []DeckProblem
	// DeckBuild builds the spec into pdf as `aval deck build` does, calling
	// step as each of validate, render, layout and print starts. Problems are
	// the spec's fault (a validation or layout failure, nothing written); an
	// error is any other failure. Nil: decks.build is internal.
	DeckBuild func(spec, pdf string, step func(string)) ([]DeckProblem, error)
	// Memory searches the observations of the default memory store, newest
	// first. An error that matches ErrBadRequest is the caller's; any other is
	// internal. Nil: memory.search returns [].
	Memory func(ctx context.Context, p MemorySearchParams) ([]MemoryHit, error)
	// MemoryStore names the store Memory reads, for memory.status ("sqlite",
	// "engram").
	MemoryStore string
	// RunsDir is the run store `aval run --task` writes (<id>.json files),
	// another process's. Empty: runs.ls returns [] and run.changed never fires.
	RunsDir string
	// Hub holds the sources of the hub's read-only methods.
	Hub Hub
	// Notify tells the person about agents that are blocked or done; core
	// points its Focused at the clients' focus reports. Nil: no notifications.
	Notify *agentstate.Dispatcher
	// NotifyPath is the notify.toml notify.get reports.
	NotifyPath string
	// NotifyLoad reads notify.toml; notify.get and notify.set adopt it first,
	// so a hand edit is neither hidden nor overwritten. Nil: the live config.
	NotifyLoad func() (agentstate.Config, error)
	// NotifySave writes a config notify.set accepted; the live config changes
	// only when it succeeds. Nil: notify.set changes the live config only.
	NotifySave func(agentstate.Config) error
	// Now is the clock of agent states; time.Now when nil.
	Now       func() time.Time
	ReplayMax int // bytes of output kept per terminal for replay; DefaultReplayMax when 0

	connClosed  func()                          // called when a connection is done; tests set it
	pollHook    func(root string, started bool) // called as a repository poller starts or stops; tests set it
	runPollHook func(started bool)              // called as the runs poller starts or stops; tests set it
	peerUID     func() int                      // the uid allowed to connect: os.Getuid unless a test sets it
}

// Server is aval core behind its socket. It owns the model: every change is
// applied, then appended to the store, under mu.
type Server struct {
	o    Options
	ln   net.Listener
	lock *os.File

	mu        sync.Mutex
	model     model.Model
	store     *model.Store
	conns     map[*conn]bool
	subs      map[*conn]*subscriber
	live      map[model.ID]*live
	streams   map[model.ID]*stream // what each terminal printed, kept after it exits
	replayMax int
	panels    map[string]*panel // generative UI panels by id; memory only
	review    reviewState
	watches   map[string]*rootWatch // diff.changed pollers by repository root
	runs      *runPoller            // watches the run store while a client is subscribed
	nextPanel int
	next      int   // the number of the next terminal id
	failed    error // the first change that could not be recorded
	tracker   *agentstate.Tracker
	focused   atomic.Int32    // the connections whose window has the focus
	notifyMu  sync.Mutex      // serializes notify.set
	building  map[string]bool // the deck specs a decks.build is building
	closed    bool
	started   time.Time // when Listen ran, reported by hello
}

// Listen locks o.StateDir, loads and restores the model and listens on
// o.Socket (mode 0600, in a 0700 directory when it creates one). A state dir
// another server holds returns a *RunningError and touches nothing else.
func Listen(o Options) (*Server, error) {
	if o.peerUID == nil {
		o.peerUID = os.Getuid
	}
	if err := os.MkdirAll(o.StateDir, 0o700); err != nil {
		return nil, err
	}
	lock, err := lockDir(o.StateDir)
	if err != nil {
		return nil, err
	}
	s := &Server{o: o, lock: lock, conns: map[*conn]bool{}, subs: map[*conn]*subscriber{}, live: map[model.ID]*live{}, streams: map[model.ID]*stream{}, replayMax: cmp.Or(o.ReplayMax, DefaultReplayMax), panels: map[string]*panel{}, tracker: agentstate.NewTracker()}
	s.started = s.now().UTC()
	if o.Notify != nil {
		o.Notify.Focused = func() bool { return s.focused.Load() > 0 }
	}
	if err := s.open(); err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	s.restart()
	return s, nil
}

func (s *Server) open() error {
	store, m, err := model.Load(s.o.StateDir)
	if err != nil {
		return err
	}
	m = m.Restore()
	if err := store.Snapshot(m); err != nil { // Restore changed the model without events
		return err
	}
	s.store, s.model, s.next = store, m, nextID(m)
	ln, err := listen(s.o.Socket)
	if err != nil {
		return err
	}
	s.ln = ln
	return nil
}

// Serve accepts connections until Close, one goroutine each.
func (s *Server) Serve() error {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return nil
			}
			return err
		}
		go s.handle(c)
	}
}

// Close stops listening, closes every connection, kills every terminal and
// waits for its exit, snapshots the model and releases the lock. It returns
// any change that could not be recorded.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	for c := range s.conns {
		c.c.Close()
	}
	err := s.ln.Close()
	var kill []Terminal
	var done []chan struct{}
	for _, l := range s.live {
		l.closing = true
		if l.t != nil { // run kills the others once Spawn returns
			kill = append(kill, l.t)
		}
		done = append(done, l.done)
	}
	s.mu.Unlock()
	for _, t := range kill {
		err = errors.Join(err, t.Kill())
	}
	for _, d := range done {
		<-d
	}
	s.mu.Lock()
	err = errors.Join(err, s.failed, s.store.Snapshot(s.model))
	s.mu.Unlock()
	return errors.Join(err, s.lock.Close())
}

// conn is one client. Writes are serialised: responses and events share it.
type conn struct {
	c       net.Conn
	mu      sync.Mutex
	sub     *subscriber   // set by subscribe, on the handle goroutine
	focused bool          // its window has the focus; guarded by Server.mu
	gone    chan struct{} // closed when the client hangs up
}

func (c *conn) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err = c.c.Write(append(b, '\n'))
	return err
}

func (c *conn) reply(id uint64, result any, e *Error) {
	resp := Response{ID: id, Error: e}
	if e == nil && result != nil {
		b, err := json.Marshal(result)
		if err != nil {
			resp.Error = errorf(ErrInternal, "%v", err)
		}
		resp.Result = b
	}
	_ = c.send(resp) // a client gone mid-answer ends at its next read
}

type method func(s *Server, c *conn, params json.RawMessage) (any, *Error)

var methods = map[string]method{
	"ls":   (*Server).ls,
	"run":  (*Server).run,
	"send": (*Server).send,
	"wait": (*Server).wait,
	"kill": (*Server).kill,

	"resize": (*Server).resize,

	"model":       (*Server).modelSnapshot,
	"pane.split":  (*Server).paneSplit,
	"pane.close":  (*Server).paneClose,
	"pane.move":   (*Server).paneMove,
	"pane.resize": (*Server).paneResize,

	"workspace.new":    (*Server).workspaceNew,
	"workspace.rename": (*Server).workspaceRename,
	"tab.new":          (*Server).tabNew,
	"tab.rename":       (*Server).tabRename,

	"review.watch":   (*Server).reviewWatch,
	"review.unwatch": (*Server).reviewUnwatch,

	"ui.show":   (*Server).uiShow,
	"ui.ls":     (*Server).uiLs,
	"ui.answer": (*Server).uiAnswer,
	"ui.wait":   (*Server).uiWait,

	"task.new": (*Server).taskNew,
	"task.ls":  (*Server).taskLs,
	"task.rm":  (*Server).taskRm,

	"review.diff": (*Server).reviewDiff,
	"review.ls":   (*Server).reviewLs,
	"review.add":  (*Server).reviewAdd,
	"review.edit": (*Server).reviewEdit,
	"review.rm":   (*Server).reviewRm,
	"review.send": (*Server).reviewSend,

	"subscribe": (*Server).subscribe,

	"agents":       (*Server).agents,
	"usage":        (*Server).usage,
	"usage.window": (*Server).usageWindow,
	"usage.week":   (*Server).usageWeek,
	"focus":        (*Server).focus,

	"runs.ls": (*Server).runsLs,

	"memory.search": (*Server).memorySearch,
	"memory.status": (*Server).memoryStatus,

	"decks.ls":    (*Server).decksLs,
	"decks.get":   (*Server).decksGet,
	"decks.check": (*Server).decksCheck,
	"decks.build": (*Server).decksBuild,
	"plan.ls":     (*Server).planLs,

	"guard.levels":   (*Server).guardLevels,
	"guard.why":      (*Server).guardWhy,
	"secrets.ls":     (*Server).secretsLs,
	"relay.status":   (*Server).relayStatus,
	"relay.log":      (*Server).relayLog,
	"relay.note.set": (*Server).relayNoteSet,
	"doctor.run":     (*Server).doctorRun,
	"notes.ls":       (*Server).notesLs,
	"lessons.ls":     (*Server).lessonsLs,
	"backups.ls":     (*Server).backupsLs,
	"dev.ls":         (*Server).devLs,
	"update.check":   (*Server).updateCheck,
	"hooks.ls":       (*Server).hooksLs,
	"history.search": (*Server).historySearch,

	"notify.get": (*Server).notifyGet,
	"notify.set": (*Server).notifySet,
}

// handle serves one connection: a hello with this Version first, then any
// method. A refused peer or a failed handshake is answered, then closed.
func (s *Server) handle(nc net.Conn) {
	c := &conn{c: nc, gone: make(chan struct{})}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		nc.Close()
		return
	}
	s.conns[c] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.conns, c)
		s.unsubscribe(c)
		if c.focused {
			s.focused.Add(-1)
		}
		s.mu.Unlock()
		nc.Close()
		if s.o.connClosed != nil {
			s.o.connClosed()
		}
	}()
	uid, err := connPeerUID(nc)
	allowed := errors.Is(err, errNoPeerCred) || (err == nil && uid == s.o.peerUID())
	stop := make(chan struct{})
	defer close(stop)
	lines := s.read(c, stop)
	hello := false
	var writer chan struct{} // closed when the connection ends
	for line := range lines {
		var req Request
		var result any
		var e *Error
		switch err := json.Unmarshal(line, &req); {
		case err != nil:
			e = errorf(ErrBadRequest, "%v", err)
		case !allowed:
			e = ErrPeer
		case req.Method == "hello":
			result, e = s.hello(req.Params)
			hello = e == nil
		case !hello:
			e = ErrHandshake
		case methods[req.Method] == nil:
			e = errorf(ErrBadRequest, "unknown method %q", req.Method)
		default:
			result, e = methods[req.Method](s, c, req.Params)
		}
		c.reply(req.ID, result, e)
		if c.sub != nil && writer == nil {
			writer = make(chan struct{})
			defer close(writer)
			go s.write(c, writer)
		}
		if !hello {
			return
		}
	}
}

func (s *Server) hello(params json.RawMessage) (any, *Error) {
	var h Hello
	if err := json.Unmarshal(params, &h); err != nil || h.Version != Version {
		return nil, errorf(ErrVersion, "the client speaks version %d, this core %d", h.Version, Version)
	}
	names := slices.Sorted(maps.Keys(methods))
	names = slices.Insert(names, 0, "hello")
	slices.Sort(names)
	return Hello{Version: Version, Build: cmp.Or(s.o.Build, "dev"), Methods: names, Events: Events(), Started: s.started}, nil
}

// errNoPeerCred is an OS whose peer credentials syscall does not reach: the
// 0700 directory and the 0600 socket are the only check there.
var errNoPeerCred = errors.New("api: peer credentials not available on this OS")

// control runs f on the socket's file descriptor.
func control(c *net.UnixConn, f func(fd int) error) error {
	rc, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var ferr error
	if err := rc.Control(func(fd uintptr) { ferr = f(int(fd)) }); err != nil {
		return err
	}
	return ferr
}

// pending bounds the requests read ahead of the one being answered. Reading
// ahead is how a request that blocks (wait) notices its client hang up.
const pending = 16

// read feeds c's lines to the handle loop and closes c.gone, and the channel,
// when the client hangs up. It ends with the connection, or when handle closes
// stop.
func (s *Server) read(c *conn, stop <-chan struct{}) <-chan []byte {
	lines := make(chan []byte, pending)
	go func() {
		defer close(lines)
		defer close(c.gone)
		r := bufio.NewScanner(c.c)
		r.Buffer(nil, MaxLine)
		for r.Scan() {
			select {
			case lines <- slices.Clone(r.Bytes()):
			case <-stop:
				return
			}
		}
	}()
	return lines
}
