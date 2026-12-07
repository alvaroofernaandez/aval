---
triggers:
  - "**/.env"
  - "**/.env.*"
  - "**/*.{pem,key}"
commands:
  - '(?i)\b(cat|less|head|tail|grep|source)\b[^;&|]*\.env\b'
  - '(?i)\b(printenv|echo|export)\b[^;&|]*(token|secret|api_?key|password)'
---
Secrets by NAME only. Never read, print or paste a value (no `cat .env`, no
echo of a token). Run with them via `aval secrets exec -- cmd` or a `run`
prefix declared in `.aval/secrets.manifest` (prod needs `--env prod`, which
the guard asks about). A missing one: ask the person
with `aval secrets request NAME "<why>"` and stop. Find hard-coded ones with
`aval secrets scan` (names and `path:line`, never values). No value goes in
code, logs or commits.
