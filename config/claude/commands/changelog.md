---
description: Group the conventional commits since the last tag into changelog entries and write them after approval
argument-hint: "[version]"
---
Draft the changelog entry for the work since the last tag.

1. Find the range: `git describe --tags --abbrev=0` gives the last tag; read
   `git log <tag>..HEAD --format='%h %s'`. No tag: use the whole history and
   say so.
2. Group the commits by conventional type: feat, fix, perf, refactor, docs,
   test, chore. Put a `!` or `BREAKING CHANGE` commit first, in its own group.
   A commit that is not conventional goes under "other", unchanged.
3. Propose the entries in the user's language, one line per change in plain
   words, in the format of the existing changelog file. Use the version in
   `$ARGUMENTS` for the heading, or "Unreleased".
4. Show the proposal and ask. Do not write or edit any file until the user
   approves it; apply their edits first if they ask for them.
5. After approval, write only the changelog file. Do not commit, tag or
   publish.

Never invent a change that is not in a commit. If the changelog file does not
exist, propose where to create it and wait.
