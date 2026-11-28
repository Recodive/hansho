# Hub admin as a Nuxt app: design spec

Status: accepted design. The JSON contract in section 2 is frozen: work packages build against it and change it only by editing this file in a reviewed PR.

Decided by the owner: the hub admin UI is rewritten as a Vue/Nuxt app aligned with the website, and gets three product changes:
1. Terraform provenance.
2. Editable feeds.
3. A live template preview.

Paths below are relative to the repo root (Recodive/hansho, the public repo) unless prefixed **[private]**, which means Recodive/hansho-internal (the website lives in its `web/`, the ADRs in its `docs/adr/`).

## 0. Decisions at a glance

| Question | Decision |
|---|---|
| Where the app lives | `hub/admin-ui/`: Nuxt 4, `ssr: false`, `nuxt generate`, pnpm, reka-ui. Same pins as `web/` (node 24, pnpm 12.21.0). |
| How it ships | Generated into `hub/internal/api/admin_dist/` (gitignored, only `.gitkeep` committed), embedded with `//go:embed all:admin_dist`. Still one distroless static binary. |
| CSP | Unchanged in spirit and stricter than "hashes": `script-src 'self'` with **no inline script at all**. A post-generate step moves Nuxt's one inline bootstrap script into a file. `connect-src 'self'` is added for `fetch`, and every other directive stays, `form-action 'self'` included. |
| Shell vs data | The HTML shell and its assets are public, because they contain no data. Every `/admin/api/*` route except sign-in needs a session and answers 401 JSON without one. |
| CSRF | The token comes from `GET /admin/api/session` and goes back in an `X-CSRF-Token` header. It is checked, with the origin, **before** the body is read. |
| Error text | Go keeps the human wording, reusing today's mappers. Errors are `{error, message, fields}`, with field paths that are JSON paths of the request body. |
| Concurrency | Templates only: `base_version` gives a real 409 on a lost update. Channels, groups, sounds and feed overrides stay last-write-wins, as today. |
| Provenance (1) | A `managed_by` column on channels, groups, templates and sounds is set from `X-Hansho-Managed-By` on sender writes, and cleared by a write without it. The admin refuses edits and deletes of a marked item (409 `managed`) until a confirmed take-over. |
| Provider (1) | The provider sets the header through its own `http.Client` transport. No SDK API change and no openapi change (ADR 0004 stays intact). |
| Feeds (2) | **Admin override columns** next to the publisher's values: effective = override if set, else published. A re-publish only writes published values, so it can never undo an override. |
| Renderer (3) | **The public repo owns it** in `hub/admin-ui/app/template/`. [private] `web/` syncs from it, in the same direction the template fixtures already flow (public to private). |
| Tests | Go API tests port every security and domain behaviour. Vitest covers SPA logic and components. One Playwright e2e runs against the real binary with the real CSP. |

## 1. Architecture and layout

### 1.1 Directories

```
hub/
  admin-ui/                         # the Nuxt app (new)
    package.json                    # "packageManager": "pnpm@12.21.0"; scripts below
    pnpm-lock.yaml
    pnpm-workspace.yaml             # allowBuilds: { esbuild: true }
    nuxt.config.ts
    scripts/
      externalize.mjs               # post-generate: inline bootstrap -> file; fails on any inline script/style
      to-hub.sh                     # copy .output/public -> ../internal/api/admin_dist (clears it first, keeps .gitkeep)
      dev-hub.sh                    # starts a dev hub on 127.0.0.1:8090 (env from section 1.5)
    app/
      app.vue                       # shell: skip link, AppNav, <main id="main" tabindex="-1">, NuxtRouteAnnouncer, toaster
      error.vue                     # 404 and unexpected errors
      assets/main.css               # tokens + base copied once from web/app/assets/main.css, plus form/callout/badge CSS ported from admin.css
      api/contract.ts               # TypeScript types of section 2, hand-written, the only place the wire shapes live
      composables/useApi.ts         # $fetch wrapper (CSRF header, 401 -> /login, error -> ApiError)
      composables/useSession.ts     # { hub, csrf, expiresAt } in useState
      composables/useToasts.ts      # copied from web
      middleware/auth.global.ts     # loads the session once; signed out -> /login?next=
      utils/format.ts               # time, size, level labels/help, audience text, status text, effect text, curl builder
      components/
        AppNav.vue FormField.vue ConfirmDialog.vue ManagedBadge.vue CopyButton.vue ApiCall.vue
        AudiencePicker.vue ActionRows.vue QrCode.vue LevelSelect.vue
      template/                     # SHARED RENDERER, owned here, synced to [private] web (section 5)
        template.ts symbols.ts timerFormat.ts examples.ts aiPrompt.ts
        TplNode.vue TplCard.vue TplSurface.vue TplPhone.vue MarkIcon.vue
        template.test.ts            # node:test; reads ../../../internal/template/testdata
        README.md                   # "owned here; web copies it with sync-renderer.sh"
      pages/
        login.vue index.vue pair.vue people.vue keys.vue settings.vue send.vue messages/[id].vue
        channels/index.vue channels/new.vue channels/[id].vue
        groups/index.vue groups/new.vue groups/[id].vue
        templates/index.vue templates/new.vue templates/[id].vue
        sounds.vue feeds/index.vue feeds/[id].vue
    test/                           # vitest component tests (*.test.ts)
    e2e/admin.spec.ts               # the one Playwright run
    playwright.config.ts vitest.config.ts
  internal/api/
    admin_dist/.gitkeep             # build output lands here; everything else in it is gitignored
    admin.go                        # wrapper, session, login, shell serving, route table (rewritten)
    admin_*.go                      # JSON handlers (rewritten)
    admin_ui/                       # DELETED (templates, admin.css, admin.js)
    admin_template_ai.go, admin_template_starters.go   # DELETED (moved to app/template/aiPrompt.ts, examples.ts)
```

`package.json` scripts:
- `dev`: `nuxt dev`
- `generate`: `nuxt generate && node scripts/externalize.mjs`
- `hub`: `pnpm generate && sh scripts/to-hub.sh` (a local real binary)
- `test`: `node --test app/template/*.test.ts && vitest run`
- `typecheck`: `nuxt typecheck` (vue-tsc, typescript 5)
- `e2e`: `playwright test`

### 1.2 nuxt.config.ts (the settings that matter)

```ts
export default defineNuxtConfig({
  compatibilityDate: '2026-11-01',
  ssr: false,
  telemetry: false,
  devtools: { enabled: false },
  buildId: 'admin',                       // stable entry names across builds
  spaLoadingTemplate: false,              // the default loader carries inline style
  experimental: { appManifest: false, entryImportMap: false }, // no builds/latest.json polling, no inline importmap
  app: { baseURL: '/admin/', head: { title: 'Hub admin', link: [{ rel: 'icon', href: '/_hub/favicon.svg' }],
         noscript: [{ textContent: 'The hub admin needs JavaScript.' }] } },
  modules: ['reka-ui/nuxt'],
  css: ['~/assets/main.css'],
  nitro: { devProxy: { '/admin/api': { target: 'http://127.0.0.1:8090/admin/api', changeOrigin: false } } },
})
```

Measured with Nuxt 4.6.4 and reka-ui 2.11, using a scratch SPA with a reka Dialog:
- With `entryImportMap: false` and `spaLoadingTemplate: false`, the generated `index.html` has exactly one inline executable script, `window.__NUXT__={};window.__NUXT__.config={...}`, at the end of `body`.
- Moved to `/admin/_nuxt/nuxt-config.js` as a classic `<script src>`, the app mounted in headless Chrome under `default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'`.
- That works because the module entry is deferred, so the classic script runs first.
- `<script type="application/json" id="__NUXT_DATA__">` is not executable and stays.

`scripts/externalize.mjs` (about 30 lines, no dependencies) does this to every `*.html` in `.output/public`:
- It replaces each inline `<script>` that has no `src` and whose type is not `application/json` with `<script src="/admin/_nuxt/boot-<sha256-8>.js"></script>`, and writes the file.
- It **fails the build** if any of these remain afterwards:
  - an inline executable script
  - a `<style>` element
  - a `style=` attribute
  - an `http(s)://` URL in a `src` or `href`
- It also fails if it found zero or more than two inline scripts. That catches a Nuxt upgrade that changes the bootstrap.

### 1.3 Serving from Go

