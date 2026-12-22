# guard-heredocs: read a heredoc as data or as a script, by who receives it

Branch `fix/guard-quoted-heredocs`, on top of #501 (merged).

## Facts (probed on the installed binary, 021032ad)

- `endWord` refuses a redirect operator in any word that has a quote, so `<<'E'` becomes a plain
  word and the body is read as commands. Causes 39 of the 60 `env-dump` denials left after #501.
- `bash <<E` (unquoted) with `rm -rf /` in the body passes: the body is data and no rule reads it.

## Behaviour

| Command | Today | After |
| --- | --- | --- |
| `cat > a.md <<'E'` with `rm -rf /` or `echo $X` in the text | deny | pass |
| `git commit -m "$(cat <<'E' ... E)"` with the same text | deny | pass |
| `bash <<'E'` with `rm -rf /` | deny | deny |
| `bash <<E` with `rm -rf /` | pass | deny |
| `cat <<'E' \| bash`, `ssh host <<'E'`, `docker exec -i c sh <<'E'` with `rm -rf /` | deny | deny |
| `bash -c "$(cat <<'E' ...)"`, `eval "$(cat <<'E' ...)"`, `source <(cat <<'E' ...)` | deny | deny |
| `cat > x.sh <<'E' ...; bash x.sh` with `rm -rf /` | deny | deny (owner, 2026-12-22) |

- A redirect operator counts when it comes before the first quote of its word: `<<'E'`, `>"out"`,
  `<".env"`. A quoted operator (`">"`) stays a plain word.
- A quoted body is data only when a known reader receives it (`cat`, `tee`, `python`, `node`, `jq`,
  `psql`, `git`, `gh`, ...) and nothing in the same command runs its output or the file it wrote.
  Any other receiver: the body is analysed as a script. Unknown means analysed.
- An unquoted body is analysed only when a shell runs it, so nothing else that passes today starts
  to be denied.

## Tasks

- [x] **H1 operator**: quoted delimiters and attached quoted targets are read as redirects.
- [x] **H2 receiver**: bodies are analysed as scripts by who runs them: directly, through a pipe, a
  substitution or a file written and run in the same command.
- [x] **H3 proof**: guard and full tests, 30 s fuzz, and a replay of past Bash commands on the old
  build and the new one; every command whose decision changes is looked at by category.

Result (2026-12-22, 177,650 past commands): 1,433 flagged before, 1,180 after. 259 now pass: their text
goes to `cat`, `python3`, `git` or `gh`. 6 are newly denied: 4 run a script this same command wrote, which
was already denied when typed directly, and 2 pass text to a shell function, an unknown receiver.
Go's fuzzer spends its time minimizing here: run it with `-fuzzminimizetime 1x`, or it reports 0 execs/sec.

H1 and H2 ship in one commit: H1 alone would let `bash <<'E'` run `rm -rf /`.

## Not in scope

- `$VAR` and `$(...)` that an unquoted body expands before its reader sees it (`cat <<E` with
  `$TOKEN`): passes today, still passes.
- A script written in one Bash call and run in another: the guard sees one command at a time.
