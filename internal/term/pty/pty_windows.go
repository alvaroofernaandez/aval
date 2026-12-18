//go:build windows

package pty

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Initial size of the pseudo console; the owner resizes it.
const (
	conptyCols = 80
	conptyRows = 24
)

// conPty is a program on a Windows pseudo console (ConPTY, CreatePseudoConsole).
// os/exec cannot attach one, so the process is created with CreateProcess and
// a PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE attribute.
//
// ConPTY keeps the output pipe open until the console is closed, so a watcher
// closes the console when the program exits: that is what makes Read fail with
// EOF, as the Unix PTY does on its own.
type conPty struct {
	console windows.Handle // HPCON
	in      *os.File       // our write end of the program's stdin
	out     *os.File       // our read end of the program's stdout
	process windows.Handle
	job     windows.Handle // holds the program and what it starts

	exited    chan struct{} // closed by the watcher, after code is set
	code      uint32
	closeOnce sync.Once
}

// startPty runs cmd (Path, Args, Dir and Env) on a new ConPTY, at rows by cols
// unless both are 0.
func startPty(cmd *exec.Cmd, rows, cols uint16) (Pty, error) {
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, fmt.Errorf("pty: stdin pipe: %w", err)
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		windows.CloseHandle(inRead)
		windows.CloseHandle(inWrite)
		return nil, fmt.Errorf("pty: stdout pipe: %w", err)
	}
	var console windows.Handle
	size := windows.Coord{X: conptyCols, Y: conptyRows}
	if rows != 0 || cols != 0 {
		size = windows.Coord{X: int16(min(cols, math.MaxInt16)), Y: int16(min(rows, math.MaxInt16))}
	}
	err := windows.CreatePseudoConsole(size, inRead, outWrite, 0, &console)
	// The console holds its own references to the ends it uses.
	windows.CloseHandle(inRead)
	windows.CloseHandle(outWrite)
	if err != nil {
		windows.CloseHandle(inWrite)
		windows.CloseHandle(outRead)
		return nil, fmt.Errorf("pty: create pseudo console: %w", err)
	}

	process, job, err := createProcessOn(console, cmd)
	if err != nil {
		windows.ClosePseudoConsole(console)
		windows.CloseHandle(inWrite)
		windows.CloseHandle(outRead)
		return nil, err
	}
	p := &conPty{
		console: console,
		in:      os.NewFile(uintptr(inWrite), "conpty-in"),
		out:     os.NewFile(uintptr(outRead), "conpty-out"),
		process: process,
		job:     job,
		exited:  make(chan struct{}),
	}
	go p.watch()
	return p, nil
}

// createProcessOn starts cmd attached to console, inside a new job object, and
// returns the process and job handles.
func createProcessOn(console windows.Handle, cmd *exec.Cmd) (windows.Handle, windows.Handle, error) {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, 0, fmt.Errorf("pty: attribute list: %w", err)
	}
	defer attrs.Delete()
	// The attribute value is the HPCON itself, not a pointer to it.
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&console)), unsafe.Sizeof(console)); err != nil {
		return 0, 0, fmt.Errorf("pty: attach pseudo console: %w", err)
	}

	app, err := windows.UTF16PtrFromString(cmd.Path)
	if err != nil {
		return 0, 0, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(cmd.Args))
	if err != nil {
		return 0, 0, err
	}
	var dir *uint16
	if cmd.Dir != "" {
		if dir, err = windows.UTF16PtrFromString(cmd.Dir); err != nil {
			return 0, 0, err
		}
	}
	var env *uint16
	// Suspended until it is in the job, so nothing it starts escapes the job.
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_SUSPENDED)
	if cmd.Env != nil {
		if env, err = environmentBlock(cmd.Env); err != nil {
			return 0, 0, err
		}
		flags |= windows.CREATE_UNICODE_ENVIRONMENT
	}

	var si windows.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	si.ProcThreadAttributeList = attrs.List()
	// Null std handles: without this flag a child of a redirected parent (go
	// test, CI) writes to the parent's pipes instead of the pseudo console.
	si.Flags = windows.STARTF_USESTDHANDLES
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(app, line, nil, nil, false, flags, env, dir, &si.StartupInfo, &pi); err != nil {
		return 0, 0, fmt.Errorf("pty: start %s: %w", cmd.Path, err)
	}
	job, err := runInJob(pi)
	if err != nil {
		return 0, 0, fmt.Errorf("pty: job for %s: %w", cmd.Path, err)
	}
	return pi.Process, job, nil
}

// runInJob puts the suspended process in a new kill job and resumes it. On
// failure the process is ended and its handles closed.
func runInJob(pi windows.ProcessInformation) (windows.Handle, error) {
	defer windows.CloseHandle(pi.Thread)
	job, err := newKillJob()
	if err == nil {
		err = windows.AssignProcessToJobObject(job, pi.Process)
	}
	if err == nil {
		_, err = windows.ResumeThread(pi.Thread)
	}
	if err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Process)
		if job != 0 {
			windows.CloseHandle(job)
		}
		return 0, err
	}
	return job, nil
}

// newKillJob is a job object that ends every process in it when its last
// handle closes, so a crash of aval leaves no program behind either.
func newKillJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

// environmentBlock is env as a UTF-16 block: each entry NUL-terminated, then
// one more NUL.
func environmentBlock(env []string) (*uint16, error) {
	var block []uint16
	for _, kv := range env {
		u, err := windows.UTF16FromString(kv) // rejects an embedded NUL
		if err != nil {
			return nil, err
		}
		block = append(block, u...)
	}
	block = append(block, 0)
	if len(env) == 0 {
		block = append(block, 0)
	}
	return &block[0], nil
}

// watch waits for the program, records its exit code and closes the console so
// the reader sees the end of the output.
func (p *conPty) watch() {
	_, _ = windows.WaitForSingleObject(p.process, windows.INFINITE)
	_ = windows.GetExitCodeProcess(p.process, &p.code)
	close(p.exited)
	p.closeConsole()
}

// closeConsole closes the pseudo console once, off the caller's goroutine:
// ClosePseudoConsole can block until the pending output is read.
func (p *conPty) closeConsole() {
	p.closeOnce.Do(func() { go windows.ClosePseudoConsole(p.console) })
}

func (p *conPty) Read(b []byte) (int, error)  { return p.out.Read(b) }
func (p *conPty) Write(b []byte) (int, error) { return p.in.Write(b) }

func (p *conPty) Resize(rows, cols uint16) error {
	size := windows.Coord{X: int16(min(cols, math.MaxInt16)), Y: int16(min(rows, math.MaxInt16))}
	return windows.ResizePseudoConsole(p.console, size)
}

// Wait blocks until the program exits; a non-zero exit code is an error.
func (p *conPty) Wait() error {
	<-p.exited
	if p.code != 0 {
		return fmt.Errorf("pty: exit status %d", p.code)
	}
	return nil
}

func (p *conPty) ExitCode() int {
	select {
	case <-p.exited:
		return int(p.code)
	default:
		return -1
	}
}

// killedCode is the exit code of a killed program: 128 plus SIGKILL, as on unix.
const killedCode = 137

// Kill ends the job, children included, even after the program itself exited.
func (p *conPty) Kill() error {
	return windows.TerminateJobObject(p.job, killedCode)
}

// Close ends the program if it still runs and releases the console, both pipes
// and the process handle.
func (p *conPty) Close() error {
	_ = p.Kill()
	<-p.exited
	p.closeConsole()
	err := errors.Join(p.in.Close(), p.out.Close())
	_ = windows.CloseHandle(p.process)
	_ = windows.CloseHandle(p.job)
	return err
}