- `Deps.AdminUI fs.FS` (new).
  - nil means `fs.Sub(adminDist, "admin_dist")` from `//go:embed all:admin_dist`.
  - Tests inject an `fstest.MapFS` with a fake `index.html` and `_nuxt/x.js`, so no Go test needs Node.
- Everything is registered inside `mountAdmin`, so with `HUB_ADMIN` unset every `/admin*` path, including `/admin/_nuxt/*` and `/admin/api/*`, is a plain 404, as today.
- `GET /admin` gives 303 to `/admin/` (public now, it reveals nothing).
- The shell route `/admin/` (any method, so the admin headers always apply):
  - Non-GET/HEAD gives 405 JSON `{"error":"method_not_allowed"}`.
  - If the cleaned path names a regular file in the FS (no directory listing, no `..`), it is served with an explicit content type for `.js .css .html .json .svg .woff2 .png .ico`.
  - Every other path gets `index.html` with 200, so client routes deep-link.
  - `200.html` and `404.html` are ignored.
- When the FS has no `index.html` (a `go build` without the UI), the shell answers 503 with `text/plain` "The admin UI is not built into this hub. Build the image, or run `pnpm hub` in hub/admin-ui." The JSON API keeps working, so the `pnpm dev` proxy flow needs no build. The hub still starts.
- Headers on **every** admin response, shell, assets and API alike, unchanged except the added `connect-src 'self'`. `form-action 'self'` stays: it does not fall back to `default-src`, so dropping it would loosen the policy.
  - `Cache-Control: no-store`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`
  - `Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; font-src 'self'; img-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`
  - `no-store` stays on hashed assets too. It is the tested behaviour, and the admin is opened rarely. Do not optimise this.
- Fonts and icons stay at `/_hub/display.woff2`, `/_hub/body.woff2`, `/_hub/favicon.svg` and `/_hub/logo.png` (the status page's routes).
  - One file is added to `hub/internal/api/home_assets/`: `atkinson-hyperlegible-700.woff2`, served at `/_hub/body-700.woff2`. It is 17.5 KB, the web's file, and avoids synthesised bold.
  - The display face stays at 800 (web uses 900 for h2; not worth another file).

### 1.4 Build

`hub/Dockerfile` gets a first stage:

```dockerfile
FROM --platform=$BUILDPLATFORM node:24-alpine AS admin
RUN corepack enable
WORKDIR /src
COPY admin-ui/package.json admin-ui/pnpm-lock.yaml admin-ui/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY admin-ui/ ./
ENV NUXT_TELEMETRY_DISABLED=1
RUN pnpm generate
```

Then, in the existing Go stage after `COPY . .` and before `go build`:

```dockerfile
RUN rm -rf internal/api/admin_dist && mkdir -p internal/api/admin_dist
COPY --from=admin /src/.output/public/ ./internal/api/admin_dist/
```

- `hub/.dockerignore` adds `admin-ui/node_modules`, `admin-ui/.nuxt`, `admin-ui/.output` and `internal/api/admin_dist`.
- Root `.gitignore` adds `hub/internal/api/admin_dist/*` and `!hub/internal/api/admin_dist/.gitkeep`, plus `hub/admin-ui/{node_modules,.nuxt,.output}`.
- The final stage is unchanged: distroless static, one binary.
- Expected growth is about 0.5 MB.
- CI budget: `.output/public/_nuxt` at most 1 MB raw, entry chunk at most 300 KB gzip.

### 1.5 Development

`scripts/dev-hub.sh` runs `go run ./cmd/hub serve` with:
- `HUB_ID=hub_dev`
- `HUB_RELAY_URL` pointing at `sdk/scripts/stubrelay`, which the script starts
- `HUB_ADMIN=true`, `HUB_ADMIN_PASSWORD=correct-horse-battery`, and a random `HUB_MASTER_KEY`
- `HUB_PUBLIC_URL=https://localhost:3000`, `HUB_ADDR=127.0.0.1:8090`
- the db and key in `$TMPDIR`

Then `pnpm dev` serves `http://localhost:3000/admin/` with HMR and proxies `/admin/api` to the hub.
- `changeOrigin: false` keeps `Host: localhost:3000`, so `adminSameOrigin` passes. It compares hosts and ignores the scheme.
- The `Secure` cookie is kept on `http://localhost` by Chrome and Firefox, but not by Safari. This is documented in `hub/README.md`.

For a real binary: `cd hub/admin-ui && pnpm hub && cd .. && go build ./cmd/hub`.

`go build`, `go vet` and `go test ./...` never need Node, and `sdk/scripts/run-integration.sh` is untouched.

## 2. Frozen JSON admin API

Base path: `/admin/api`.

**Requests**
- Bodies are `application/json`, except the sound upload (2.9).
- A write with a non-empty body and another `Content-Type` gets 415 `unsupported_media_type`. A write without a body (DELETE, take-over, logout) needs no `Content-Type`.
- JSON bodies are limited to 64 KiB (`maxJSONBody`). Unknown fields are ignored, as in the sender API's `decodeJSON` (plain `json.Unmarshal`); an unparsable body gives 400 `invalid_json`.

**Responses**
- Always JSON.
- Times are RFC 3339 UTC strings (`"2026-11-28T14:03:00Z"`). The SPA formats them as `2 Jan 2006, 15:04 UTC`.
- Absent optional values are `null`, never omitted, so `contract.ts` types stay simple.

### 2.1 Error shape

```json
{ "error": "invalid_request",
  "message": "The channel was not saved.",
  "fields": { "name": "Enter a name, at most 256 bytes long.", "actions[1].url": "A link button needs a link that starts with https://" } }
```

**Fields**
- `error`: a stable code that the SPA branches on.
- `message`: an English sentence for the top of the form or a toast.
- `fields`: only on 400. It maps JSON paths of the **request body** to English sentences, which `FormField` shows next to the control with `aria-invalid`.

**Where the wording comes from**
- It is today's mapper text (`adminChannelFieldError`, `adminGroupFieldError`, `adminSendFieldError`, the template and sound sentences), moved into one `admin_errors.go` (`func adminFieldText(kind string, e *apiError) (path, text string)`).
- The SPA never rewrites it. It only adds purely client-side checks before sending: required fields, and that data is a JSON object.

**Paths**
- They are those the shared `save*` functions already produce: `name`, `audience.groups[0]`, `actions[2].title`, `body.children[0].type`, `page.interval_s`, `file`, `members`.
- **The SPA drops blank button rows before sending.** A row counts as blank when it has no id, label or url, whatever its `ack`. So `actions[i]` is the i-th non-blank row, and `ActionRows` maps the index back to the visible row.
- The server does not drop rows. It validates what it gets, so the old `shown[]` mapping disappears.

| Status | `error` | Extra fields | When |
|---|---|---|---|
| 400 | `invalid_request` | `fields` | validation |
| 400 | `invalid_template` | `fields` (`body…`) | template body refused by the validator |
| 400 | `invalid_json` | | unparsable body |
| 401 | `signed_out` | | no, expired or tampered session |
| 401 | `wrong_password` | | sign-in |
| 403 | `bad_origin` | | Origin/Referer check failed |
| 403 | `bad_csrf` | | missing, empty, wrong or other-session token |
| 404 | `not_found` | | unknown or deleted object, unknown `/admin/api` path when signed in |
| 405 | `method_not_allowed` | | |
| 409 | `exists` | | create with a live id |
| 409 | `in_use` | `used_by` | delete of a template or sound named by a live channel |
| 409 | `version_conflict` | `version` (current) | template saved by someone else since it was loaded |
| 409 | `managed` | `managed_by` | admin edit or delete of a marked object |
| 409 | `already_revoked` | `revoked_at` | key revoke twice |
| 409 | `not_allowed` | | test message to a channel the person may not use |
| 413 | `too_large` | | body over its limit |
| 415 | `unsupported_media_type` | | |
| 429 | `locked` | `retry_after` (seconds) | sign-in lockout, plus the `Retry-After` header |
| 500 | `internal` | | logged with the error, never details to the client |

### 2.2 Auth, session, CSRF

**Route kinds** (`adminRoutes()` stays one table that the tests enumerate):

| Kind | Checks, in order |
|---|---|
| `adminShell` | headers only (public) |
| `adminLogin` | headers, Origin/Referer (403 `bad_origin`), JSON content type, body limit |
| `adminRead` | headers, session (401) |
| `adminWrite` | headers, session (401), Origin/Referer (403 `bad_origin`), `X-CSRF-Token` constant-time against the session's token (403 `bad_csrf`), then content type and body limit |
| `adminUpload` | same as `adminWrite`, but multipart with the upload limit |

- Every method other than GET and HEAD on a signed-in route is `adminWrite` or `adminUpload`. That covers POST, PUT and DELETE.
- The catch-all `/admin/api/` is `adminRead`: 401 signed out, 404 signed in.

**Endpoints**
- `POST /admin/api/login` (`adminLogin`)
  - Request: `{"password": "…"}`.
  - 200: `Set-Cookie` plus a session body (as below).
  - 401 `wrong_password`, `message` "That password is not right."
  - 429 `locked`, `message` "Try again in 30 seconds." (minutes from a minute up), plus `Retry-After`.
  - 403 `bad_origin`.
  - Cookie, PBKDF2, lockout, address keying and log lines are exactly today's (section 6).
- `GET /admin/api/session` (`adminRead`)
  - 200: `{"hub": {"display_name": "Acme"}, "csrf": "<token>", "expires_at": "…"}`.
  - 401 `signed_out`.
  - The token is `adminMAC("csrf", payload)`, as today. No CORS headers are ever sent, so another origin cannot read it.
- `POST /admin/api/logout` (`adminWrite`, empty body allowed)
  - 204. The cookie is cleared (`MaxAge=-1`, same name, path and flags). Log "admin: signed out".

**SPA side**
- `useApi` sends `X-CSRF-Token` on every non-GET.
- On 401 it clears the session and goes to `/login?next=<path>`.
- On 403 `bad_csrf` it refetches `/session` once and retries once. Anything else throws `ApiError{status, error, message, fields, …extra}`.
- `login.vue` is a real `<form>` (`name=password`, `autocomplete="current-password"`, `autofocus`) submitted with `@submit.prevent`. A signed-in user who opens `/login` is sent to `/`.

### 2.3 People and pairing

- `GET /admin/api/people`
  - 200:
    ```json
    {"display_name_edit": true,
     "people": [{"name": "alex", "display_name": "Alex K", "paired_at": "…",
                 "devices": [{"name": "Alex's iPhone", "platform": "ios", "joined_at": "…"}]}]}
    ```
  - Built by today's `adminPersons()`: revoked pairings excluded, case-insensitive stable sort.
  - `display_name` is `""` when none is set. `display_name_edit` reflects `HUB_ALLOW_DISPLAY_NAME_EDIT` (ADR 0003). The admin may always set it.
- `POST /admin/api/people/display-name`
  - Request: `{"person": "alex", "display_name": "Alex K"}`. An empty string clears it.
  - 200: the person object.
  - 400 `fields.display_name` from `cleanDisplayName` (40 runes, no control characters, valid UTF-8), or `fields.person` (`validExternalUserID`).
  - The person is in the body, not the path, because external user ids may contain `/`.
- `POST /admin/api/people/remove`
  - Request: `{"person": "alex"}`.
  - 200: `{"removed": 2}`. `removed: 0` means "was not paired any more".
  - 500 `internal` with `message` "The hub could not remove this person completely. Check the list and try again."
  - Calls `kickUser`, the same as the sender unpair.
- `POST /admin/api/pair`
  - Request: `{"name": "alex"}`, trimmed.
  - 200: `{"name": "alex", "link": "hansho://pair?hub=…&t=…&fp=…", "expires_at": "…", "qr": {"size": 33, "path": "M4 4h1v1H4z…"}}`.
  - `qr` is `null` if encoding failed (that is logged). `QrCode.vue` draws `<svg viewBox="0 0 size size"><path :d="path"/></svg>`, with no `v-html`.
  - 400 `fields.name`.
  - The SPA keeps the result in component state only, never in the URL or storage.

### 2.4 API keys

- `GET /admin/api/keys` returns 200 `{"keys": [{"id": 3, "name": "ci", "created_at": "…", "revoked_at": null}]}`.
- `POST /admin/api/keys`
  - Request: `{"name": "ci"}`.
  - 201: `{"key": {…as listed…}, "secret": "ck_…"}`. The secret appears only in this response.
  - `Store.CreateAPIKey` returns the id too, so there is no follow-up lookup.
  - 400 `fields.name`.
- `DELETE /admin/api/keys/{id}`
  - 204.
  - 404 for a non-numeric or unknown id.
  - 409 `already_revoked`.

### 2.5 Channels

Channel object (list and detail are the same shape):

```json
{"id": "alerts", "name": "Alerts", "default_level": "active", "max_level": "critical",
 "sound": "", "template_id": "", "thread": "",
 "actions": [{"id": "ack", "title": "Acknowledge", "kind": "", "url": "", "ack": true}],
 "audience": {"mode": "only", "users": ["alex"], "groups": ["oncall"]},
 "managed_by": "terraform"}
```

Notes on the object:
- `thread` is `""` when it equals the id, as the old form showed it.
- `actions` is the stored JSON array, passed through, so a kind set through the API (for example `custom`) survives an admin save.
- "Copy as API call" is built by the SPA from the **stored** object (`utils/format.ts: curlPut(path, body)`, with `'` becoming `'\''`). Its body is the object without `id` and `managed_by`.

Endpoints:
- `GET /admin/api/channels` returns 200 `{"channels": [...]}`, live only, by id.
- `GET /admin/api/channels/{id}` returns 200, or 404 if missing or deleted.
- `POST /admin/api/channels`
  - Request: the object without `managed_by`. `id` and `audience` are required.
  - 201: the object.
  - 409 `exists`.
  - 400 `fields.id` (pattern), or any `saveChannel` field.
  - The id of a deleted channel is reusable.
- `PUT /admin/api/channels/{id}`
  - Request: the object without `id` and `managed_by`.
  - 200: the object.
  - 404 if missing or deleted. 409 `managed`. 400.
- Both writes:
  - trim strings;
  - refuse `audience.mode != "everyone"` with no users and no groups (`fields.audience` "Pick at least one person or group, or choose Everyone.");
  - dedupe users;
  - call `saveChannel(id, in, "")`.
  - The audience is always sent by the admin, so the sender-side "omitted keeps the stored one" rule does not come into play.
- `DELETE /admin/api/channels/{id}`: 204 (soft delete), 404, 409 `managed`.
- `POST /admin/api/channels/{id}/take-over`: 200 with the object (`managed_by: ""`), or 404. Idempotent.

### 2.6 Groups

Group object: `{"id": "oncall", "members": ["alex", "bob"], "managed_by": "", "used_by": [{"id": "alerts", "name": "Alerts", "mode": "only"}]}`.
- `used_by` lists the live channels whose audience names the group. The SPA's delete dialog derives the effect sentence from `mode` (`utils/format.ts: groupEffect`). It also keeps the "Feeds can name a group too" note, and "No channel uses this group" when the list is empty.

Endpoints:
- `GET /admin/api/groups` returns 200 `{"groups": [...]}`. `GET /admin/api/groups/{id}` returns 200 or 404.
- `POST /admin/api/groups`
  - Request: `{"id", "members": []}`.
  - 201, 409 `exists`, 400 (`fields.id`, `fields.members`).
  - Members are trimmed, blanks dropped, deduplicated. An empty group is allowed.
- `PUT /admin/api/groups/{id}`
  - Request: `{"members": []}`.
  - 200, 404, 409 `managed`, 400.
- `DELETE /admin/api/groups/{id}`: 204, even while channels name it (they then treat it as empty), 404, 409 `managed`.
- `POST /admin/api/groups/{id}/take-over`: 200 or 404.

### 2.7 Templates

List item: `{"id", "version": 3, "nodes": 11, "used_by": [{"id", "name"}], "managed_by"}`. `nodes` is today's `adminNodes`, and 0 if the body is unreadable.

Detail: the list item plus `"body": {…}` (the stored JSON, as an object).

Endpoints:
- `GET /admin/api/templates` returns `{"templates": [...]}`. `GET /admin/api/templates/{id}` returns 200 or 404.
- `POST /admin/api/templates`
  - Request: `{"id", "body": {…}}`.
  - 201: the detail at version 1.
  - 409 `exists`. 400 `fields.id`. 400 `invalid_template` with `fields["body.children[0].type"]`.
- `PUT /admin/api/templates/{id}`
  - Request: `{"base_version": 3, "body": {…}}`.
  - When the stored version is not `base_version`: 409 `version_conflict` with `version`, and nothing is written. The SPA offers "Load their version" or "Save mine over it", which resends with `base_version` set to the current version.
  - When the compact body equals the stored one: 200 with `"changed": false`, and no write.
  - Otherwise: `saveTemplate(id, base_version+1, body, "")`, 200 with the detail and `"changed": true`.
  - Also 404, 409 `managed`, 400 `invalid_template`.
  - The store's `WHERE excluded.version > templates.version` still guards the race between the check and the write. That race also maps to `version_conflict`.
- `DELETE /admin/api/templates/{id}`: 204, 404, 409 `in_use` with `used_by`, 409 `managed`.
- `POST /admin/api/templates/{id}/take-over`: 200 or 404.

The editor checks the template live with the shared TS `check()` (parity-tested against the Go validator's `cases.json`). The server stays the authority on save. There is no "check" endpoint: the live check replaces the old "Check without saving" round trip.

### 2.8 Feeds

Feed key: `(id, external_user_id)`.
- Routes take `external_user_id` as a query parameter, as the sender `GET /api/v1/feeds/{id}` does.
- Absent or empty means the global feed.

Feed object (feed **data is never returned**):

```json
{"id": "status", "external_user_id": "", "channel": "ops", "updated_at": "…",
 "published": {"title": "Status", "template_id": "", "audience": null},
 "override":  {"title": null, "template_id": "status-v2", "audience": {"mode": "only", "users": [], "groups": ["oncall"]}},
 "effective": {"title": "Status", "template_id": "status-v2",
               "audience": {"mode": "only", "users": [], "groups": ["oncall"]}, "audience_from": "admin"}}
```

- `published` is what the sender's software last wrote.
- `override` is what the admin set. `null` means no override, so the published value applies. `""` is a real override: an empty title (the app shows the id) or an empty template (automatic layout).
- `audience_from` is one of `admin`, `feed` (the publisher's own audience), `channel`, `everyone` or `person` (a personal feed, whose audience is its person).

Endpoints:
- `GET /admin/api/feeds` returns `{"feeds": [...]}`, ordered as `ListFeeds`. `GET /admin/api/feeds/{id}?external_user_id=` returns 200 or 404.
- `PUT /admin/api/feeds/{id}/override?external_user_id=`
  - Request: `{"title": string|null, "template_id": string|null, "audience": Audience|null}`. It replaces the whole override, and all three keys are required.
  - 200: the object. 404.
  - 400 for:
    - `fields.title`: at most 64 bytes after trimming;
    - `fields.template_id`: an unknown template;
    - `fields.audience…`: `checkAudience` or `checkGroupsExist`;
    - `fields.audience`: "A personal feed is only for its person." for a non-null audience on a personal feed.
  - Afterwards it calls the same widget reload as a publish. The devices are those allowed by the **old or the new** effective audience, so a device that just lost access reloads and drops the feed.
  - Logs "admin: feed override saved" with `feed_id` and `external_user_id`.
- Resetting to the publisher's values is a PUT with three `null`s. There is no separate route.

Feeds carry no `managed_by`: they are published by software, not Terraform. The admin does not delete feeds (out of scope).

### 2.9 Sounds

Sound object: `{"id", "content_type": "audio/x-caf", "size": 32051, "sha256_prefix": "a1b2c3d4e5f6", "used_by": [{"id", "name"}], "managed_by"}`. `sha256_prefix` is the first 12 hex characters, and the full hash is never sent. The SPA shows the type label (CAF/WAV/AIFF) and the size ("31.3 KB").

Endpoints:
- `GET /admin/api/sounds` returns `{"sounds": [...]}`.
- `PUT /admin/api/sounds/{id}` (`adminUpload`) creates or replaces a sound.
  - The body is `multipart/form-data` with exactly one part, `file`. The part's `filename` is the original name. It is used only for the extension fallback of `adminSoundType` (magic bytes first) and for `Sound.Filename`.
  - The id is in the path and must match `idPattern` (400 `fields.id`).
  - Session, origin and `X-CSRF-Token` are checked **before** the body is read. The body is limited to `maxSoundBytes + 64 KiB`, and 413 `too_large` above that.
  - Returns 200 with the object (201 when it created one).
  - 400 `fields.file`, with the sentence for each case:
    - no file or an empty file: "Choose a sound file."
    - `unsupported_media_type`: "This is not a CAF, WAV or AIFF file. Convert it first, for example in a sound editor."
    - over 1 MB but under the cap (`body_too_large`): "This file is larger than 1 MB. Choose a smaller one."
    - `sound_too_long`: "This sound is 30 seconds or longer. A notification sound must be shorter than 30 seconds."
    - other: "This does not look like a valid <TYPE> file. Check that it is not damaged and try again."
  - 409 `managed` when the existing sound is marked.
- `DELETE /admin/api/sounds/{id}`: 204, 404, 409 `in_use` with `used_by`, 409 `managed`.
- `POST /admin/api/sounds/{id}/take-over`: 200 or 404.

### 2.10 Test messages and status

- `GET /admin/api/send/options?person=alex`
  - 200: `{"person": "alex", "devices": 2, "channels": [{"id", "name", "default_level", "max_level"}]}`.
  - Only the channels `AccessFor(person).Allows` (ADR 0001), so an empty list means "cannot use any channel yet".
  - 400 `fields.person`.
- `POST /admin/api/send`
  - Request: `{"person", "channel", "level": string|null, "title", "body", "data": object|null, "page": {"interval_s": int|null, "max_retries": int|null}}`.
  - 200: `{"message": <message>, "lowered_from": "page"|null}`. `lowered_from` is the asked level when the channel's max lowered it.
  - 400 `fields` (title, body, channel, level, data, `page.interval_s`, `page.max_retries`).
  - 409 `not_allowed` when the recipient got no message id.
  - A refused request sends nothing.
  - An unpaired person still gets a message, with status `undeliverable`.
  - Calls `s.send`, the same as the sender API.
- `GET /admin/api/messages/{id}`
  - 200 with the message object:
    ```json
    {"id", "person", "channel", "level", "status", "attempts", "created_at", "acked_at", "acked_by",
     "deliveries": [{"device_id", "status", "error"}]}
    ```
  - 404. The SPA renders the status text and level help.

### 2.11 Settings

`GET /admin/api/settings` returns 200 `{"settings": [{"name", "value", "env": ["HUB_…"], "note"}], "logo": true}`.
- It is today's `adminSettingsList()`, unchanged, and the only place that reads `Cfg` for display.
- Nothing secret is ever in it: webhook secret and userinfo, admin password, master key, challenge token, keys and cookie.

### 2.12 Old route to new endpoint (completeness)

| Old (`admin.go:75-127`) | New |
|---|---|
| `GET /admin/admin.css`, `/admin/admin.js` | shell assets under `/admin/_nuxt/*` |
| `GET/POST /admin/login` | SPA `/admin/login` + `POST /admin/api/login` |
| `POST /admin/logout` | `POST /admin/api/logout` |
| `GET /admin`, `GET /admin/{$}` | 303 to `/admin/`; home uses `GET /admin/api/session` |
| `GET/POST /admin/pair` | `POST /admin/api/pair` |
| `GET /admin/people`, `POST /admin/people/name` | `GET /admin/api/people`, `POST /admin/api/people/display-name` |
| `GET/POST /admin/people/remove` | dialog + `POST /admin/api/people/remove` |
| channels list/new/edit/delete (7 routes) | `GET/POST /admin/api/channels`, `GET/PUT/DELETE /admin/api/channels/{id}` + `take-over` |
| groups (7) | same pattern under `/admin/api/groups` |
| templates (7) | same pattern under `/admin/api/templates` |
| `GET /admin/sounds`, `POST /admin/sounds`, delete (2) | `GET /admin/api/sounds`, `PUT/DELETE /admin/api/sounds/{id}` + `take-over` |
| `GET /admin/feeds` | `GET /admin/api/feeds`, `GET /admin/api/feeds/{id}`, `PUT …/override` (new) |
| `GET /admin/settings` | `GET /admin/api/settings` |
| `GET/POST /admin/send` | `GET /admin/api/send/options`, `POST /admin/api/send` |
| `GET /admin/messages/{id}` | `GET /admin/api/messages/{id}` |
| `GET/POST /admin/keys`, revoke (2) | `GET/POST /admin/api/keys`, `DELETE /admin/api/keys/{id}` |
| catch-all `/admin/` | shell catch-all (public) + API catch-all `/admin/api/` (401 / 404) |

The admin routes are not sender routes. `TestSenderRoutesMatchSpec` reads only `/api/v1/` literals from `api.go`, and admin routes are registered in `admin.go`, so `sdk/spec/openapi.json` does not change.

## 3. Migration (one file, one owner: WP1)

`hub/internal/store/migrations/006_provenance_and_feed_overrides.sql`:

```sql
-- Who last wrote a catalog object through the sender API: the X-Hansho-Managed-By header of that write ('terraform'),
-- or '' when the write had none or came from the admin. The admin treats a marked object as read-only until taken over.
-- Advisory provenance, not access control: any API key holder can send the header.
ALTER TABLE channels  ADD COLUMN managed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE groups    ADD COLUMN managed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE templates ADD COLUMN managed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE sounds    ADD COLUMN managed_by TEXT NOT NULL DEFAULT '';

-- Admin overrides of a feed. NULL = no override, the publisher's value (title, template_id, audience_json) applies;
-- a non-NULL value wins over it, '' included ('' title: unnamed; '' template: automatic layout). A publish never writes
-- these columns, so it cannot undo an admin edit.
ALTER TABLE feeds ADD COLUMN admin_title         TEXT;
ALTER TABLE feeds ADD COLUMN admin_template_id   TEXT;
ALTER TABLE feeds ADD COLUMN admin_audience_json TEXT;
```

### 3.1 Store changes

**Provenance**
- `Channel.ManagedBy`, `Sound.ManagedBy`, a new `Template.ManagedBy` and `Group.ManagedBy` are read everywhere these are scanned.
- `UpsertChannel` and `PutSound` write `managed_by = excluded.managed_by` on conflict.
- `PutTemplate(id, version, body, managedBy)` does the same inside its version-guarded upsert.
- `PutGroup(id, members, managedBy)` uses `INSERT … ON CONFLICT(id) DO UPDATE SET managed_by = excluded.managed_by`.
- `ClearManagedBy(table, id string) (bool, error)` is the take-over. `table` must be one of the four, otherwise it panics. It returns false when the object does not exist (a channel must not be deleted).
- Delete does not touch the mark. A soft-deleted channel that is re-created gets the mark of the creating write.

**Feeds**
- `Feed` gains `AdminTitle, AdminTemplateID *string` and `AdminAudience *Audience`. `Title`, `TemplateID` and `Audience` stay the **published** values.
- New read-side `EffectiveTitle` and `EffectiveTemplateID`, next to the existing `Effective` audience.
- `feedAudienceCols`, the single expression every device route already uses to enforce access, becomes:
  ```sql
  f.audience_json, COALESCE(f.admin_audience_json, f.audience_json, c.audience_json, '')
  ```
  An admin audience is therefore enforced by `GET /device/v1/feeds`, `GET /device/v1/feeds/{id}` and the reload fan-out, not only shown (ADR 0001).
- The effective title and template are `COALESCE(f.admin_title, f.title)` and `COALESCE(f.admin_template_id, f.template_id)`.
  - The device routes (`listFeeds`, `getFeed`) and `ListFeedsForUser` switch to the effective values.
  - `template_id` is not part of the feed signature (id, updated_at, sha256(data)), so nothing changes for verification.
- `UpsertFeed` is unchanged: it writes only published columns.
- `SetFeedOverride(id, user string, title, templateID *string, aud *Audience) (bool, error)` writes the three admin columns.

### 3.2 Why overrides, not "kept unless sent explicitly"

The alternative was to keep admin-set fields unless the publisher sends them explicitly. It fails in practice:
- Every SDK serialises `title` and `template_id` whenever the caller sets them, and a publisher that names its feed sends its title on every publish.
- The admin edit would then still be silently undone. It would also make "absent" and "empty" mean different things on the wire, a new rule for all eight SDKs.

Separate override columns give a rule that needs no knowledge of the publisher:
- A publish writes published values, and the admin writes overrides.
- The effective value is the override when there is one.
- The admin shows both ("Published: Status · Shown: Ops status (set here)") with a "Use the publisher's" reset.

This includes the audience. An admin audience wins over a later explicit audience from the publisher, including a narrower one. The admin page says so on the feed, and the reset hands control back.

What the sender API reports:
- `GET /api/v1/feeds/{id}` and the `PUT` response keep reporting the **published** values, so the contract and openapi are unchanged.
- A publisher is not told that an override exists. That is acceptable because overriding is a deliberate act of the hub's operator.

Record this as **[private] ADR 0005** "A feed's admin edits are overrides beside the publisher's values" (WP11).

## 4. Provenance and the provider change

**Hub, sender API (`catalog.go`, `audience.go`)**
- `PUT /api/v1/{channels,groups,templates,sounds}/{id}` reads `X-Hansho-Managed-By`.
  - It is trimmed and must match `^[a-z][a-z0-9-]{0,31}$`. Anything else gives 400 `invalid_request` with field `X-Hansho-Managed-By`.
  - Absent means `""`.
- The value is passed to `saveChannel(id, in, managedBy)`, `saveGroup(id, members, managedBy)`, `saveTemplate(id, version, body, managedBy)` and `saveSound(id, ct, data, managedBy)`.
- So a write without the header clears the mark, and Terraform can always overwrite.
- DELETE ignores the header.
- Sender `GET` views do not expose `managed_by`, so openapi is unchanged.
- The header is documented in `hub/README.md` ("Provenance"), not in the spec. It is a convention between the hub and our provider (ADR 0004 governs SDK surface, which is not touched).

**Hub, admin**
- Every admin write and delete of a marked object returns 409 `managed`.
- `ManagedBadge` shows "Managed by Terraform" (or "Managed by <value>") and makes the form read-only with `disabled` and `aria-readonly`. The note says: "Terraform owns this. Change it in your Terraform code; changes here would be undone by the next apply."
- "Take over in the admin" opens a reka `AlertDialog`: "The next terraform apply will still overwrite it and mark it again, unless you remove it from your Terraform state (`terraform state rm` or a `removed` block)."
  - On confirm it calls `POST …/take-over`.
  - Log line "admin: took over" with `kind`, `id` and `managed_by`.
- **Backfill:** objects that Terraform already manages stay unmarked until Terraform next writes them. That happens only on a diff, and a provider upgrade does not cause one.
  - So unmarked catalog pages keep a softer general note: "If you manage this hub with Terraform or scripts, the next apply overwrites changes made here."
  - The README gives the workaround: `terraform apply -replace=…`, or touching a field, re-marks an object.

**Provider (`terraform-provider-hansho/internal/provider/provider.go`)**

```go
hc := &http.Client{
	Timeout:       30 * time.Second,                                                         // as the SDK default
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // never follow: the key would go to another host
	Transport:     managedBy{http.DefaultTransport},
}
resp.ResourceData = hansho.New(base, key, hansho.WithHTTPClient(hc))

type managedBy struct{ next http.RoundTripper }

func (m managedBy) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Hansho-Managed-By", "terraform")
	return m.next.RoundTrip(r)
}
```

The provider tests (`fakehub_test.go`, `provider_test.go`) must assert three things:
1. Every request carries the header, PUT and DELETE alike.
2. A 3xx from the fake hub is surfaced as an error and not followed. The redirect target must see no `Authorization`.
3. The client timeout is 30 s.

## 5. Sharing the renderer

**Owner:** the public repo owns the renderer, at `hub/admin-ui/app/template/`. Study 1 assumed public ownership would reverse the existing flow. It does not:
- Template fixtures already flow public to private (`[private] app/scripts/sync-template-fixtures.sh` copies `hub/internal/template/testdata` into `web/fixtures/template`). The renderer now follows the same path.
- The validator it ports (`hub/internal/template/validate.go`) and its parity fixtures are already public.
- The private repo can check that its copy is current, because it can read the public repo. The reverse is impossible.
- Outside contributors can fix the preview.

**Contents of the shared folder**
- Moved from `[private] web/app/utils/`: `template.ts`, `symbols.ts` (keep the ISC header), `timerFormat.ts`, `templateExamples.ts` (renamed `examples.ts`) and `aiPrompt.ts`.
- Moved from `[private] web/app/components/template/`: `TplNode.vue`, `TplCard.vue`, `TplSurface.vue` and `TplPhone.vue`, plus `MarkIcon.vue`.

**Portability rules** (so both apps import the folder untouched):
- Relative imports only (`./template`, not `~/utils/template`).
- Explicit `import { computed, ref, watch } from 'vue'`, with no reliance on Nuxt auto-imports.
- Components are imported explicitly by the pages that use them.
- The only CSS variables used are `--ease`, `--sumi` and `--hi`. `.keep-dark` is defined in both apps' `main.css`.
- `TplNode` gains `images: boolean`, default `false`.
  - With `false`, an `image` node always renders the `.tplb-photo` placeholder and never an `<img src=node.url>`. That is required by "no external request" and `img-src 'self'`.
  - The website builder passes `true` where it wants real images.
- The admin ticks `now` once a second while the editor is open.

**Tests** (`template.test.ts`, `node:test`, no dependencies, runs in both repos):
- Validator parity with `hub/internal/template/testdata/*.json` and `cases.json`.
- Binder against `bind/*.json`.
- Every starter in `examples.ts` passes `check()` (replaces `TestAdminStartersAreValid`).
- `aiPrompt()` mentions every component in `componentReference()` (replaces `TestAdminAIPromptCoversTheValidator`).
- The `bind/` fixtures **move** to `hub/internal/template/testdata/bind/` and are authored there from now on. The private sync script fans them out to Swift and web.
- The test reads fixtures by path relative to its own file. In the web repo the sync script rewrites nothing, because web keeps reading its synced `web/fixtures/template`. The path is taken from `TEMPLATE_FIXTURES` when set.

**The private side** (WP11):
- `[private] app/scripts/sync-template-fixtures.sh` also copies `hub/admin-ui/app/template/` into `web/app/template/` with a "generated from Recodive/hansho@<sha>, do not edit" header.
- The web pages import from `~/template/...`, and the old copies are deleted.
- The web's `template.test.ts` keeps only its web-only checks (highlight, snippets, SDK parity).

**The editor** (`templates/[id].vue`)
- Layout: a textarea with reka `Tabs` (Template / Sample data). The live `check()` result is shown under it, with the path, in a `role="status"` or `role="alert"` region. The preview is `TplPhone` > `TplSurface` (notification, activity, widget) with `bind(template, data)`.
- Controls: a starter picker and a copy-AI-prompt button (using `aiPrompt(reference, body, lastError)`).
- The old "Preview in the template builder" external link goes.

## 6. Behaviours that must survive, and the test strategy

### 6.1 Preserved (each becomes or stays a Go test in `hub/internal/api`)

**Gating and headers**
1. With `HUB_ADMIN` unset, every one of these is a 404: `/admin`, `/admin/`, `/admin/login`, `/admin/keys`, `/admin/_nuxt/x.js`, `/admin/api/session`, `POST /admin/api/login`.
2. The hub refuses to start with an admin password under 12 characters, as today in `config.go`.
3. Every admin response carries the five headers of 1.3, checked by `checkAdminHeaders` on the shell, assets, 401, 403, 404, 413, 429 and success.
4. The shell, run through `TestAdminBuiltUI` against the real build, has:
   - no inline executable script, no `<style>` and no `style=`;
   - no external URL;
   - every `src` and `href` resolving to a file in the FS, or starting with `/_hub/` (the status page's fonts and icons).

**Sign-in**
5. Wrong passwords (`""`, `wrong`, the password plus a space, the uppercased password):
   - 401 `wrong_password` with no cookie;
   - log "admin: sign-in failed" with the address.
6. A good sign-in sets a cookie with `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/admin` and `MaxAge=43200`. Its value is `base64url(expiry8||rand16).HMAC` under the HKDF key (master key + PBKDF2 password key). Log "admin: signed in".
7. Logout:
   - clears the cookie with `MaxAge=-1`;
   - logs "admin: signed out".
8. Logs never contain the password, the cookie value or the CSRF token.
9. The password is checked with PBKDF2-SHA256 at 600,000 iterations (test-overridable), compared in constant time.
10. Origin on login:
    - Accepted: an Origin (or Referer when there is no Origin) whose host is `r.Host` or the `HUB_PUBLIC_URL` host.
    - Refused with 403 `bad_origin` and no cookie: none, another host, `null`, another port, a foreign Referer.

**Session**
11. Valid until expiry minus 1 s, invalid at expiry plus 1 s.
12. Refused: a flipped MAC, no MAC, an empty value, an extended expiry with the old MAC, garbage.
13. A password change invalidates every cookie.

**Lockout**
14. Five free failures per address, then 30 s doubling to 15 min.
15. While locked: 429 `locked` even with the right password, `Retry-After` in whole seconds rounded up, and the message "Try again in 30 seconds" (minutes from 60 s).
16. A good sign-in clears the count.
17. Records expire 1 h after the last failure. At most 10,000 are tracked: when full, stale entries are swept, then all are cleared.
18. The key is `RemoteAddr`, with IPv6 limited to its /64 and IPv4-mapped addresses unmapped. `X-Forwarded-For` is ignored, and another address is unaffected.

**Signed-in routes**
19. `TestAdminRoutesNeedSignIn` enumerates `adminRoutes()`:
    - every `adminRead`, `adminWrite` and `adminUpload` route answers 401 `signed_out` without a session, the API catch-all included;
    - signed in, an unknown `/admin/api/x` gives 404;
    - the public set is exactly the shell and `POST /admin/api/login`.
20. `TestAdminWritesNeedCSRF` enumerates every write and upload route and gives 403 for:
    - no token, a wrong token, an empty token;
    - a token from another session;
    - another Origin, no Origin and Referer, a foreign Referer.
    A refused pair request creates no ticket and returns no `hansho://` link. The check order is session, then origin, then token, then body.
21. Size limits:
    - A JSON body over 64 KiB gives 413 `too_large`, and a 3,000-member group fits.
    - An upload over the cap gives 413.
    - An upload between 1 MB and the cap gives 400 `fields.file`.
    - An upload without a session gives 401 and its body is not read.

**Rendering and logging**
22. User text is never HTML. The SPA uses interpolation only, and a vitest renders `Bob <b>phone</b>` as text. `v-html` is banned by a grep in CI.
23. One log line per action, with `lc()` stripping CR and LF from typed values. The lines are:
    - channel created, saved, deleted;
    - group created, saved, deleted;
    - template saved, deleted;
    - sound saved, deleted;
    - api key created (with id and name), revoked;
    - pair code created;
    - person removed;
    - display name saved;
    - test message sent (with `message_id`, `channel`, `external_user_id`, `level`, `status`);
    - took over (new);
    - feed override saved (new).
    The API key, ticket, message title, body and data, and the password are never logged.

**Domain rules**

Pair, people, keys:
24. A pair ticket is the API's: single use, 10 minutes. A 256-byte name is accepted. The link redeems through the device API.
25. Remove kicks through `kickUser`:
    - the relay gets a revoke per device;
    - the `pairing.revoked` event fires with `by=sender`;
    - an outstanding ticket of that person is dead afterwards;
    - the device cannot sync;
    - a second removal returns `removed: 0`.
26. The person list excludes revoked pairings.
27. Display names: 41 characters is refused, and an empty name clears it.
28. A new key works on the sender API at once. The list never contains a secret. Revoke leaves other keys working, and a second revoke gives 409.

Channels and groups:
29. Channels:
    - a validation error stores nothing;
    - the id pattern applies, an existing live id gives 409, and a deleted id is reusable;
    - the path id wins over a body id;
    - a deleted channel is 404 for GET, PUT and DELETE;
    - an API-set action kind survives an admin save;
    - `only` without people or groups is refused;
    - the copied API call (`curlPut`) replays to an identical channel (Go test on the JSON body, vitest on the quoting).
30. Groups: trimmed, deduplicated, an empty group allowed. Delete works while in use, and channels then treat the group as empty. `used_by` lists the naming channels.

Templates and sounds:
31. Templates:
    - the first validator error comes with its `body.` path;
    - an unchanged body gives `changed: false` at the same version;
    - a bad edit changes nothing;
    - delete while in use gives 409 with `used_by`, and the store stays the judge;
    - `\r\n` is normalised to `\n`.
32. Sounds:
    - for every fixture file, the admin's accept/refuse verdict equals the sender API's `PUT`;
    - a file with no extension and WAV bytes is accepted;
    - an existing id is replaced;
    - in use gives 409.
33. Feeds:
    - the data is never returned (`TOPSECRETDATA` absent from every feed response);
    - a personal feed's "who" is its person.

Test messages and settings:
34. Send:
    - the channel's max level applies, and `lowered_from` reports it;
    - the default level applies when none is asked;
    - page defaults are 120 s and 5 retries;
    - an unpaired person gets `undeliverable`;
    - a person who may use no channel gets an empty `channels`;
    - a refused form sends nothing.
35. Settings: nothing secret anywhere in the response (the existing grep list). A hub without a logo, webhook or id answers fine.

### 6.2 New behaviours (tests added)

**Provenance**
36. A sender PUT with `X-Hansho-Managed-By: terraform` marks the object, and one without the header clears it. This holds on all four kinds, including a template PUT. A bad header value gives 400. DELETE does not care.
37. Admin PUT and DELETE on a marked object give 409 `managed` and change nothing. Take-over clears the mark, after which the admin can edit. The sender API can still overwrite and re-mark a taken-over object.

**Feed overrides**
38. After an override, a re-publish with a different title, template and audience changes `published` but not `effective`.
39. The device listing and `getFeed` use the effective title and template.
40. An admin `only` audience hides the feed from a device outside it (404/403 as the device routes do today).
41. A reset (three nulls) restores the published values.
42. A personal feed refuses an audience override.
43. The reload goes to devices in the old or new audience.

**Templates**
44. A PUT with a stale `base_version` gives 409 `version_conflict` with the current version, and nothing is written.

### 6.3 Deliberately changed (called out in the PR and the README)

- **No JavaScript, no admin.** The README claim "server-rendered … works without JavaScript" is removed. `<noscript>` says the admin needs JavaScript.
- **Public shell.** The shell and assets load without a session, because they contain no data. Only `/admin/api` is gated.
- **Redirects become status codes.** The API answers 401 JSON where pages answered 303 to `/admin/login`, and the SPA router does the redirect.
- **JSON sign-in.** Sign-in answers JSON (200/401/429/403) instead of 303 or HTML.
- **CSRF in a header.** The token moves from a form field to `X-CSRF-Token` and is checked before the body is read. A broken body now gives 400 `invalid_json`, not 403.
- **CSP.** It gains `connect-src 'self'`. Nothing else changes.
- **Template conflicts.** A save made while someone else raised the version is refused (409), instead of silently becoming the next version.
- **Confirm pages.** They become dialogs, and there are no GET confirm routes.
- **Feeds.** They are editable, through overrides.
- **Duplicated code removed.** The AI prompt and starters exist once, in TypeScript.

### 6.4 Test layers

**Go**
- `admin_test.go` (framework: 1 to 23), `provenance_test.go` (36, plus the sender half of 37: re-marking after take-over), `admin_catalog_test.go` (29-33, 37-44), `admin_people_test.go` (24-28, 34, 35).
- They reuse `browser` (cookie jar, address, `signIn`, now sending JSON and the CSRF header), `checkAdminHeaders` and `captureLog`, plus a `fstest.MapFS` UI.
- `TestAdminBuiltUI` skips when `admin_dist/index.html` is absent and runs in the CI `admin` job.

**Store**
- `store/provenance_test.go`: the mark is set and cleared per kind, `ClearManagedBy` works, the migration applies on a database at 005.
- The same file covers feed overrides: COALESCE, `''` versus NULL, and the access expression.

**Vitest** (`hub/admin-ui/test`, happy-dom, `@nuxt/test-utils` `mountSuspended`, `$fetch` mocked at `useApi`). Each item replaces an old server round trip or HTML assertion:
- `utils/format.ts`:
  - `formatTime` ("14 Nov 2023, 22:23 UTC"), `formatSize` ("31.3 KB", "N bytes")
  - `levelLabel`
  - `audienceText`: "Everyone", "Only 3 people and 1 group", "Unknown (the hub refuses everyone)"
  - `statusText`, `groupEffect`
  - `curlPut` quoting
- `ActionRows`: add, remove, blank-row dropping, and a field error landing on the visible row.
- `FormField`: `aria-invalid`, `aria-describedby`, the error text.
- `AudiencePicker`: unknown names kept with " (not paired yet)" or " (no longer exists)", and extra lines deduplicated.
- `ManagedBadge`: read-only form, the take-over dialog calls the endpoint.
- Template editor: a starter loads, the live check shows its path, the preview renders, an `image` node renders no `<img>`.
- Login: 401 and 429 messages.
- `useApi`: the CSRF header, 401 redirect, one `bad_csrf` retry.

**The one Playwright e2e** (`hub/admin-ui/e2e/admin.spec.ts`)
- Setup: it builds the hub with the generated UI, starts it with `stubrelay` and the env of 1.5 (`HUB_PUBLIC_URL=https://localhost:<port>`), and runs headless Chromium against `http://localhost:<port>/admin/`. Chromium keeps `Secure` cookies on `localhost`, so no TLS listener is needed.
- The flow:
  1. Sign in.
  2. Create a channel with a button.
  3. Create a template from a starter and see the preview.
  4. Mark a group through the sender API with the header, see the badge, take it over.
  5. Override a feed.
  6. Send a test message and open its status.
  7. Sign out.
- It fails on any `securitypolicyviolation` event, any console error and any request to another origin. That is the real check that reka-ui and Vue never need inline style or script under the strict CSP.

## 7. Work packages

Rules:
- Each WP lists the only files it may create, change or delete.
- A WP ends with `gofmt`, `go vet` and `go test ./...` green in `hub/` (and `pnpm test`/`typecheck` in `hub/admin-ui` once it exists), so the hub stays green between WPs.
- The contract in section 2 is fixed. A WP that needs a change edits this file in the same PR and says so.

| WP | Scope | Files it owns | Depends on |
|---|---|---|---|
| **WP1 Store + sender provenance** | Migration 006. Store fields and methods of 3.1 (provenance and feed overrides). Header parsing on the four sender PUTs. `managedBy` parameter on the four `save*`. `saveFeed` extracted from `putFeed` (validation + upsert + `notifyFeed(old, new Audience)`). Device feed routes use effective values. **Mechanically** passes `""` at the old admin call sites so the HTML admin still compiles. README "Provenance". | `hub/internal/store/migrations/006_provenance_and_feed_overrides.sql`, `hub/internal/store/{catalog,audience,feeds}.go`, new `hub/internal/store/provenance_test.go`, `hub/internal/api/{catalog,audience,feeds}.go`, new `hub/internal/api/provenance_test.go`, one-line edits in `hub/internal/api/admin_{channels,groups,templates,sounds}.go`, `hub/README.md` (Provenance section only) | none |
| **WP2 Admin framework (Go)** | Rewrite `admin.go`: route kinds, wrapper, JSON errors, session/login/logout/session endpoints, CSRF header, shell serving from `Deps.AdminUI`, the 503 when not built, CSP. Moves the pure helpers the contract reuses into `admin_helpers.go` and the field-text mappers (rewritten to JSON paths, no `shown[]`) into `admin_errors.go` (see the list below the table). The route table calls `s.adminCatalogRoutes()` and `s.adminPeopleRoutes()`. WP2 creates both as empty stubs in `admin_catalog.go` and in a **new** `admin_people.go` that replaces the old file of that name. **Deletes** `admin_ui/`, every old page handler and every HTML test, so between WP2 and WP3/WP4 the admin API has only the framework. Adds `admin_dist/.gitkeep`, the embed and the `atkinson-hyperlegible-700.woff2` route. | `hub/internal/api/admin.go`, new `admin_errors.go`, new `admin_helpers.go`, `admin_catalog.go` and `admin_people.go` (stubs only, then handed to WP3 and WP4), `admin_test.go` (rewritten: behaviours 1-23), `admin_dist/.gitkeep`; deletes `admin_ui/`, `admin_{channels,groups,templates,sounds,feeds,pair,keys,send,settings,template_ai,template_starters}.go`, `admin_catalog_test.go`, `admin_templates_test.go`; `api.go` (Deps field + font route only); `home_assets/atkinson-hyperlegible-700.woff2`; root `.gitignore` | WP1 |
| **WP3 Admin catalog API (Go)** | Channels, groups, templates, sounds, feeds, take-over endpoints (2.5-2.9). | `hub/internal/api/admin_catalog.go` (may split into `admin_catalog_*.go`), new `admin_catalog_test.go` | WP2 |
| **WP4 Admin people API (Go)** | Pair (+QR path), people, keys, send, messages, settings (2.3, 2.4, 2.10, 2.11). Adds `Store.CreateAPIKeyID(name) (id int64, key string, err error)`, with `CreateAPIKey` kept as a wrapper so `cmd/hub` and existing tests do not change. | `hub/internal/api/admin_people.go` (may split into `admin_people_*.go`), new `admin_people_test.go`, `hub/internal/store/apikeys.go` (the additive method) | WP2 |
| **WP5 SPA foundation** | Scaffold, config, `externalize.mjs`, `to-hub.sh`, `dev-hub.sh`, `main.css`, `app.vue`, `error.vue`, `api/contract.ts` (all of section 2), `useApi`, `useSession`, `useToasts`, auth middleware, `login.vue`, `index.vue`, all shared components (`AppNav`, `FormField`, `ConfirmDialog`, `ManagedBadge`, `CopyButton`, `ApiCall`, `AudiencePicker`, `ActionRows`, `QrCode`, `LevelSelect`), `utils/format.ts`, vitest setup and their tests. **Installs every dependency and devDependency any later WP needs** (nuxt, reka-ui, vitest, @nuxt/test-utils, @vue/test-utils, happy-dom, vue-tsc, typescript 5, @playwright/test), so no parallel WP touches `package.json` or the lockfile. | `hub/admin-ui/{package.json,pnpm-lock.yaml,pnpm-workspace.yaml,nuxt.config.ts,vitest.config.ts,playwright.config.ts}`, `hub/admin-ui/scripts/**`, `hub/admin-ui/app/{app.vue,error.vue,assets,api,composables,middleware,components,utils}/**`, `hub/admin-ui/app/pages/{login,index}.vue`, `hub/admin-ui/test/foundation-*.test.ts` | contract only (can start with WP2) |
| **WP6 SPA pages: people side** | `pair.vue`, `people.vue`, `keys.vue`, `send.vue`, `messages/[id].vue`, `settings.vue` + tests | those pages, `hub/admin-ui/test/people-*.test.ts` | WP5 (runs against WP4) |
| **WP7 SPA pages: catalog side** | `channels/*`, `groups/*`, `sounds.vue`, `feeds/*` + tests | those pages, `hub/admin-ui/test/catalog-*.test.ts` | WP5 (runs against WP3) |
| **WP8 Renderer + template pages** | Move the renderer into `app/template/` (5), portability edits, `images` prop, the `bind/` fixtures to `hub/internal/template/testdata/bind/`, `templates/*` pages with live preview, tests | `hub/admin-ui/app/template/**`, `hub/admin-ui/app/pages/templates/**`, `hub/admin-ui/test/template-*.test.ts`, `hub/internal/template/testdata/bind/**` | WP5 (runs against WP3) |
| **WP9 Provider** | RoundTripper client (4), tests for header, no-redirect and timeout; new CI workflow with `setup-terraform` (pinned by SHA) running `gofmt`, `go vet` and `go test` | `terraform-provider-hansho/internal/provider/{provider.go,fakehub_test.go,provider_test.go}`, `terraform-provider-hansho/README.md`, new `.github/workflows/terraform-provider.yml` | none (can run with WP1) |
| **WP10 Build, CI, e2e, docs** | Dockerfile node stage, `.dockerignore`. `hub.yml` job `admin`: setup-node + setup-go, install, `pnpm test`, `typecheck`, `generate`, size budget, `v-html` grep, `to-hub.sh`, `go test -run TestAdminBuiltUI ./internal/api`, Playwright e2e. `renovate.json` rule for `hub/admin-ui/**` (own group "Hub admin UI", pinned ranges). README Admin UI and Develop sections, CONTRIBUTING. | `hub/Dockerfile`, `hub/.dockerignore`, `.github/workflows/hub.yml`, `renovate.json`, `hub/admin-ui/e2e/**`, `hub/README.md` (Admin UI + Develop sections), `CONTRIBUTING.md` | WP3, WP4, WP6, WP7, WP8 |
| **WP11 [private] repo** | Sync script copies the renderer (5) and the moved `bind/` fixtures. Web imports switch to `~/template` and the old copies are deleted. ADR 0005 (feed overrides) and ADR 0006 ("Terraform provenance is an advisory mark; the admin defers to it"). Glossary entries **Managed object** and **Admin override**. | [private] `app/scripts/sync-template-fixtures.sh`, `web/app/template/**`, `web/app/utils/{template,symbols,timerFormat,templateExamples,aiPrompt}.ts` (deleted), `web/app/components/template/**` (deleted), `web/app/pages/templates.vue` (imports), `web/app/utils/template.test.ts`, `docs/adr/0005-*.md`, `docs/adr/0006-*.md`, `GLOSSARY.md` | WP8 merged |

**Helpers that survive WP2.** They are pure code the contract reuses. WP2 moves them, and WP3 and WP4 only call them; a WP that needs another helper adds it to its own files.
- `admin_helpers.go`:
  - `adminPersons` (2.3), `adminSettingsList` (2.11)
  - `adminSoundType` and `adminSoundNames` (2.9)
  - `adminNodes` and `adminCompact` (2.7)
  - `adminQR(text) (size int, path string, err error)`, which replaces `qrSVG` with the same `rsc.io/qr` encoding but returns the path `d` instead of HTML (2.3)
  - `adminUses`, plus the group variant (`used_by`)
  - `lc`
- `admin_errors.go`: `adminChannelFieldError`, `adminGroupFieldError`, `adminSendFieldError`, `adminTemplateProblem` and the sound sentences. They are merged into `adminFieldText(kind, e)`, which keeps every sentence quoted in section 2 and returns JSON paths.
- Deleted outright: `adminLines` (the SPA splits lines), `adminIndent` (the SPA pretty-prints), `adminCall` and `adminChannelPutBody` (the SPA's `curlPut`), and every page-view struct.

**Order**
1. WP1 and WP9 run in parallel.
2. Then WP2, with WP5 starting at the same time against the contract.
3. Then WP3 and WP4 in parallel, with WP6, WP7 and WP8 once WP5 lands.
4. Then WP10.
5. Then WP11.

**Release rule**
- The hub is releasable after WP1, because the HTML admin still works.
- Between WP2 and WP10, `main` has an admin API with no shipped UI. Either merge WP2-WP10 to a `feat/admin-nuxt` integration branch and only that to `main`, or do not tag a release in between. **Use the integration branch.**

## 8. Risks and out of scope

**Risks**
- **CSP with real components.** One reka Dialog was measured under the strict CSP. Every other primitive used (AlertDialog, Tabs, RadioGroup, Toast, Tooltip) is unverified until the e2e runs.
  - Mitigations: the e2e fails on any violation, and `externalize.mjs` fails the build on inline style or script.
  - If a primitive needs inline style, replace that primitive. Do not loosen the CSP.
- **A Nuxt upgrade changes the bootstrap**, for example a second inline script or the importmap returning. `externalize.mjs` handles up to two scripts and fails outside 1-2, and Renovate PRs then fail CI. If Nuxt ever needs an inline script that cannot be moved, the fallback is hashes in the CSP. That is an owner decision, because the owner asked for no inline script.
- **Publishing private source.** The template renderer, `symbols.ts` (ISC Lucide icons, header kept), the examples and the AI prompt become public in Recodive/hansho. There are no secrets in them, but this is a licensing and IP choice the owner confirms when merging WP8.
- **Password managers.** A fetch-based login inside a real `<form>` triggers the save prompt in Chrome and Firefox. Safari may not offer it. This is accepted, and documented.
- **Safari and `pnpm dev`.** The `Secure` cookie on `http://localhost` is dropped. Develop in Chrome or Firefox.
- **Unmarked Terraform objects** until their next diff (4). Mitigated by the general note and the README workaround.
- **Overrides hide the publisher's intent.** A publisher that narrows its feed's audience is overruled by an admin audience. This is by design, and shown on the feed page.
- **Binary size and reproducibility.** About 0.5 MB more. `index.html` embeds `prerenderedAt`, so builds are not bit-identical. That is acceptable, because the JS and CSS and the moved bootstrap are deterministic with the fixed `buildId`.
- **Two CI toolchains for the hub.** Node is needed only for the `admin` job and the image build. `go test` and the SDK integration build stay Node-free.

**Out of scope**
- Admin i18n.
- Theme toggle (the admin follows `prefers-color-scheme`, as today).
- Deleting feeds from the admin.
- Exposing `managed_by` or overrides in the sender API or openapi.
- Optimistic concurrency for channels, groups, sounds and feed overrides.
- Precompressed assets and cache headers other than `no-store`.
- Playing sounds in the admin.
- A separate admin listener (`HUB_ADMIN_ADDR` stays refused).
- SSR.
- Sharing anything with the website beyond the renderer folder. `main.css` is copied once and may diverge, because only the renderer must match.
