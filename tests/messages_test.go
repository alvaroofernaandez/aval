package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The one place that pins the text a person reads. Everywhere else a test
// asserts which error happened (errors.Is, errors.As) or what was written, never
// the wording: the hygiene rule in test_hygiene_test.go fails on err.Error()
// comparisons outside this file.
//
// Every case runs the real binary in a throwaway HOME and compares stderr byte
// for byte, after the scratch paths are folded into placeholders: HOME for the
// home directory, DIR for the scratch directory the command runs in, CONFIG for
// aval's config file. tests/ imports nothing internal (ADR 0002), so the binary
// is the surface. Cases are grouped by surface, the unit a translation extends
// (odd/tasks/i18n.md): one table per surface, one row per message.
//
// The text inside the TUI (the welcome screen's path check, the dev screen) is
// pinned by the screen tests in internal/ui, which render the view.

// msgCase is one message: the command that prints it and the exact stderr.
type msgCase struct {
	name   string
	setup  func(t *testing.T, dir, home string) // fixtures under dir or home; nil for none
	args   []string                             // "DIR" in an argument is the scratch directory
	env    []string                             // extra KEY=VALUE; "DIR" in a value is the scratch directory
	stdin  string
	unix   bool // the command is Unix only: on Windows it prints the WSL refusal instead
	code   int
	stderr string
	stdout string // pinned exactly when set
}

// configFile is where aval keeps its settings under home, per OS.
func configFile(home string) string {
	// isoEnv sets XDG_CONFIG_HOME to home/.config on every OS, and the config
	// package honours it before APPDATA, so the file is here on Windows too.
	return filepath.Join(home, ".config", "aval", "config")
}

// runMessages runs each case and compares its stderr exactly.
func runMessages(t *testing.T, cases []msgCase) {
	t.Helper()
	aval := avalBin(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.unix && runtime.GOOS == "windows" {
				t.Skip("Unix only; the Windows refusal is pinned in TestMessagesPlatform")
			}
			dir, home := t.TempDir(), t.TempDir()
			if c.setup != nil {
				c.setup(t, dir, home)
			}
			sub := func(s string) string { return strings.ReplaceAll(s, "DIR", dir) }
			args := make([]string, len(c.args))
			for i, a := range c.args {
				args[i] = sub(a)
			}
			env := []string{"AVAL_NO_UPDATE_CHECK=1"}
			for _, e := range c.env {
				env = append(env, sub(e))
			}
			r := run(dir, isoEnv(home, env...), c.stdin, aval, args...)
			fold := placeholders(home, dir)
			got := fold.Replace(r.Stderr)
			got = filepath.ToSlash(osErrorText(got))
			eq(t, "exit code\n"+r.Out(), c.code, r.Code)
			eq(t, "stderr", c.stderr, got)
			if c.stdout != "" {
				out := genID.ReplaceAllString(fold.Replace(r.Stdout), "gen-ID")
				eq(t, "stdout", c.stdout, filepath.ToSlash(osErrorText(out)))
			}
		})
	}
}

// placeholders folds the scratch paths into CONFIG, DIR and HOME, also in the
// form with symlinks resolved that a command gets from os.Getwd (macOS puts
// temp dirs under /var, a link to /private/var).
func placeholders(home, dir string) *strings.Replacer {
	pairs := []string{configFile(home), "CONFIG"}
	for _, p := range [][2]string{{dir, "DIR"}, {home, "HOME"}} {
		if real, err := filepath.EvalSymlinks(p[0]); err == nil && real != p[0] {
			pairs = append(pairs, real, p[1])
		}
		pairs = append(pairs, p[0], p[1])
	}
	return strings.NewReplacer(pairs...)
}

// osErrorText folds the Windows wording of a missing path into the Unix one:
// aval prints the operating system's error verbatim, and the pins cover aval's
// words, not the C runtime's.
// genID is a generation id: a content hash, so it differs per OS rendering.
var genID = regexp.MustCompile(`gen-[0-9a-f]{16}`)

func osErrorText(s string) string {
	return strings.NewReplacer(
		"The system cannot find the path specified.", "no such file or directory",
		"The system cannot find the file specified.", "no such file or directory",
	).Replace(s)
}

