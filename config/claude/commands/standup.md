---
description: Summarize the last 24 hours of commits, open tasks and notes of your repos in a few lines
argument-hint: "[repo...]"
---
Give a short stand-up of the last 24 hours.

1. Run `aval standup --json` (add the repo folders in `$ARGUMENTS`, or none
   for the current repo). It is local and works offline: commits of the
   window, the open items of `odd/tasks` and the repo notes.
2. Reply in the user's language in at most 8 lines: what was done (commits
   grouped by repo), what is open (the tasks, first the ones that match the
   latest commits), and what the notes say to do next or avoid.
3. Say so in one line when a repo has no commits in the window.

This command is read-only: do not run anything else, do not change files,
do not start work.
