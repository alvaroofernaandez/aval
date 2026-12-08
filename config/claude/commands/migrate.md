---
description: Plan and apply a database migration locally, with a rollback plan written and tested first
argument-hint: "<what to change>"
---
Prepare the database migration described in `$ARGUMENTS`.

1. Find the migration tool and the database URL the project uses. Check the
   host: it is local only for `localhost`, `127.0.0.1`, `::1` or a unix
   socket. Anything else is a non-local database.
2. Write the rollback plan first: the exact steps that undo the change, and
   what data cannot come back. No rollback plan, stop and do not generate the
   migration.
3. Show the plan and the proposed change and wait for the user's approval.
4. Only then generate the migration and its down step.
5. Apply the migration locally first, run the project's tests, then test the
   rollback and apply the migration again. Report the result of each.
6. Hand the result back for review. Do not commit.

Refuse any command against a non-local database unless the user gives
explicit confirmation naming that database, and ask again for each new one;
the guard may deny it anyway. Never run a migration in production and never
print or store a connection string with a password.
