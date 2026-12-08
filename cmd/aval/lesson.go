package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/alvaroofernaandez/aval/internal/agent/lessons"
)

const lessonUsage = "usage: aval lesson add NAME [--paths GLOB]... [--commands REGEX]... [--body-file FILE|-] [--payload FILE] [--force]\n" +
	"       aval lesson test NAME --payload FILE\n" +
	"       aval lesson list"

var (
	errLessonName     = errors.New("lesson: name must be lower case letters, digits, '.', '_' or '-'")
	errLessonNoEditor = errors.New("lesson: no body file and $EDITOR is not set")
)

// lessonDeps is the machine `aval lesson add` edits on.
type lessonDeps struct {
	// edit opens path in editor and returns when it closes.
	edit func(editor, path string) error
}

func realLessonDeps() lessonDeps {
	return lessonDeps{edit: func(editor, path string) error {
		argv := strings.Fields(editor)
		if len(argv) == 0 {
			return errLessonNoEditor
		}
		cmd := exec.Command(argv[0], append(argv[1:], path)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}}
}

// runLessonReal is runLesson with the real editor.
func runLessonReal(sub []string, c cmdIO) error { return runLesson(sub, c, realLessonDeps()) }

// runLesson runs `aval lesson add|test|list` on the folder the lessons hook
// reads: $AVAL_LESSONS_DIR, else ~/.claude/lessons.
func runLesson(sub []string, c cmdIO, d lessonDeps) error {
	dir := lessonsOptions(c.env).Dir
	switch {
	case len(sub) == 1 && sub[0] == "list":
		return lessonList(dir, c.stdout)
	case len(sub) >= 2 && sub[0] == "add":
		return lessonAdd(sub[1], sub[2:], dir, c, d)
	case len(sub) >= 2 && sub[0] == "test":
		return lessonTest(sub[1], sub[2:], dir, c.stdout)
	}
	return newUsage(lessonUsage)
}

// multiFlag is a flag that may be given several times.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

type lessonOpts struct {
	paths, commands   multiFlag
	bodyFile, payload string
	test, force       bool
}

func parseLessonOpts(args []string) (lessonOpts, bool) {
	var o lessonOpts
	set := flag.NewFlagSet("lesson", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.Var(&o.paths, "paths", "")
	set.Var(&o.commands, "commands", "")
	set.StringVar(&o.bodyFile, "body-file", "", "")
	set.StringVar(&o.payload, "payload", "", "")
	set.BoolVar(&o.test, "test", false, "")
	set.BoolVar(&o.force, "force", false, "")
	if set.Parse(args) != nil || set.NArg() != 0 {
		return o, false
	}
	return o, true
}

func lessonAdd(name string, args []string, dir string, c cmdIO, d lessonDeps) error {
	o, ok := parseLessonOpts(args)
	if !ok || o.test && o.payload == "" {
		return newUsage(lessonUsage)
	}
	if !lessons.ValidName(name) {
		return errLessonName
	}
	file := filepath.Join(dir, name+".md")
	if _, err := os.Stat(file); err == nil && !o.force {
		return &fs.PathError{Op: "add", Path: file, Err: fs.ErrExist}
	}

	spec := lessons.Spec{Paths: o.paths, Commands: o.commands}
	var err error
	if o.bodyFile != "" {
		spec.Body, err = readLessonBody(o.bodyFile, c.stdin)
	} else {
		spec, err = editLesson(spec, c.env, d)
	}
	if err != nil {
		return err
	}
	if err := lessons.Validate(spec); err != nil {
		return err
	}
	if o.payload != "" {
		raw, err := os.ReadFile(o.payload)
		if err != nil {
			return err
		}
		l, _ := lessons.Parse(name, lessons.Render(spec))
		if _, err := lessons.Test(l, raw); err != nil {
			return err
		}
	}
	if err := writeLesson(file, lessons.Render(spec), o.force); err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.stdout, "saved %s: %d of %d characters\n", name, utf8.RuneCountInString(spec.Body), lessons.MaxBody)
	return err
}

func readLessonBody(path string, stdin io.Reader) (string, error) {
	var b []byte
	var err error
	if path == "-" {
		b, err = io.ReadAll(io.LimitReader(stdin, 1<<20))
	} else {
		b, err = os.ReadFile(path)
	}
	return strings.TrimSpace(string(b)), err
}

// writeLesson creates file, or replaces it when force is set.
func writeLesson(file, text string, force bool) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	mode := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if force {
		mode = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(file, mode, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// editLesson opens a template, carrying the triggers already given, in
// $EDITOR (else $VISUAL) and reads back what was saved.
func editLesson(seed lessons.Spec, env func(string) string, d lessonDeps) (lessons.Spec, error) {
	editor := env("EDITOR")
	if editor == "" {
		editor = env("VISUAL")
	}
	if editor == "" {
		return seed, errLessonNoEditor
	}
	tmp, err := os.CreateTemp("", "aval-lesson-*.md")
	if err != nil {
		return seed, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(lessonTemplate(seed))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return seed, err
	}
	if err := d.edit(editor, tmp.Name()); err != nil {
		return seed, err
	}
	b, err := os.ReadFile(tmp.Name())
	if err != nil {
		return seed, err
	}
	spec, ok := lessons.ParseSpec(string(b))
	if !ok {
		return seed, lessons.ErrNoTrigger
	}
	return spec, nil
}

func lessonTemplate(s lessons.Spec) string {
	var b strings.Builder
	b.WriteString("---\n" +
		"# triggers: path globs matched against the file an edit touches, e.g. '**/*.tsx'\n" +
		"# commands: regexes matched against a Bash command, e.g. '^docker (run|compose)'\n" +
		"# The body below the second --- is injected when one fires: at most 1200 characters.\n")
	for _, sec := range []struct {
		key  string
		vals []string
	}{{"triggers", s.Paths}, {"commands", s.Commands}} {
		b.WriteString(sec.key + ":\n")
		for _, v := range sec.vals {
			b.WriteString("  - '" + v + "'\n")
		}
	}
	b.WriteString("---\n")
	return b.String()
}

func lessonTest(name string, args []string, dir string, out io.Writer) error {
	o, ok := parseLessonOpts(args)
	if !ok || o.payload == "" || !lessons.ValidName(name) {
		return newUsage(lessonUsage)
	}
	src, err := os.ReadFile(filepath.Join(dir, name+".md"))
	if err != nil {
		return err
	}
	l, ok := lessons.Parse(name, string(src))
	if !ok {
		return lessons.ErrNoTrigger
	}
	raw, err := os.ReadFile(o.payload)
	if err != nil {
		return err
	}
	res, terr := lessons.Test(l, raw)
	fired := 0
	for _, r := range res {
		verdict := "quiet"
		if r.Fired {
			verdict = "fires"
			fired++
		}
		fmt.Fprintf(out, "%s  %s\n", verdict, r.Target)
	}
	if len(res) > 0 {
		fmt.Fprintf(out, "%d fire, %d quiet\n", fired, len(res)-fired)
	}
	return terr
}

func lessonList(dir string, out io.Writer) error {
	tw := tabwriter.NewWriter(out, 0, 8, 2, ' ', 0)
	for _, l := range lessons.Load(dir) {
		var trig []string
		if len(l.Paths) > 0 {
			trig = append(trig, "paths: "+strings.Join(l.Paths, ", "))
		}
		if len(l.CommandSrc) > 0 {
			trig = append(trig, "commands: "+strings.Join(l.CommandSrc, ", "))
		}
		fmt.Fprintf(tw, "%s\t%d/%d\t%s\n", l.Name, utf8.RuneCountInString(l.Body), lessons.MaxBody, strings.Join(trig, "  "))
	}
	return tw.Flush()
}