// emptyDir creates DIR/<name> with nothing in it.
func emptyDir(name string) func(t *testing.T, dir, home string) {
	return func(t *testing.T, dir, _ string) {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMessagesUsage(t *testing.T) {
	runMessages(t, []msgCase{
		{name: "install with an unknown flag", args: []string{"install", "--force"}, code: 1,
			stderr: "error: usage: aval install [--dry-run] [--yes] [--copy] [--profile NAME]: flag provided but not defined: -force\n"},
		{name: "install with a stray argument", args: []string{"install", "extra"}, code: 1,
			stderr: "error: usage: aval install [--dry-run] [--yes] [--copy] [--profile NAME]: unexpected argument \"extra\"\n"},
		{name: "deck without a subcommand", args: []string{"deck"}, code: 1, stderr: "error: usage:\n  aval deck build <spec.json> -o <out.pdf> [--plan <odd/tasks/plan.md>] [--open]\n  aval deck check <spec.json> [--json]  validate the spec (layouts, required fields, text limits);\n                                        --json prints {\"problems\": [{\"slide\", \"text\"}]}, exit 1 on any\n  aval deck example                     print a complete spec that uses every layout\n\nlayouts:\n  cards      2-4 side-by-side cards: title and text\n  checklist  2-6 things that are guaranteed or included\n  closing    last slide: title and an optional lede\n  compare    before and after: exactly 2 items\n  cover      first slide: title and an optional lede\n  flow       2-5 boxes joined by arrows, left to right\n  groups     1-4 groups: title, text and chips\n  section    divider between parts: title and an optional lede\n  statement  one big idea: title and lede\n  steps      2-5 numbered steps in order\n  table      2-4 columns and 1-8 rows of short cells\n  timeline   2-6 moments: tag is the time or label\n  tree       2-5 questions (title) leading to an answer (tag)\n\n"},
		{name: "release without a kind", args: []string{"release"}, code: 1, stderr: "error: usage: aval release <command>\n\n  status                 latest tags, unreleased commits, next suggested version\n  patch | minor | major  cut a stable release\n  rc | beta              cut the next prerelease of the upcoming version\n  promote                turn the latest rc into the stable release (same commit)\n  environment <tag>      the GitHub environment the tag publishes from (used by CI)\n  npm-tag <tag>          the npm dist-tag the tag publishes under (used by CI)\n  notes <tag>            the full release body: both notes, links pinned to the tag, the\n                         commit list from --commits <file> folded in (used by CI)\n\n  cut commands take --yes (skip the prompt) and --dry-run (show only)\n"},
		{name: "deps with an unknown layer", args: []string{"deps", "--layer", "kernel"}, code: 1,
			stderr: "error: unknown layer \"kernel\"; use harness, agent or env\nusage: aval deps [--json] [--layer harness|agent|env]\n"},
		{name: "deps with an unknown layer, Spanish", args: []string{"--lang", "es", "deps", "--layer", "kernel"}, code: 1,
			stderr: "error: capa desconocida \"kernel\"; use harness, agent o env\nuso: aval deps [--json] [--layer harness|agent|env]\n"},
		{name: "relay with an unknown subcommand", args: []string{"relay", "bogus"}, code: 1, stderr: "error: usage: aval relay status|log|doctor [--json] | pause|resume [--print]|enable|disable | note on|off | mcp | appserver [--sock <path>] [--thread <id>] [--text <capsule>] [--compact] | run [--task <text>] [--approve] -- <agent...> | simulate [--since 14d] [--sweep hard,coldmin] [--json] | compact|commit|notify|note|boundary\n"},
		{name: "config with an unknown subcommand", args: []string{"config", "bogus"}, code: 1, stderr: "error: unknown config command \"bogus\"; usage: aval config [list | get <key> | set <key> <value> | path]\n"},
		{name: "usage with an unknown grouping", args: []string{"usage", "--by", "week"}, code: 1, stderr: "error: usage: aval usage [--by project|session|day|consumer] [--window 5h|7d] [--json] [--check] [--rate-limits <file|->]\n"},
		{name: "kiri without up", args: []string{"kiri"}, unix: true, code: 1, stderr: "error: usage: aval kiri up    (make Docker ready on Kiri; idempotent, deletes nothing)\n"},
		{name: "docker without cleanup", args: []string{"docker"}, unix: true, code: 1, stderr: "error: usage: aval docker cleanup [--dry-run]    (safe prunes on the kiri context only)\n"},
		{name: "pdf without a subcommand", args: []string{"pdf"}, code: 1, stderr: "error: usage:\n  aval pdf init <project-dir> [asset flags]    scaffold a PDF report project\n  aval pdf assets [project-dir] [asset flags]  build <project-dir>/assets/brand.css\nasset flags:\n  --brand-dir <dir>   logo, banner.png and <name>.* portraits (default: brand)\n  --people a,b        portrait names\n  --logo-file <name>  logo inside --brand-dir (default: logo.png)\n  --ink r,g,b         dark logo colourway (default: 23,20,31)\n  --accent r,g,b      branded logo colourway (default: 110,59,106)\n"},
	})
}

func TestMessagesPlatform(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the refusal of a Unix-only command prints on Windows only")
	}
	runMessages(t, []msgCase{
		{name: "kiri on windows", args: []string{"kiri"}, code: 1,
			stderr: "error: aval kiri is not supported on windows: Kiri is a macOS Docker runtime. Use WSL for it\n"},
	})
}

func TestMessagesConfig(t *testing.T) {
	unknownKey := func(t *testing.T, _, home string) { write(t, configFile(home), "bogus = 1\n") }
	const valid = "repo, theme, background, glyphs, motion, update_check, language"
	runMessages(t, []msgCase{
		{name: "get an unknown key, Spanish", args: []string{"config", "get", "bogus"}, env: []string{"AVAL_LANG=es"}, code: 1,
			stderr: "error: clave de configuración desconocida \"bogus\". Válidas: " + valid + "\n"},
		{name: "config with an unknown subcommand, Spanish", args: []string{"config", "bogus"}, env: []string{"AVAL_LANG=es"}, code: 1,
			stderr: "error: comando de config desconocido \"bogus\"; uso: aval config [list | get <key> | set <key> <value> | path]\n"},
		{name: "config with --lang es", args: []string{"--lang", "es", "config", "bogus"}, code: 1,
			stderr: "error: comando de config desconocido \"bogus\"; uso: aval config [list | get <key> | set <key> <value> | path]\n"},
		{name: "list with an unknown key in the file", setup: unknownKey, args: []string{"config", "list"},
			stdout: "repo                  default\ntheme          aval   default\nbackground     auto   default\nglyphs         auto   default\nmotion         auto   default\nupdate_check   off    env\nlanguage       en     env\n\nunknown key \"bogus\" (file:1)\n"},
		{name: "list with an unknown key in the file, Spanish", setup: unknownKey, args: []string{"config", "list"}, env: []string{"AVAL_LANG=es"},
			stdout: "repo                  default\ntheme          aval   default\nbackground     auto   default\nglyphs         auto   default\nmotion         auto   default\nupdate_check   off    env\nlanguage       es     env\n\nclave desconocida \"bogus\" (file:1)\n"},
		{name: "get an unknown key", args: []string{"config", "get", "bogus"}, code: 1, stderr: "error: unknown config key \"bogus\". Valid: repo, theme, background, glyphs, motion, update_check, language\n"},
		{name: "set a misspelt theme", args: []string{"config", "set", "theme", "catpuccin"}, code: 1, stderr: "error: config: CONFIG: theme = \"catpuccin\" is not a theme. Valid: aval, aval-dark, aval-light, terminal, mono, catppuccin, catppuccin-mocha, catppuccin-latte, catppuccin-frappe, catppuccin-macchiato, tokyo-night, tokyo-night-storm, tokyo-night-day, gruvbox, gruvbox-dark, gruvbox-light, dracula, dracula-alucard, nord, kanagawa, kanagawa-wave, kanagawa-dragon, kanagawa-lotus, rose-pine, rose-pine-moon, rose-pine-dawn, solarized, solarized-dark, solarized-light, one-dark, one-light, everforest, everforest-dark, everforest-light. Did you mean catppuccin?\n"},
		{name: "set a theme by its prefix", args: []string{"config", "set", "theme", "tokio"}, code: 1, stderr: "error: config: CONFIG: theme = \"tokio\" is not a theme. Valid: aval, aval-dark, aval-light, terminal, mono, catppuccin, catppuccin-mocha, catppuccin-latte, catppuccin-frappe, catppuccin-macchiato, tokyo-night, tokyo-night-storm, tokyo-night-day, gruvbox, gruvbox-dark, gruvbox-light, dracula, dracula-alucard, nord, kanagawa, kanagawa-wave, kanagawa-dragon, kanagawa-lotus, rose-pine, rose-pine-moon, rose-pine-dawn, solarized, solarized-dark, solarized-light, one-dark, one-light, everforest, everforest-dark, everforest-light. Did you mean tokyo-night?\n"},
		{name: "a bad --theme", args: []string{"--theme", "tokio-night", "doctor"}, code: 1, stderr: "error: invalid --theme: theme = \"tokio-night\" is not a theme. Valid: aval, aval-dark, aval-light, terminal, mono, catppuccin, catppuccin-mocha, catppuccin-latte, catppuccin-frappe, catppuccin-macchiato, tokyo-night, tokyo-night-storm, tokyo-night-day, gruvbox, gruvbox-dark, gruvbox-light, dracula, dracula-alucard, nord, kanagawa, kanagawa-wave, kanagawa-dragon, kanagawa-lotus, rose-pine, rose-pine-moon, rose-pine-dawn, solarized, solarized-dark, solarized-light, one-dark, one-light, everforest, everforest-dark, everforest-light. Did you mean tokyo-night?\n"},
	})
}

// The language setting. isoEnv pins AVAL_LANG=en, so a row that wants
// detection drops it and sets the locale itself.
func TestMessagesLanguage(t *testing.T) {
	badFile := func(t *testing.T, _, home string) { write(t, configFile(home), "language = esp\n") }
	detectSpanish := []string{"AVAL_LANG", "LC_ALL", "LC_MESSAGES", "LANG=es_ES.UTF-8"}
	runMessages(t, []msgCase{
		{name: "a bad language in the file", setup: badFile, args: []string{"config", "list"}, code: 0,
			stderr: "warning: config: CONFIG:1: language = \"esp\" is not a valid language. Valid: auto, en, es. Did you mean es?\n"},
		{name: "a bad language in the file, Spanish locale", setup: badFile, args: []string{"config", "list"}, env: detectSpanish, code: 0,
			stderr: "warning: config: CONFIG:1: language = \"esp\" no es un idioma válido. Valores válidos: auto, en, es. ¿Quiso decir es?\n"},
		{name: "a bad language in the file, AVAL_LANG=es", setup: badFile, args: []string{"config", "list"}, env: []string{"AVAL_LANG=es"}, code: 0,
			stderr: "warning: config: CONFIG:1: language = \"esp\" no es un idioma válido. Valores válidos: auto, en, es. ¿Quiso decir es?\n"},
		{name: "set a misspelt language", args: []string{"config", "set", "language", "esp"}, code: 1,
			stderr: "error: config: CONFIG: language = \"esp\" is not a valid language. Valid: auto, en, es. Did you mean es?\n"},
		{name: "a bad --lang", args: []string{"--lang", "esp", "doctor"}, code: 1,
			stderr: "error: invalid --lang: language = \"esp\" is not a valid language. Valid: auto, en, es. Did you mean es?\n"},
		{name: "a bad --lang on config", args: []string{"--lang", "esp", "config", "list"}, code: 1,
			stderr: "error: invalid --lang: language = \"esp\" is not a valid language. Valid: auto, en, es. Did you mean es?\n"},
		{name: "a bad --lang on sync", args: []string{"--lang", "esp", "sync"}, code: 1,
			stderr: "error: invalid --lang: language = \"esp\" is not a valid language. Valid: auto, en, es. Did you mean es?\n"},
	})
}

func TestMessagesRepository(t *testing.T) {
	writeCfg := func(t *testing.T, dir, home string) {
		emptyDir("empty")(t, dir, home)
		write(t, configFile(home), "repo = "+filepath.Join(dir, "empty")+"\n")
	}
	badManifest := func(t *testing.T, dir, _ string) {
		write(t, filepath.Join(dir, "repo", "install.manifest"), "[g]\nlabel = L\nplatforms = solaris\n")
	}
	runMessages(t, []msgCase{
		{name: "--repo points at no checkout", setup: emptyDir("empty"), args: []string{"doctor", "--repo", "DIR/empty"}, code: 1, stderr: "error: --repo points at DIR/empty, which is not an aval repository (no install.manifest)\n"},
		{name: "AVAL_REPO points at no checkout", setup: emptyDir("empty"), args: []string{"doctor"}, env: []string{"AVAL_REPO=DIR/empty"}, code: 1, stderr: "error: $AVAL_REPO points at DIR/empty, which is not an aval repository (no install.manifest)\n"},
		{name: "the config points at no checkout", setup: writeCfg, args: []string{"doctor"}, code: 1, stderr: "error: repo in config CONFIG points at DIR/empty, which is not an aval repository (no install.manifest)\n"},
		{name: "no checkout anywhere", args: []string{"doctor"}, code: 1, stderr: "error: cannot find the aval repository (install.manifest): run 'aval install --repo <path>' once from your checkout, or set AVAL_REPO\n"},
		{name: "a manifest with an unknown platform", setup: badManifest, args: []string{"install", "--yes", "--repo", "DIR/repo"}, code: 1, stderr: "error: manifest: line 3: unknown platform \"solaris\"\n"},
	})
}

func TestMessagesInstall(t *testing.T) {
	withProfile := func(t *testing.T, dir, _ string) {
		write(t, filepath.Join(dir, "repo", "install.manifest"),
			"[g]\nlabel = G\ndetail = d\nplatforms = all\n\ngone    .gone\n\n[profile.minimal]\nlabel = M\ndetail = d\ngroups = g\n")
	}
	missingSource := func(t *testing.T, dir, _ string) {
		write(t, filepath.Join(dir, "repo", "install.manifest"), "[g]\nlabel = G\ndetail = d\nplatforms = all\n\ngone    .gone\n")
	}
	runMessages(t, []msgCase{
		{name: "an unknown profile lists the valid ones", setup: withProfile, args: []string{"install", "--yes", "--profile", "nope", "--repo", "DIR/repo"}, code: 1, stderr: "error: manifest: unknown profile \"nope\" (valid: minimal)\n"},
		{name: "install without a terminal", setup: missingSource, args: []string{"install", "--repo", "DIR/repo"}, code: 1, stderr: "error: aval install needs a terminal. For scripts use: aval install --yes\n"},
		{name: "an action fails", setup: missingSource, args: []string{"install", "--yes", "--repo", "DIR/repo"}, code: 1, stderr: "error: 1 action(s) failed\n"},
		{name: "install without a terminal, Spanish", setup: missingSource, args: []string{"install", "--repo", "DIR/repo"}, env: []string{"AVAL_LANG=es"}, code: 1,
			stderr: "error: aval install necesita una terminal. Para scripts use: aval install --yes\n"},
		{name: "an action fails, Spanish", setup: missingSource, args: []string{"install", "--yes", "--repo", "DIR/repo"}, env: []string{"AVAL_LANG=es"}, code: 1, stderr: "error: falló 1 acción\n"},
	})
}

// A spec that breaks one rule per line of the message.
const badDeck = `{"title":"x","slides":[
{"layout":"cover","title":"Hello"},
{"layout":"cards","title":"","items":[{"title":"a","text":"` + "TEXT161" + `","tone":"red"},{"title":"b"},{"title":"c"},{"title":"d"},{"title":"e"},{"title":"f"}]},
{"layout":"cards","title":"` + "TITLE81" + `","items":[{"title":"a"},{"title":"b"}]},
{"layout":"timeline","title":"A day","items":[{"title":"a"},{"title":"b","tag":"t"}]},
{"layout":"table","title":"Decisions","columns":["a","b"],"rows":[["1","2"],["3"]]},
{"layout":"nope","title":"x"}
]}`

func TestMessagesDeck(t *testing.T) {
	spec := func(name, body string) func(t *testing.T, dir, home string) {
		return func(t *testing.T, dir, _ string) {
			body = strings.NewReplacer("TEXT161", strings.Repeat("x", 161), "TITLE81", strings.Repeat("x", 81)).Replace(body)
			write(t, filepath.Join(dir, name), body)
		}
	}
	tooMany := `{"title":"x","slides":[{"layout":"cover","title":"Hello"}` + strings.Repeat(`,{"layout":"section","title":"More"}`, 40) + `]}`
	good := `{"title":"x","slides":[{"layout":"cover","title":"Hello"}]}`
	runMessages(t, []msgCase{
		{name: "a spec with problems", setup: spec("bad.json", badDeck), args: []string{"deck", "check", "DIR/bad.json"}, code: 1, stderr: "error: the deck spec has problems:\n  slide 2 (cards): title is required\n  slide 2 (cards): needs 2 to 4 items, got 6\n  slide 2 (cards) item 1: text is 161 characters, the limit is 160\n  slide 2 (cards) item 1: tone \"red\" is not one of \"\", \"good\", \"warn\", \"muted\"\n  slide 3 (cards): title is 81 characters, the limit is 80\n  slide 4 (timeline) item 1: tag is required\n  slide 5 (table) row 2: has 1 cells, the table has 2 columns\n  slide 6: unknown layout \"nope\" (one of: cards, checklist, closing, compare, cover, flow, groups, section, statement, steps, table, timeline, tree)\n"},
		{name: "a spec with too many slides", setup: spec("many.json", tooMany), args: []string{"deck", "check", "DIR/many.json"}, code: 1, stderr: "error: the deck spec has problems:\n  a deck has at most 40 slides, this one has 41: split it\n"},
		{name: "a spec with an unknown field", setup: spec("typo.json", `{"title":"x","slides":[{"layout":"cover","title":"t","subtitle":"oops"}]}`),
			args: []string{"deck", "check", "DIR/typo.json"}, code: 1, stderr: "error: reading the deck spec: json: unknown field \"subtitle\"\n"},
		{name: "build without -o", setup: spec("good.json", good), args: []string{"deck", "build", "DIR/good.json"}, code: 1, stderr: "error: aval deck build needs -o <out.pdf>: where the deck is saved\n"},
		{name: "build to a non-PDF", setup: spec("good.json", good), args: []string{"deck", "build", "DIR/good.json", "-o", "DIR/x.png"}, code: 1, stderr: "error: the output must be a .pdf file, got DIR/x.png\n"},
		{name: "AVAL_CHROME points nowhere", setup: spec("good.json", good), args: []string{"deck", "build", "DIR/good.json", "-o", "DIR/x.pdf"},
			env: []string{"AVAL_CHROME=DIR/nope"}, code: 1, stderr: "error: AVAL_CHROME points at DIR/nope, which does not exist\n"},
	})
}

func TestMessagesUpdate(t *testing.T) {
	needTool(t, "git")
	dirty := func(t *testing.T, dir, _ string) {
		origin, clone := filepath.Join(dir, "origin.git"), filepath.Join(dir, "repo")
		git(t, dir, "init", "-q", "--bare", origin)
		git(t, dir, "clone", "-q", origin, clone)
		write(t, filepath.Join(clone, "install.manifest"), "[g]\nlabel = G\ndetail = d\nplatforms = all\n")
		git(t, clone, "add", "-A")
		git(t, clone, "commit", "-q", "-m", "init")
		git(t, clone, "push", "-q", "origin", "HEAD")
		write(t, filepath.Join(clone, "local.txt"), "edit\n")
	}
	runMessages(t, []msgCase{
		{name: "update over uncommitted changes", setup: dirty, args: []string{"update", "--repo", "DIR/repo"}, code: 1, stderr: "error: update: the repository has uncommitted changes; commit or stash them first\n"},
		{name: "a dry run over uncommitted changes", setup: dirty, args: []string{"update", "--dry-run", "--repo", "DIR/repo"}, code: 1, stderr: "error: update: the repository has uncommitted changes; commit or stash them first\n"},
	})
}

func TestMessagesTools(t *testing.T) {
	noBlock := func(t *testing.T, dir, _ string) {
		write(t, filepath.Join(dir, "repo", "install.manifest"), "[g]\nlabel = G\ndetail = d\nplatforms = all\n")
		write(t, filepath.Join(dir, "repo", "config", "claude", "CLAUDE.md"), "no markers here\n")
	}
	runMessages(t, []msgCase{
		{name: "rules sync without the shared block", setup: noBlock, args: []string{"rules", "sync", "--repo", "DIR/repo"}, code: 1, stderr: "error: rules sync: no block found in DIR/repo/config/claude/CLAUDE.md\n"},
		{name: "pdf assets with a missing brand dir", setup: emptyDir("project"), args: []string{"pdf", "assets", "DIR/project", "--brand-dir", "DIR/gone"}, code: 1, stderr: "error: Brand image directory not found: DIR/gone\n"},
		{name: "dev check with an unknown step", args: []string{"dev", "check", "--only", "nope"}, code: 1, stderr: "error: unknown step \"nope\" (steps: gofmt, vet, test, npm, actionlint, gitleaks)\n"},
		{name: "dev check with a stray argument", args: []string{"dev", "check", "extra"}, code: 1, stderr: "error: usage: aval dev check [--fast] [--only NAME] [--list] [--keep-going]: unexpected argument \"extra\"\n"},
		{name: "dev inside a dev shell", args: []string{"dev"}, env: []string{"AVAL_DEV=1"}, code: 1, stderr: "error: already inside an aval dev shell (AVAL_DEV=1); exit it first, or pass --nested to stack another sandbox\n"},
	})
}

// The usage text. The version is "dev": the suite builds the binary without
// release stamps.
const usageEN = `aval dev
Nothing passes without evidence.

aval installs and maintains this machine's dotfiles and agent configs.

Usage:
  aval <command> [flags]

Setup
  aval install            link the repo's configs into HOME (TUI; --yes for none)
                            [--dry-run] [--yes] [--copy] [--profile NAME]
  aval profiles           list the install profiles (minimal, web, go) with their entry counts
  aval update             update the binary from a release channel, or pull the repo and re-apply
                            [--dry-run] [--channel stable|main] [--check] [--rollback] [--skip-attestation]
  aval sync               merge repo-managed settings into the live config
                            [--dry-run]
  aval init               bootstrap a repository: CLAUDE.md, AGENTS.md, .worktreeinclude and odd/tasks, written only after you approve
                            [--dry-run]
  aval config             show or change aval settings (theme, glyphs, motion)
                            [list | get <key> | set <key> <value> | path]
  aval dev                sandboxed HOME for developing aval
                            [run | diff | check | docs | reset | ls | rm | project]

Health
  aval doctor             check this machine against the repo
                            [--fix] [--json]
  aval budget             always-on context per agent and hook latency
                            [--json]
  aval bench              p50 and p95 latency of zsh startup, the hooks, the status line, doctor and sync against their budgets
                            [context] [--runs N] [--only zsh|hooks|statusline|doctor|sync] [--json]
  aval usage              tokens, cost or plan share per project, session, day and consumer
                            [--by project|session|day|consumer] [--window 5h|7d] [--json] [--check]
  aval insights           audit of past sessions: complaints, errors, denials, skills, without content
                            [--since 30d] [--project X] [--json] [--out <file>] | --propose | --apply
  aval history            fuzzy search across past sessions of every project, with the command to resume each
                            <query> [--project X] [--since 90d] [--limit 10] [--json]
  aval deps               external tools aval relies on, and which are missing
                            [--json] [--layer harness|agent|env]
  aval bugreport          redacted archive of doctor, deps, versions and recent denials, to share
                            [--out FILE] [--preview] [--no-logs]
  aval lint               validate skills, links, hooks, MCP files and agent rules, offline
                            [path] [--json]
  aval eval               replay scripted agent actions against the real hooks and check the rules still hold, offline
                            [--suite X] [--json]
  aval context            context floor: tokens loaded before the first prompt
                            floor [--session <id>] [--project-dir <dir>]
  aval version            version, commit, build date and channel
  aval help               show this help

Undo
  aval restore            list or restore backup runs
                            [--list | latest | <id> | --pin <id>]
  aval generations        immutable snapshots of what aval renders: build, activate, roll back
                            <build | list | diff <a> <b> | activate <id> | rollback [<id>]> [--json]
  aval uninstall          remove aval's links and restore what they displaced
                            [--dry-run] [--yes]

Agent tooling
  aval rules              mirror CLAUDE.md's shared rules into OpenCode's AGENTS.md
                            sync [--check]
  aval agents             what each agent runtime supports: rules, skills, commands, agents, hooks, permissions, MCP
                            matrix [--json]
  aval skills             skills, their scope, cost in tokens and calls in the last 30 days; create, move, switch off or on
                            [--json] | new <name> | move <name> --to global|project | off|on <name>
  aval mcp                MCP servers, their scope, always-on cost in tokens and calls in the last 30 days; probe, recommend, switch off or on
                            [--json] [--probe] [--recommend] [--project DIR] | off|on <name>
  aval shot               screenshots at 390, 768 and 1440 px plus an overflow, clipping and overlap check
                            <url | file.html> [--widths=390,768,1440] [--out=dir]
  aval review             git-only risk tier and reviewer lenses
                            assess [--base] [--json]
  aval job                durable background jobs that outlive a chat
                            run [--] <command...> | attach|status|tail|kill <id> | list [--json]
  aval run                run an agent on a task of odd/tasks in its own worktree, and tell you when it ends
                            --task <file.md[#T3]> [--agent cmd] | --list | --stop <id> | --clean
  aval guard              what the guard does per rule: list, protect a path, set a level, allow a command
                            list | protect <path> | level <rule> deny|ask|allow | allow <command>
  aval notes              per-repo notes the agent sees at session start
                            [add decision|gotcha|next <text> [--evidence <path>]]
  aval standup            recent commits, open tasks and notes of your repos, as JSON
                            --json [--since 24h] [DIR...]
  aval lesson             write a lesson with triggers, validate it and test it against payloads: add, test, list
                            add NAME [--paths GLOB] [--commands REGEX] [--body-file F] [--payload F] [--force] | test NAME --payload F | list
  aval memory             agent memory behind one port: save, search, context, summary, export and import
                            <save|search|context|summary|export|import> ...
  aval heavy              run builds and test suites one at a time, watching memory
                            run [--] <command...> | status | watch [--once] [--dry-run] | install
  aval deck               turn a plan into a PDF slide deck, rendered locally
                            <build|check|example> ...
  aval pdf                scaffold PDF report projects and their brand assets
                            <init|assets> ...
  aval release            cut a release
                            <status|next|patch|minor|major|rc|beta|promote|notes>

Plumbing
  Called by hooks and scripts, rarely by hand.
  aval hook               agent hooks and the git pre-push gate
                            <lessons|plan-gate|pre-push|...>
  aval statusline         Claude Code status line
  aval relay              context relay: status, log, pause, enable
                            <subcommand>
  aval acp                ACP proxy that relays an editor's agent into a new session
                            -- <agent command...>
  aval secrets            keychain secrets: set, get, list, rm, exec
                            <subcommand>
  aval ctl                drive aval core's terminals: serve, run, send, wait, ls, kill
                            serve | run [--bg] <cmd...> | send <id> <text> | wait [--timeout d] <id> | ls [--json] | kill <id>
  aval tmux               tmux, Ghostty and zsh helpers
                            <helper>
  aval macos              macOS defaults and LaunchAgents
                            <helper>
  aval reap-orphan-tests  end orphaned test processes
                            [--min-age] [--dry-run]
  aval kiri               make Docker ready on Kiri
                            up
  aval docker             safe Docker prunes on the kiri context
                            cleanup [--dry-run]

Global flags:
  --repo <path>   the aval repository to use
  --theme <name>  colour theme for this run (aval, terminal, mono, catppuccin, ...)
  --plain         monochrome, ASCII glyphs and no motion
  --lang <code>   language for human output: auto, en or es

Settings: theme, background, glyphs, motion, update_check, language. Precedence
is flag, then AVAL_* environment, then ~/.config/aval/config; language then
follows the locale (LC_ALL, LC_MESSAGES, LANG). NO_COLOR turns colour off.

The repository is found from, in order: --repo, $AVAL_REPO, the location
'aval install' recorded in ~/.config/aval/config, then the current directory.
First time: clone the repo, cd into it and run 'aval install'.

Not set up yet. Run: aval install
`

const usageES = `aval dev
Nada pasa sin evidencia.

aval instala y mantiene los dotfiles y las configuraciones de agentes de este equipo.

Uso:
  aval <comando> [opciones]

Preparación
  aval install            enlaza las configuraciones del repositorio en HOME (TUI; --yes para omitirla)
                            [--dry-run] [--yes] [--copy] [--profile NAME]
  aval profiles           lista los perfiles de instalación (minimal, web, go) con su número de entradas
  aval update             actualiza el binario desde un canal de releases, o el repositorio y vuelve a aplicar
                            [--dry-run] [--channel stable|main] [--check] [--rollback] [--skip-attestation]
  aval sync               fusiona los ajustes del repositorio en la configuración activa
                            [--dry-run]
  aval init               prepara un repositorio: CLAUDE.md, AGENTS.md, .worktreeinclude y odd/tasks, escritos solo si lo apruebas
                            [--dry-run]
  aval config             muestra o cambia los ajustes de aval (tema, glifos, animación)
                            [list | get <key> | set <key> <value> | path]
  aval dev                HOME aislado para desarrollar aval
                            [run | diff | check | docs | reset | ls | rm | project]

Salud
  aval doctor             comprueba este equipo frente al repositorio
                            [--fix] [--json]
  aval budget             contexto fijo por agente y latencia de los hooks
                            [--json]
  aval bench              latencia p50 y p95 del arranque de zsh, los hooks, la barra de estado, doctor y sync frente a su presupuesto
                            [context] [--runs N] [--only zsh|hooks|statusline|doctor|sync] [--json]
  aval usage              tokens, coste o cuota del plan por proyecto, sesión, día y consumidor
                            [--by project|session|day|consumer] [--window 5h|7d] [--json] [--check]
  aval insights           auditoría de sesiones pasadas: quejas, errores, bloqueos y skills, sin contenido
                            [--since 30d] [--project X] [--json] [--out <file>] | --propose | --apply
  aval history            búsqueda difusa en las sesiones pasadas de todos los proyectos, con el comando para reanudar cada una
                            <query> [--project X] [--since 90d] [--limit 10] [--json]
  aval deps               herramientas externas de las que depende aval, y cuáles faltan
                            [--json] [--layer harness|agent|env]
  aval bugreport          archivo redactado con doctor, deps, versiones y denegaciones recientes, para compartir
                            [--out FILE] [--preview] [--no-logs]
  aval lint               valida skills, enlaces, hooks, archivos MCP y reglas de agente, sin conexión
                            [path] [--json]
  aval eval               reproduce acciones guionizadas de un agente contra los hooks reales y comprueba que las reglas siguen vigentes, sin conexión
                            [--suite X] [--json]
  aval context            suelo de contexto: tokens cargados antes del primer prompt
                            floor [--session <id>] [--project-dir <dir>]
  aval version            versión, commit, fecha de compilación y canal
  aval help               muestra esta ayuda

Deshacer
  aval restore            lista o restaura copias de seguridad
                            [--list | latest | <id> | --pin <id>]
  aval generations        instantáneas inmutables de lo que aval genera: crear, activar, revertir
                            <build | list | diff <a> <b> | activate <id> | rollback [<id>]> [--json]
  aval uninstall          quita los enlaces de aval y restaura lo que desplazaron
                            [--dry-run] [--yes]

Herramientas de agentes
  aval rules              refleja las reglas compartidas de CLAUDE.md en el AGENTS.md de OpenCode
                            sync [--check]
  aval agents             qué soporta cada runtime de agente: reglas, skills, comandos, agentes, hooks, permisos, MCP
                            matrix [--json]
  aval skills             skills, su ámbito, coste en tokens y llamadas de los últimos 30 días; crear, mover, apagar o encender
                            [--json] | new <name> | move <name> --to global|project | off|on <name>
  aval mcp                servidores MCP, su ámbito, coste fijo en tokens y llamadas de los últimos 30 días; medir, recomendar, apagar o encender
                            [--json] [--probe] [--recommend] [--project DIR] | off|on <name>
  aval shot               capturas a 390, 768 y 1440 px y revisión de desbordes, texto cortado y controles superpuestos
                            <url | file.html> [--widths=390,768,1440] [--out=dir]
  aval review             nivel de riesgo según git y lentes de revisión
                            assess [--base] [--json]
  aval job                trabajos en segundo plano que sobreviven a un chat
                            run [--] <command...> | attach|status|tail|kill <id> | list [--json]
  aval run                lanza un agente en una tarea de odd/tasks en su propio worktree y avisa cuando termina
                            --task <file.md[#T3]> [--agent cmd] | --list | --stop <id> | --clean
  aval guard              qué hace el guard por regla: listar, proteger una ruta, fijar un nivel, permitir un comando
                            list | protect <path> | level <rule> deny|ask|allow | allow <command>
  aval notes              notas del repo que el agente ve al empezar la sesión
                            [add decision|gotcha|next <text> [--evidence <path>]]
  aval standup            commits recientes, tareas abiertas y notas de tus repos, en JSON
                            --json [--since 24h] [DIR...]
  aval lesson             crea una lección con disparadores, valídala y pruébala con payloads: add, test, list
                            add NAME [--paths GLOB] [--commands REGEX] [--body-file F] [--payload F] [--force] | test NAME --payload F | list
  aval memory             memoria del agente tras un solo puerto: guardar, buscar, contexto, resumen, exportar e importar
                            <save|search|context|summary|export|import> ...
  aval heavy              ejecuta compilaciones y suites de una en una, vigilando la memoria
                            run [--] <command...> | status | watch [--once] [--dry-run] | install
  aval deck               convierte un plan en una presentación PDF, generada en local
                            <build|check|example> ...
  aval pdf                crea proyectos de informes PDF y sus recursos de marca
                            <init|assets> ...
  aval release            publica una versión
                            <status|next|patch|minor|major|rc|beta|promote|notes>

Piezas internas
  Las llaman los hooks y los scripts, pocas veces a mano.
  aval hook               hooks de agentes y el control previo al push de git
                            <lessons|plan-gate|pre-push|...>
  aval statusline         línea de estado de Claude Code
  aval relay              relay de contexto: status, log, pause, enable
                            <subcommand>
  aval acp                proxy ACP que traslada el agente del editor a una sesion nueva
                            -- <agent command...>
  aval secrets            secretos en el llavero: set, get, list, rm, exec
                            <subcommand>
  aval ctl                maneja los terminales de aval core: serve, run, send, wait, ls, kill
                            serve | run [--bg] <cmd...> | send <id> <text> | wait [--timeout d] <id> | ls [--json] | kill <id>
  aval tmux               utilidades de tmux, Ghostty y zsh
                            <helper>
  aval macos              ajustes de macOS y LaunchAgents
                            <helper>
  aval reap-orphan-tests  termina los procesos de pruebas huérfanos
                            [--min-age] [--dry-run]
  aval kiri               deja Docker listo en Kiri
                            up
  aval docker             limpiezas seguras de Docker en el contexto kiri
                            cleanup [--dry-run]

Opciones globales:
  --repo <path>   el repositorio de aval que se usa
  --theme <name>  tema de color para esta ejecución (aval, terminal, mono, catppuccin, ...)
  --plain         monocromo, glifos ASCII y sin animación
  --lang <code>   idioma de la salida para personas: auto, en o es

Ajustes: theme, background, glyphs, motion, update_check, language. La precedencia
es opción, luego variable AVAL_*, luego ~/.config/aval/config; language sigue
después la configuración regional (LC_ALL, LC_MESSAGES, LANG). NO_COLOR desactiva el color.

El repositorio se busca, en orden, en: --repo, $AVAL_REPO, la ubicación que
'aval install' guardó en ~/.config/aval/config y el directorio actual.
La primera vez: clone el repositorio, entre en él y ejecute 'aval install'.

Aún sin configurar. Ejecute: aval install
`

// The usage text. The language comes from --lang, AVAL_LANG, the config file
// or the locale; a machine with a config file has no first-run hint.
func TestMessagesUsageText(t *testing.T) {
	cfgES := func(t *testing.T, _, home string) { write(t, configFile(home), "language = es\n") }
	configured := func(t *testing.T, _, home string) { write(t, configFile(home), "theme = aval\n") }
	noHint := func(s, hint string) string { return strings.TrimSuffix(s, hint) }
	const hintEN, hintES = "\nNot set up yet. Run: aval install\n", "\nAún sin configurar. Ejecute: aval install\n"
	runMessages(t, []msgCase{
		{name: "help in English", args: []string{"help"}, stdout: usageEN},
		{name: "help with --lang es", args: []string{"--lang", "es", "help"}, stdout: usageES},
		{name: "help with AVAL_LANG=es", args: []string{"help"}, env: []string{"AVAL_LANG=es"}, stdout: usageES},
		{name: "help with a Spanish locale", args: []string{"help"}, env: []string{"AVAL_LANG", "LC_ALL", "LC_MESSAGES", "LANG=es_ES.UTF-8"}, stdout: usageES},
		{name: "--lang beats AVAL_LANG", args: []string{"--lang", "en", "help"}, env: []string{"AVAL_LANG=es"}, stdout: usageEN},
		{name: "help with language = es in the file", setup: cfgES, args: []string{"help"}, env: []string{"AVAL_LANG"}, stdout: noHint(usageES, hintES)},
		{name: "help on a configured machine", setup: configured, args: []string{"help"}, stdout: noHint(usageEN, hintEN)},
		{name: "a bare aval without a terminal", args: []string{}, stdout: usageEN},
		{name: "a bare aval without a terminal, Spanish", args: []string{"--lang", "es"}, stdout: usageES},
	})
}

// doctor's table: the header, the status words, the fix hint and the summary
// are translated; the message of each check is data from the checks. PATH is
// an empty directory so the deps row is the same on every machine: no git,
// which blocks.
func TestMessagesDoctor(t *testing.T) {
	bare := func(t *testing.T, dir, _ string) {
		write(t, filepath.Join(dir, "repo", "install.manifest"), "[g]\nlabel = G\ndetail = d\nplatforms = all\n")
	}
	runMessages(t, []msgCase{
		{name: "doctor in English", setup: bare, args: []string{"doctor", "--repo", "DIR/repo"}, env: []string{"PATH=DIR/empty"}, code: 1,
			stdout: "STATUS  CHECK           MESSAGE\n" +
				"OK      links           0 manifest links in place\n" +
				"OK      broken-links    no dangling links in agent directories\n" +
				"WARN    hooks-resolve   ~/.claude/settings.json is missing; hooks not checked (fixable: aval doctor --fix)\n" +
				"WARN    hooks-retired   ~/.claude/settings.json is missing; hooks not checked (fixable: aval doctor --fix)\n" +
				"FAIL    hooks-drift     ~/.claude/settings.json is missing (fixable: aval doctor --fix)\n" +
				"OK      hook-profile    profile strict: every hook active\n" +
				"OK      agents          no ~/.claude/agents directory\n" +
				"OK      skills          no ~/.claude/skills directory\n" +
				"OK      plugins         no live settings.json to check\n" +
				"FAIL    settings-drift  sync: repo settings: open DIR/repo/config/claude/settings.json: no such file or directory\n" +
				"OK      generation      no generation is active; the repo is the desired state\n" +
				"OK      overlay         absent (optional): ~/.config/aval/private\n" +
				"OK      config          no config file, using defaults\n" +
				"FAIL    deps            blocking tools missing: git (aval deps lists all)\n" +
				"\n9 ok, 2 warn, 3 fail\n"},
		{name: "doctor in Spanish", setup: bare, args: []string{"--lang", "es", "doctor", "--repo", "DIR/repo"}, env: []string{"PATH=DIR/empty"}, code: 1,
			stdout: "ESTADO  COMPROBACIÓN    MENSAJE\n" +
				"OK      links           0 manifest links in place\n" +
				"OK      broken-links    no dangling links in agent directories\n" +
				"AVISO   hooks-resolve   ~/.claude/settings.json is missing; hooks not checked (reparable: aval doctor --fix)\n" +
				"AVISO   hooks-retired   ~/.claude/settings.json is missing; hooks not checked (reparable: aval doctor --fix)\n" +
				"FALLO   hooks-drift     ~/.claude/settings.json is missing (reparable: aval doctor --fix)\n" +
				"OK      hook-profile    profile strict: every hook active\n" +
				"OK      agents          no ~/.claude/agents directory\n" +
				"OK      skills          no ~/.claude/skills directory\n" +
				"OK      plugins         no live settings.json to check\n" +
				"FALLO   settings-drift  sync: repo settings: open DIR/repo/config/claude/settings.json: no such file or directory\n" +
				"OK      generation      no generation is active; the repo is the desired state\n" +
				"OK      overlay         absent (optional): ~/.config/aval/private\n" +
				"OK      config          no config file, using defaults\n" +
				"FALLO   deps            blocking tools missing: git (aval deps lists all)\n" +
				"\n9 correctos, 2 avisos, 3 fallos\n"},
	})
}

// The commands that change or inspect HOME: sync, restore and uninstall. The
// words the core packages return (a restore step, an uninstall step) are
// translated when the catalog knows them and printed as they are otherwise.
func TestMessagesMaintenance(t *testing.T) {
	// A repository with one manifest link, the repo-managed settings and the
	// shared rules block; HOME holds a link into it.
	machine := func(t *testing.T, dir, home string) {
		repo := filepath.Join(dir, "repo")
		write(t, filepath.Join(repo, "install.manifest"), "[g]\nlabel = G\ndetail = d\nplatforms = all\n\nsrc/a .a\n")
		write(t, filepath.Join(repo, "src", "a"), "hi\n")
		write(t, filepath.Join(repo, "config", "claude", "settings.json"), `{"spinnerTipsEnabled": false}`)
		write(t, filepath.Join(repo, "config", "claude", "CLAUDE.md"), "<!-- shared:agent-rules -->\nr\n<!-- /shared:agent-rules -->\n")
		if err := os.Symlink(filepath.Join(repo, "src", "a"), filepath.Join(home, ".a")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	// The same machine with the live settings already in sync.
	synced := func(t *testing.T, dir, home string) {
		machine(t, dir, home)
		write(t, filepath.Join(home, ".claude", "settings.json"), `{"spinnerTipsEnabled": false}`)
	}
	bare := func(t *testing.T, dir, _ string) {
		write(t, filepath.Join(dir, "repo", "install.manifest"), "[g]\nlabel = G\ndetail = d\nplatforms = all\n")
	}
	es := []string{"AVAL_LANG=es"}
	// sync registers aval-ui through claude when it is on PATH: keep the real one out.
	noClaude := []string{"PATH=DIR/nowhere"}
	esNoClaude := []string{"AVAL_LANG=es", "PATH=DIR/nowhere"}
	runMessages(t, []msgCase{
		{name: "restore with no backups", setup: bare, args: []string{"restore", "--repo", "DIR/repo"}, stdout: "no backups yet\n"},
		{name: "restore with no backups, Spanish", setup: bare, args: []string{"restore", "--repo", "DIR/repo"}, env: es, stdout: "aún no hay copias de seguridad\n"},

		{name: "sync dry run", setup: machine, args: []string{"sync", "--dry-run", "--repo", "DIR/repo"}, env: noClaude,
			stdout: "settings  would change spinnerTipsEnabled\n" +
				"rules     ~/.codex/AGENTS.md skipped (agent not installed)\n" +
				"rules     ~/.gemini/GEMINI.md skipped (agent not installed)\n" +
				"\nDry run: nothing was written.\n" +
				"Claude Code: would register the MCP server aval-ui (claude mcp add-json, user scope)\n"},
		{name: "sync dry run, Spanish", setup: machine, args: []string{"sync", "--dry-run", "--repo", "DIR/repo"}, env: esNoClaude,
			stdout: "ajustes   cambiaría spinnerTipsEnabled\n" +
				"reglas    ~/.codex/AGENTS.md omitido (agente no instalado)\n" +
				"reglas    ~/.gemini/GEMINI.md omitido (agente no instalado)\n" +
				"\nSimulación: no se escribió nada.\n" +
				"Claude Code: registraría el servidor MCP aval-ui (claude mcp add-json, ámbito de usuario)\n"},
		{name: "sync with nothing to change", setup: synced, args: []string{"sync", "--repo", "DIR/repo"}, env: noClaude,
			stdout: "settings  ~/.claude/settings.json is up to date\n" +
				"rules     ~/.codex/AGENTS.md skipped (agent not installed)\n" +
				"rules     ~/.gemini/GEMINI.md skipped (agent not installed)\n" +
				"generation gen-ID is active (aval generations list)\n"},
		{name: "sync with nothing to change, Spanish", setup: synced, args: []string{"sync", "--repo", "DIR/repo"}, env: esNoClaude,
			stdout: "ajustes   ~/.claude/settings.json está al día\n" +
				"reglas    ~/.codex/AGENTS.md omitido (agente no instalado)\n" +
				"reglas    ~/.gemini/GEMINI.md omitido (agente no instalado)\n" +
				"la generación gen-ID está activa (aval generations list)\n"},
		{name: "sync check with drift", setup: machine, args: []string{"sync", "--check", "--repo", "DIR/repo"}, code: 1,
			stdout: "drift  settings  ~/.claude/settings.json would change: file missing; spinnerTipsEnabled\n\nRun `aval sync` to apply.\n"},
		{name: "sync check with drift, Spanish", setup: machine, args: []string{"sync", "--check", "--repo", "DIR/repo"}, env: es, code: 1,
			stdout: "desfase  ajustes   ~/.claude/settings.json cambiaría: archivo ausente; spinnerTipsEnabled\n\nEjecute `aval sync` para aplicar.\n"},
		{name: "sync check without drift", setup: synced, args: []string{"sync", "--check", "--repo", "DIR/repo"}, stdout: "sync: no drift\n"},
		{name: "sync check without drift, Spanish", setup: synced, args: []string{"sync", "--check", "--repo", "DIR/repo"}, env: es, stdout: "sync: sin desfase\n"},

		{name: "uninstall dry run", setup: machine, args: []string{"uninstall", "--dry-run", "--repo", "DIR/repo"},
			stdout: "~/.a                                                         would remove link\n\nDry run: nothing was written.\n"},
		{name: "uninstall dry run, Spanish", setup: machine, args: []string{"uninstall", "--dry-run", "--repo", "DIR/repo"}, env: es,
			stdout: "~/.a                                                         quitaría el enlace\n\nSimulación: no se escribió nada.\n"},
		{name: "uninstall declined", setup: machine, args: []string{"uninstall", "--repo", "DIR/repo"}, stdin: "n\n",
			stdout: "~/.a                                                         would remove link\n\nProceed? [y/N] aborted, nothing was changed\n"},
		{name: "uninstall declined, Spanish", setup: machine, args: []string{"uninstall", "--repo", "DIR/repo"}, env: es, stdin: "n\n",
			stdout: "~/.a                                                         quitaría el enlace\n\n¿Continuar? [s/N] cancelado, no se cambió nada\n"},
		{name: "uninstall confirmed in Spanish", setup: machine, args: []string{"uninstall", "--repo", "DIR/repo"}, env: es, stdin: "sí\n",
			stdout: "~/.a                                                         quitaría el enlace\n\n¿Continuar? [s/N] \n" +
				"~/.a                                                         enlace quitado\n\npara deshacer: aval restore latest\n"},
		{name: "nothing to uninstall", setup: bare, args: []string{"uninstall", "--dry-run", "--repo", "DIR/repo"},
			stdout: "nothing to uninstall: no manifest link points into this repo\n\nDry run: nothing was written.\n"},
	})
}

func TestMessagesRelay(t *testing.T) {
	repo := func(t *testing.T, dir, _ string) {
		write(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	}
	mod := func(t *testing.T, _, home string) {
		write(t, filepath.Join(home, ".claude", "aval-relay", "hooks", "hooks.json"), "{}\n")
	}
	claudeOnly := func(t *testing.T, _, home string) {
		write(t, filepath.Join(home, ".claude", "settings.json"), "{}\n")
	}
	metrics := func(t *testing.T, _, home string) {
		write(t, filepath.Join(home, ".state", "aval", "relay", "metrics.jsonl"),
			`{"at":"2026-11-24T10:12:00Z","trigger":"auto","action":"replace","tokens_before":201480,"tokens_after":38210}`+"\n"+
				`{"at":"2026-11-24T13:40:00Z","trigger":"manual","action":"new_session","tokens_before":64100,"tokens_after":31950}`+"\n")
	}
	runMessages(t, []msgCase{
		{name: "pause", setup: repo, args: []string{"relay", "pause"}, env: []string{"AVAL_LANG=en"}, stdout: "relay paused in DIR\n"},
		{name: "doctor with the relay off", args: []string{"relay", "doctor"}, env: []string{"AVAL_LANG=en"}, stdout: "tier    T0 replace in place, no model call\ndoctor  no problems found\n"},
		{name: "resume", setup: repo, args: []string{"relay", "resume"}, env: []string{"AVAL_LANG=en"}, stdout: "relay resumed in DIR\n"},
		{name: "pause in Spanish", setup: repo, args: []string{"relay", "pause"}, env: []string{"AVAL_LANG=es"}, stdout: "relay en pausa en DIR\n"},
		{name: "enable", setup: mod, args: []string{"relay", "enable"}, env: []string{"AVAL_LANG=en"},
			stdout: "relay enabled: compaction window 233000 tokens, mod HOME/.claude/aval-relay. Restart Claude Code to load it.\n"},
		{name: "enable in Spanish", setup: mod, args: []string{"relay", "enable"}, env: []string{"AVAL_LANG=es"},
			stdout: "relay activado: ventana de compactación de 233000 tokens, mod HOME/.claude/aval-relay. Reinicie Claude Code para cargarlo.\n"},
		{name: "enable with no supported runtime", args: []string{"relay", "enable"}, env: []string{"AVAL_LANG=en"}, code: 1,
			stderr: "error: relay: no supported runtime is installed\n"},
		{name: "enable without the mod", setup: claudeOnly, args: []string{"relay", "enable"}, env: []string{"AVAL_LANG=en"}, code: 1,
			stderr: "error: relay: the relay mod is not installed at HOME/.claude/aval-relay: run aval install first\n"},
		{name: "enable under the minimum window", setup: mod, args: []string{"relay", "enable"}, env: []string{"AVAL_LANG=en", "AVAL_RELAY_HARD_TOKENS=40000"}, code: 1,
			stderr: "error: relay: the compaction window is under Claude Code's minimum: 73000 tokens is under 100000; set AVAL_RELAY_HARD_TOKENS to 67000 or more\n"},
		{name: "disable", args: []string{"relay", "disable"}, env: []string{"AVAL_LANG=en"}, stdout: "relay disabled. Restart Claude Code to unload it.\n"},
		{name: "disable in Spanish", args: []string{"relay", "disable"}, env: []string{"AVAL_LANG=es"}, stdout: "relay desactivado. Reinicie Claude Code para descargarlo.\n"},
		{name: "resume in Spanish", setup: repo, args: []string{"relay", "resume"}, env: []string{"AVAL_LANG=es"}, stdout: "relay reanudado en DIR\n"},
		{name: "status with nothing recorded", setup: repo, args: []string{"relay", "status"}, env: []string{"AVAL_LANG=en"}, stdout: "relay    off: run aval relay enable\n" +
			"tier     T0 replace in place, no model call\n" +
			"context  exact reading, error within 2%\n" +
			"repo     DIR, active\n" +
			"relays   none recorded yet in ~/.state/aval/relay\n"},
		{name: "status in Spanish", setup: repo, args: []string{"relay", "status"}, env: []string{"AVAL_LANG=es"}, stdout: "relay     desactivado: ejecute aval relay enable\n" +
			"nivel     T0 sustitución en el sitio, sin llamada al modelo\n" +
			"contexto  lectura exacta, error dentro del 2%\n" +
			"repo      DIR, activo\n" +
			"relays    ninguno registrado aún en ~/.state/aval/relay\n"},
		{name: "log with nothing recorded", args: []string{"relay", "log"}, env: []string{"AVAL_LANG=en"}, stdout: "no relay recorded yet in ~/.state/aval/relay\n"},
		{name: "log aligns its columns", setup: metrics, args: []string{"relay", "log"}, env: []string{"AVAL_LANG=en", "TZ=UTC"},
			stdout: "2026-11-24 10:12  auto    replace      201k to 38k\n2026-11-24 13:40  manual  new_session  64k to 32k\n"},
		{name: "log in Spanish", args: []string{"relay", "log"}, env: []string{"AVAL_LANG=es"}, stdout: "aún no hay relays registrados en ~/.state/aval/relay\n"},
	})
}

func TestMessagesSecrets(t *testing.T) {
	repo := func(t *testing.T, dir, _ string) {
		write(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	}
	pending := func(t *testing.T, dir, home string) {
		repo(t, dir, home)
		write(t, filepath.Join(dir, ".aval", "secrets.manifest"), "GH=gh.token # pending: the release needs it\n")
	}
	prodOnly := func(t *testing.T, dir, home string) {
		repo(t, dir, home)
		write(t, filepath.Join(dir, ".aval", "secrets.manifest"), "prod: DB=db.prod\n")
	}
	runMessages(t, []msgCase{
		{name: "exec of a prod secret without --env prod", setup: prodOnly, args: []string{"secrets", "exec", "db.prod", "--", "echo"}, env: []string{"AVAL_LANG=en"}, code: 1,
			stderr: "error: secret db.prod is not in the dev environment of .aval/secrets.manifest; a prod secret needs aval secrets exec --env prod\n"},
		{name: "exec of a prod secret without --env prod in Spanish", setup: prodOnly, args: []string{"secrets", "exec", "db.prod", "--", "echo"}, env: []string{"AVAL_LANG=es"}, code: 1,
			stderr: "error: el secreto db.prod no está en el entorno dev de .aval/secrets.manifest; un secreto de prod necesita aval secrets exec --env prod\n"},
		{name: "request", setup: repo, args: []string{"secrets", "request", "GH", "the release needs it"}, env: []string{"AVAL_LANG=en"},
			stderr: "aval: secret GH requested and pending in .aval/secrets.manifest; store it with aval secrets set GH (or gen, or capture)\n"},
		{name: "request in Spanish", setup: repo, args: []string{"secrets", "request", "GH", "the release needs it"}, env: []string{"AVAL_LANG=es"},
			stderr: "aval: secreto GH pedido y pendiente en .aval/secrets.manifest; guárdelo con aval secrets set GH (o gen, o capture)\n"},
		{name: "exec of a pending secret", setup: pending, args: []string{"secrets", "exec", "--", "echo"}, env: []string{"AVAL_LANG=en"}, code: 1,
			stderr: "error: secret gh.token is pending: it was requested and has no value yet; store it with aval secrets set gh.token (or gen, or capture)\n"},
		{name: "exec of a pending secret in Spanish", setup: pending, args: []string{"secrets", "exec", "--", "echo"}, env: []string{"AVAL_LANG=es"}, code: 1,
			stderr: "error: el secreto gh.token está pendiente: se pidió y aún no tiene valor; guárdelo con aval secrets set gh.token (o gen, o capture)\n"},
		{name: "push with no manifest", setup: repo, args: []string{"secrets", "push", "dokploy", "--url", "https://d.example.com", "--app", "a1"}, env: []string{"AVAL_LANG=en"}, code: 1,
			stderr: "error: the secrets manifest names no secret: nothing to push\n"},
		{name: "push with no manifest in Spanish", setup: repo, args: []string{"secrets", "push", "dokploy", "--url", "https://d.example.com", "--app", "a1"}, env: []string{"AVAL_LANG=es"}, code: 1,
			stderr: "error: el manifiesto de secretos no nombra ningún secreto: no hay nada que enviar\n"},
	})
}
