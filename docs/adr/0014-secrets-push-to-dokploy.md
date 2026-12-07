# 0014. Secrets push to a Dokploy app merges into its environment

Status: accepted (2026-12-07)

## Context

Issue #188 asks for `aval secrets push dokploy --app X`: send the secrets that
`.aval/secrets.manifest` names, with their keychain values (ADR 0010), to an
application on a Dokploy server. Its first acceptance criterion is that the API
endpoint and its auth are recorded before code. What Dokploy documents (read
through Context7 and the site on 2026-12-07, https://docs.dokploy.com/docs/api
and https://docs.dokploy.com/docs/api/application):

- The base URL is the server followed by `/api` ("By default the OpenApi base
  url is `http://localhost:3000/api`").
- Auth: "Send the key in the `x-api-key` header of every request", the raw key
  with no prefix. A key is made under `/dashboard/settings/profile`.
- `POST /api/application.saveEnvironment`, JSON body with every field
  required: `applicationId` string, `env` string|null, `buildArgs`
  string|null, `buildSecrets` string|null, `createEnvFile` boolean.
- `GET /api/application.one?applicationId=ID`. Its 200 response schema is not
  documented (the example is `{}`).

What the docs leave out, read from the Dokploy source at commit `16167ea`
(2026-12-04) of `github.com/Dokploy/dokploy`:

- `saveEnvironment` (`apps/dokploy/server/api/routers/application.ts`) calls
  `updateApplication` with `env`, `buildArgs`, `buildSecrets` and
  `createEnvFile` from the input: `env` is one text column
  (`packages/server/src/db/schema/application.ts`), so the call **replaces the
  whole environment** and the three other fields with it.
- `application.one` returns the application row, which holds `applicationId`,
  `env`, `buildArgs`, `buildSecrets` and `createEnvFile`.

## Decision

`aval secrets push dokploy --url URL --app ID`:

1. **Destination.** The server URL and the application id are flags. They are
   not secrets and change per deploy target, so a flag is the smallest choice;
   the manifest stays a list of names (ADR 0013's format is not extended). The
   API key is read from the keychain under the fixed name `DOKPLOY_API_KEY`,
   never from a flag or the environment, so it never lands in a shell history
   or an agent transcript.
2. **Merge, never wipe.** aval reads `application.one` first, then sends
   `saveEnvironment` with the existing `env` where each manifest variable
   replaces its line, or is appended, and every other line (other variables,
   comments) is kept in order. `buildArgs`, `buildSecrets` and `createEnvFile`
   are sent back as read. A response that lacks one of those four fields, or
   whose `applicationId` is not the one asked for, is refused before anything
   is written, so an unexpected response shape cannot turn into an empty
   environment.
3. **Values.** A value is read from the keychain, sent in the request body and
   nowhere else: not printed, not logged, not in an error. An HTTP failure is
   reported by step and status code only, never the response body, which could
   echo the request. A value with a line break is refused, because it would
   break the one-line-per-variable `env` text. A name the manifest marks
   pending (`aval secrets request`) is refused as in `aval secrets exec`.
4. **Network.** The standard library client, a 30 second timeout, no
   redirects (a redirect would carry `x-api-key` to another host), `https`
   only, plain `http` only to a loopback host. No other request is made.
5. **Guard.** `aval secrets push` is a `secrets-push` command, `ask` by
   default (ADR 0012); a project policy can only tighten it.

## Rejected alternatives

- **Send only the manifest variables to `saveEnvironment`.** It replaces the
  whole `env`, so every other variable of the app would be wiped.
- **Take the URL and app id from the manifest.** A new line form for values
  that are not secrets, and one manifest could only push to one app.
- **An `--api-key` flag or `DOKPLOY_API_KEY` from the environment.** The key
  would sit in a shell history, a transcript or every child's environment.
- **The Dokploy CLI or SDK.** A Node dependency (ADR 0001).

## Consequences

- `internal/core/secrets/dokploy.go` holds the client; its tests run against
  an `httptest.Server` fake and never reach a real server.
- Two requests per push. Between the read and the write another change to the
  app's `env` could be lost; Dokploy offers no conditional write.
- The `application.one` fields aval reads are not in the published docs; a
  Dokploy release that renames them is refused by the field check, not
  silently applied.
