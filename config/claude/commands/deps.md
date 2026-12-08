---
description: Update dependencies one at a time with the tests between each, stopping at the first failure
argument-hint: "[package]"
---
Update the dependencies of this project one dependency at a time.

1. Detect the package manager from the lockfile and list the available
   updates (`go list -m -u all`, `npm outdated`, `pip list --outdated`, or the
   equivalent). Show the list and the order you will follow. Do not start on
   a dirty tree: stop and ask first.
2. Take the next dependency, or only the one in `$ARGUMENTS`. Apply that
   update alone.
3. Run the tests after each update, with the project's own test command.
4. Green: commit that dependency on its own (conventional message, for example
   `chore(deps): bump <name> to <version>`), then go to the next one.
5. Red: stop at the first failure. Revert only that dependency (restore its
   manifest and lockfile entries, nothing else), report the failing test
   output, and do not try the remaining ones.

Never batch updates, never update more than one dependency in a step, never
skip or loosen a test to get green, and never revert a commit of an earlier
dependency. Do not push.
