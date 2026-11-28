# Hub admin as a Nuxt app: design spec

Status: accepted design, revised after review (the dispositions of the 33 review points are in the appendix). The JSON contract in section 2 is frozen: work packages build against it and change it only by editing this file in a reviewed PR.

Decided by the owner: the hub admin UI is rewritten as a Vue/Nuxt app aligned with the website, and gets three product changes:
1. Terraform provenance.
2. Editable feeds.
3. A live template preview.

And one hard requirement on top: **the hub stays a fully static, small binary** (section 1.6). It overrides convenience everywhere else in this document.

Paths below are relative to the repo root (Recodive/hansho, the public repo) unless prefixed **[private]**, which means Recodive/hansho-internal (the website lives in its `web/`, the ADRs in its `docs/adr/`).

## 0. Decisions at a glance

| Question | Decision |
|---|---|
| Where the app lives | `hub/admin-ui/`: Nuxt 4, `ssr: false`, `nuxt generate`, pnpm, reka-ui. Same pins and install line as `web/` (node 24, `npm install -g pnpm@12.21.0`, no corepack). Runtime dependencies are exactly `nuxt` and `reka-ui`. |
| How it ships | Generated, then pre-compressed (brotli and gzip, no raw copy of text files) into `hub/internal/api/admin_dist/` (gitignored, only `.gitkeep` committed), embedded with `//go:embed all:admin_dist`. Still one `CGO_ENABLED=0` binary on distroless static. |
| Footprint | A hard, CI-enforced budget (1.6): at most 350 KB brotli for the whole admin app, at most 1 MiB added to the binary by the embedded admin, hub binary at most 16 MiB. No new Go dependency. `go build` and `go test` never need Node. |
| CSP | Unchanged in spirit and stricter than "hashes": `script-src 'self'` with **no inline script at all**. A post-generate step moves Nuxt's one inline bootstrap script into a file. `connect-src 'self'` is added for `fetch`, and every other directive stays, `form-action 'self'` included. reka primitives that emit a `<style>` element (ScrollArea, Select, Combobox and the bare `Viewport`) are banned. |
| Shell vs data | The HTML shell and its assets are public, because they contain no data. Every `/admin/api/*` route except sign-in needs a session and answers 401 JSON without one. |
| CSRF | The token comes from `GET /admin/api/session` and goes back in an `X-CSRF-Token` header. It is checked, with the origin, **before** the body is read. |
| Error text | Go keeps the human wording, reusing today's sentences. Errors are `{error, message, fields}`, with field paths that are JSON paths of the request body. |
| Concurrency | Templates only: `base_version` gives a real 409 on a lost update. Channels, groups, sounds and feed overrides stay last-write-wins, as today. The "managed" guard is part of the store write, never a separate read. |
| Provenance (1) | A `managed_by` column on channels, groups, templates and sounds is set from `X-Hansho-Managed-By` on sender writes, and cleared by a sender write without it. The admin refuses edits and deletes of a marked item (409 `managed`) until a confirmed take-over. |
| Provider (1) | The provider sets the header through its own `http.Client` transport. No SDK API change and no openapi change (ADR 0004 stays intact). Terraform only writes on a diff, so marking follows diffs; the UI says so. |
| Feeds (2) | **Admin override columns** next to the publisher's values: effective = override if set, else published. A re-publish only writes published values, so it can never undo an override. One shared SQL expression gives the effective audience to every read. |
| Renderer (3) | **The public repo owns it** in `hub/admin-ui/app/template/`, under **MIT** (not the hub's AGPL), so the private website can copy it. It is lazy-loaded by the template pages only. |
| Rollout | **Strangler.** The JSON API and the SPA land next to the HTML admin behind a temporary `HUB_ADMIN_SPA` switch. One last Go WP flips `/admin/` to the SPA and deletes the HTML admin and its tests. `main` is releasable after every WP; there is no integration branch. |
| Tests | Go API tests port every security and domain behaviour. Golden response files tie the Go handlers to `contract.ts`. Vitest covers SPA logic and components. One Playwright e2e runs against the real binary with the real CSP. |

## 1. Architecture and layout

### 1.1 Directories

```
hub/
  admin-ui/                         # the Nuxt app (new)
    package.json                    # no "packageManager" (web has none); scripts below
    pnpm-lock.yaml
    pnpm-workspace.yaml             # web's file verbatim: allowBuilds { esbuild: true } and the overrides block
    nuxt.config.ts
    tsconfig.json                   # extends .nuxt/tsconfig.json; allowImportingTsExtensions, resolveJsonModule
    scripts/
      externalize.mjs               # post-generate: inline bootstrap -> file; fails on any inline script/style (1.2)
      compress.mjs                  # post-generate: prune, then .br + .gz for text files, raw removed (1.6)
      size-check.mjs                # the budget of 1.6; fails CI over any number
      to-hub.sh                     # copy .output/public -> ../internal/api/admin_dist (clears it first, keeps .gitkeep, skips dotfiles)
      dev-hub.sh                    # starts a dev hub on 127.0.0.1:8090 (env from section 1.5); --built serves a real build
    app/
      app.vue                       # shell: skip link, AppNav, <main id="main" tabindex="-1">, NuxtRouteAnnouncer, toaster
      error.vue                     # 404 and unexpected errors (also keeps Nuxt's default error page and its CSS out of the build)
      assets/main.css               # written for the admin (1.2): tokens, base, form/callout/badge/table/button; no site styling
      api/contract.ts               # TypeScript types of section 2, the only place the wire shapes live in TS
      composables/useApi.ts         # $fetch wrapper (CSRF header, 401 -> /login, error -> ApiError)
      composables/useSession.ts     # { hub, csrf, expiresAt } in useState
      composables/useToasts.ts      # copied from web
      middleware/auth.global.ts     # loads the session once; signed out -> /login?next=
      utils/format.ts               # time, size, level labels/help, audience text, status text, effect text, curl builder
      utils/next.ts                 # safeNext(): the post-login target check of 2.2
      components/
        AppNav.vue FormField.vue ConfirmDialog.vue ManagedBadge.vue CopyButton.vue ApiCall.vue
        AudiencePicker.vue ActionRows.vue QrCode.vue LevelSelect.vue
      template/                     # SHARED RENDERER, MIT, owned here, copied by [private] web (section 5)
        LICENSE                     # MIT; symbols.ts keeps its ISC Lucide header
        template.ts timerFormat.ts symbols.ts examples.ts aiPrompt.ts
        TplNode.vue TplCard.vue TplSurface.vue TplPhone.vue MarkIcon.vue
        template.test.ts            # node:test; reads the hub's template fixtures (5)
        README.md                   # "owned here, MIT; web copies it with sync-template-fixtures.sh"
      pages/
        login.vue index.vue pair.vue people.vue keys.vue settings.vue send.vue messages/[id].vue
        channels/index.vue channels/new.vue channels/[id].vue
        groups/index.vue groups/new.vue groups/[id].vue
        templates/index.vue templates/new.vue templates/[id].vue
        sounds.vue feeds/index.vue feeds/[id].vue
    test/                           # vitest component tests (*.test.ts)
    test/contract/                  # *.ts files that type the Go golden responses against contract.ts (6.4)
    e2e/admin.spec.ts               # the one Playwright run
    playwright.config.ts vitest.config.ts
  internal/api/
    admin_dist/.gitkeep             # build output lands here; everything else in it is gitignored
    admin.go                        # HTML admin: unchanged until WP11, which reduces it to the shared session code
    admin_api.go                    # JSON framework: route kinds, wrapper, session/login/logout, shell serving (new)
    admin_api_errors.go             # adminFieldText: today's sentences, JSON paths (new)
    admin_api_catalog*.go           # channels, groups, templates, sounds, feeds (new)
    admin_api_people*.go            # pair, people, keys, send, messages, settings (new)
    testdata/admin/*.json           # golden responses, the bridge to contract.ts (6.4)
    admin_ui/, admin_{channels,…}.go  # the HTML admin: kept until WP11 deletes it
```

`package.json` scripts:
- `dev`: `nuxt dev`
- `generate`: `nuxt generate && node scripts/externalize.mjs && node scripts/compress.mjs`
- `hub`: `pnpm generate && sh scripts/to-hub.sh` (a local real binary)
- `test`: `vitest run && node --test app/template/*.test.ts`
- `typecheck`: `nuxt typecheck` (vue-tsc, typescript 5); it also checks `test/contract/`
- `size`: `node scripts/size-check.mjs`
- `e2e`: `playwright test`

`vitest.config.ts` sets `test.include: ['test/**/*.test.ts']`, so the `node:test` file in `app/template/` never runs under vitest.

### 1.2 nuxt.config.ts and main.css

```ts
export default defineNuxtConfig({
  compatibilityDate: '2026-11-01',
  ssr: false,
  telemetry: false,
  devtools: { enabled: false },
  buildId: 'admin',                       // stable entry names across builds
  spaLoadingTemplate: false,              // the default loader carries inline style
  features: { inlineStyles: false },
  experimental: { appManifest: false, entryImportMap: false }, // no builds/latest.json polling, no inline importmap
  app: { baseURL: '/admin/', head: { title: 'Hub admin',
         link: [{ rel: 'icon', href: '/favicon.ico', sizes: '32x32' },
                { rel: 'icon', href: '/_hub/favicon.svg', type: 'image/svg+xml' },
                { rel: 'apple-touch-icon', href: '/_hub/apple-touch-icon.png' }],   // the old layout's three links
         noscript: [{ textContent: 'The hub admin needs JavaScript.' }] } },
  modules: ['reka-ui/nuxt'],
  css: ['~/assets/main.css'],
  sourcemap: { client: false },
  nitro: { prerender: { crawlLinks: false, routes: ['/'] },
           devProxy: { '/admin/api': { target: 'http://127.0.0.1:8090/admin/api', changeOrigin: false } } },
})
```

Measured with Nuxt 4.6.4 and reka-ui 2.11, using a scratch SPA with a reka Dialog:
- With `entryImportMap: false` and `spaLoadingTemplate: false`, the generated `index.html` has exactly one inline executable script, `window.__NUXT__={};window.__NUXT__.config={...}`, at the end of `body`.
- Moved to a classic `<script src>` file, the app mounted in headless Chrome under `default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'`.
- That works because the module entry is deferred by nature, so the classic script runs first. `TestAdminBuiltUI` asserts the kinds, not the document order: the boot script is classic (no `type`, `async` or `defer`) and the module entry is not `async` (6.1 #4).
- `<script type="application/json" id="__NUXT_DATA__">` is not executable and stays.
- Measured by WP5 with `pnpm dev` (Nuxt 4.7.0) against a stand-in upstream on 127.0.0.1:8090: the `nitro.devProxy` key is matched against the full request path, `app.baseURL` included. `/admin/api/session` reaches the upstream unchanged, with `Host: localhost:3000`, so the key stays `/admin/api` as configured.

`scripts/externalize.mjs` (about 30 lines, no dependencies) works on `.output/public/index.html`, the only HTML file that ships (1.6):
- It derives the asset prefix from the module entry's own `src` (`<baseURL>_nuxt/`), never from a literal `/admin/`.
- It replaces each inline `<script>` that has no `src` and whose type is not `application/json` with `<script src="<prefix>boot.<sha256-8>.js"></script>`, and writes that file. The name is `boot.<sha256-8>.js`, nothing else.
- It **fails the build** if any of these remain afterwards:
  - an inline executable script
  - a `<style>` element or a `style=` attribute
  - an `on*=` attribute, a `<base>`, an `<iframe>` or a `<meta http-equiv>`
  - an `http(s)://` or protocol-relative URL in a `src` or `href`
  - in any generated CSS file: an `@import`, an absolute URL, or a `url(...)` that neither resolves to a file in `.output/public` nor starts with `/_hub/`; any reference to `/fonts/`
- It also fails if it found zero or more than two inline scripts. That catches a Nuxt upgrade that changes the bootstrap.

**`assets/main.css` is written for the admin, not copied from the website.** It takes from `[private] web/app/assets/main.css` only the colour tokens (both themes), the base rules and `.keep-dark`, and from today's `admin.css` the form, callout, badge, table and button rules. Nothing else comes over:
- No marketing pieces: hero, bands, wordmark and stamp, code tabs and highlighting, prose, heading anchors, page transitions, the "rise" animation, smooth scroll. The admin CSS has no `@keyframes`.
- Font faces point only at the hub's own routes:
  - `/_hub/display.woff2` (Big Shoulders 800),
  - `/_hub/body.woff2` (Atkinson 400),
  - `/_hub/body-700.woff2` (Atkinson 700, new).

  The web's `/fonts/` faces (Big Shoulders 900, Zen Antique, the `x` extended-Latin subsets) are not referenced. The metric-matched `local()` fallbacks may stay: they fetch nothing.
- No marketing component of the website is copied into the admin. The only shared code is the renderer folder (5).

### 1.3 Serving from Go

- `Deps.AdminUI fs.FS` (new).
  - nil means `fs.Sub(adminDist, "admin_dist")` from `//go:embed all:admin_dist`. `all:` is required: with only `.gitkeep` in the directory, the plain form fails to compile ("contains no embeddable files", measured), and `go build` must work on a fresh checkout without Node.
  - Tests inject an `fstest.MapFS`, so no Go test needs Node.
- Everything is registered inside `mountAdmin`, so with `HUB_ADMIN` unset every `/admin*` path, including `/admin/_nuxt/*` and `/admin/api/*`, is a plain 404, as today.
- `/admin/api/*` is registered whenever `HUB_ADMIN` is on. The shell routes below replace the HTML pages only when the temporary switch `HUB_ADMIN_SPA=true` is set (until WP11 removes the switch and the HTML admin).
- `GET /admin` gives 303 to `/admin/` (public now, it reveals nothing).
- The shell route `/admin/` (any method, so the admin headers always apply):
  - Non-GET/HEAD gives 405 JSON `{"error":"method_not_allowed"}`.
  - The cleaned path (no `..`, no directory listing) is looked up in the FS. A path any of whose elements starts with `.` is 404.
  - **Content negotiation over pre-compressed files** (1.6). For a path `p` the FS holds `p.br` and `p.gz` (text types) or `p` itself (already-compressed types). In order:
    1. `p.br` when `Accept-Encoding` allows `br`, with `Content-Encoding: br`;
    2. `p.gz` when it allows `gzip`, with `Content-Encoding: gzip`;
    3. `p` raw, when it exists;
    4. otherwise `p.gz` streamed through `compress/gzip` (standard library) as identity. That is the uncompressed fallback: no raw copy in the binary, a few lines of code, CPU only for the rare client that refuses gzip.

    Every such response carries `Vary: Accept-Encoding`, the content type of the **original** extension (explicit list: `.js .css .html .json .svg .woff2 .png .ico .txt`; any other extension is 404) and `Content-Length` when known. `q=0` is honoured. There are no ranges and no ETags.
  - Any path under `/admin/_nuxt/`, and any path ending in one of the served extensions above, that is not in the FS is **404** with the admin headers, never `index.html`. A stale chunk or a deploy mismatch then shows as a 404 in the console, not as HTML parsed as JavaScript.
  - Every other path that is not a file gets `index.html` (negotiated as above) with 200, so client routes deep-link. Ids cannot contain `.` today (`idPattern`), but a dotted client path would still deep-link.
- `/admin/api` (no slash) is registered explicitly as `adminRead` (401 signed out, 404 signed in). Otherwise the mux would answer a 307 to `/admin/api/` itself, without the admin headers (measured).
- When the FS has no `index.html` (neither raw nor `.br`/`.gz`, as in a `go build` without the UI), the shell answers 503 with `text/plain` "The admin UI is not built into this hub. Build the image, or run `pnpm hub` in hub/admin-ui." The JSON API keeps working, so the `pnpm dev` proxy flow needs no build. The hub still starts.
- Headers on **every** admin response, shell, assets and API alike, unchanged except the added `connect-src 'self'`. `form-action 'self'` stays: it does not fall back to `default-src`, so dropping it would loosen the policy.
  - `Cache-Control: no-store`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`
  - `Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; font-src 'self'; img-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`
  - `no-store` stays on hashed assets too. It is the tested behaviour, and the admin is opened rarely. Do not optimise this.
- Fonts and icons stay at `/_hub/display.woff2`, `/_hub/body.woff2`, `/_hub/favicon.svg`, `/_hub/apple-touch-icon.png` and `/_hub/logo.png` (the status page's routes), plus `/favicon.ico`.
  - One file is added to `hub/internal/api/home_assets/`: `atkinson-hyperlegible-700.woff2`, served at `/_hub/body-700.woff2`. It is the web's 17,524-byte basic-Latin subset (same `unicode-range` as the 400 the hub already ships). It avoids synthesised bold. The extended-Latin `700x` file is not added.
  - The display face stays at 800 (web uses 900 for h2; not worth another file).

### 1.4 Build

`hub/Dockerfile` gets a first stage, with the web's install line (no corepack, no `packageManager`):

```dockerfile
FROM --platform=$BUILDPLATFORM node:24-alpine AS admin
RUN npm install -g pnpm@12.21.0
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

- The Go build line is unchanged: `CGO_ENABLED=0 … go build -trimpath -ldflags="-s -w"`. The final stage is unchanged: `gcr.io/distroless/static-debian12:nonroot`, one binary. Node never reaches the final image.
- The node image is not digest-pinned, following the existing unpinned `golang:1.27` convention on purpose. Renovate updates both.
- `hub/.dockerignore` adds `admin-ui/node_modules`, `admin-ui/.nuxt`, `admin-ui/.output` and `internal/api/admin_dist`.
- Root `.gitignore` adds `hub/internal/api/admin_dist/*` and `!hub/internal/api/admin_dist/.gitkeep`, plus `hub/admin-ui/{.nuxt,.output}` (`node_modules/` and `.DS_Store` are already ignored).

### 1.5 Development

`scripts/dev-hub.sh` runs `go run ./cmd/hub serve` with:
- `HUB_ID=hub_dev`
- `HUB_RELAY_URL` pointing at `sdk/scripts/stubrelay`, which the script starts
- `HUB_ADMIN=true`, `HUB_ADMIN_SPA=true` (until WP11), `HUB_ADMIN_PASSWORD=correct-horse-battery`, and a random `HUB_MASTER_KEY`
- `HUB_PUBLIC_URL=https://localhost:3000`, `HUB_ADDR=127.0.0.1:8090`
- the db and key in `$TMPDIR`

Then `pnpm dev` serves `http://localhost:3000/admin/` with HMR and proxies `/admin/api` to the hub.
- `changeOrigin: false` keeps `Host: localhost:3000`, so `adminSameOrigin` passes. It compares hosts and ignores the scheme.
- The `Secure` cookie is kept on `http://localhost` by Chrome and Firefox, but not by Safari. This is documented in `hub/README.md`.
- `pnpm dev` does not apply the hub's CSP. To see the real CSP, run `dev-hub.sh --built`: it runs `pnpm hub` first and opens the admin on the hub itself (`http://localhost:8090/admin/`, `HUB_PUBLIC_URL` set to match). There is no runtime "serve the UI from a directory" setting: nothing in the shipped binary reads the UI from disk.

For a real binary: `cd hub/admin-ui && pnpm hub && cd .. && go build ./cmd/hub`.

`go build`, `go vet` and `go test ./...` never need Node, and `sdk/scripts/run-integration.sh` is untouched. The installed `node_modules` trees of nuxt 4.6.4 and reka-ui 2.11 contain no `.go` files (checked), so `./...` does not pick up packages from them.

### 1.6 Footprint (hard requirement)

The owner's rule: the hub stays a fully static, small binary. Concretely:

**Fixed rules**
- `CGO_ENABLED=0`, distroless static, one binary, as today. `size-check.mjs` builds with exactly the Dockerfile's flags and fails if `go version -m` does not report `CGO_ENABLED=0`.
- **No new Go dependency.** `hub/go.mod`'s direct requirements stay `modernc.org/sqlite` and `rsc.io/qr`, and the admin uses only the standard library on top. Brotli is never decoded or encoded in Go. `TestHubDirectDependencies` (`hub/cmd/hub/footprint_test.go`) reads `go.mod` and fails on any other direct requirement. Adding one is an owner decision in a reviewed PR.
- `go build` and `go test ./...` work without Node (1.3 for the 503, 6.4 for the MapFS tests).
- **Embedded assets are pre-compressed.** `scripts/compress.mjs` (no dependencies: `node:zlib`) runs after `externalize.mjs` on `.output/public`:
  1. It deletes what never ships: `200.html`, `404.html`, every `index.html` other than the root one, `*.map`, and any dotfile.
  2. For each `.js .css .html .json .svg .txt` file it writes `<file>.br` (brotli, quality 11, `BROTLI_MODE_TEXT`) and `<file>.gz` (gzip level 9), then **deletes the raw file**. The Go handler serves them as described in 1.3.
  3. Already-compressed types (`.woff2 .png .ico`) stay raw. None are expected: fonts and icons come from `/_hub/`.
  4. Any other file type fails the build.
- **Fonts are subsetted:** one new file only (`body-700`, the 17.5 KB basic-Latin subset, 1.3), and no extended-Latin, Japanese or 900 faces.
- **The renderer is subsetted and lazy:**
  - Only `template.ts` (validator, binder, `formatTimer`, `componentReference`), `symbols.ts`, `examples.ts`, `aiPrompt.ts` and the five components are shared. The website's `highlight.ts`, `snippets.ts`, `sdks.ts`, `strike.ts`, `levels.ts` and `nav.ts` never enter the admin.
  - Only the `templates/*` pages import the renderer, so it lands in their route chunks. `size-check.mjs` fails if the entry chunk, or anything it imports statically, contains a known string of `symbols.ts` (the Lucide bell path `M10.268 21a2 2 0 0 0 3.464 0`).
- **Nothing from the website's marketing side** (components, animation CSS, `@keyframes`, page transitions) is copied (1.2).
- **No UI or helper libraries** beyond `nuxt` and `reka-ui`: no icon, font, image or i18n module, and no QR library (the QR path comes from the hub's `rsc.io/qr`, 2.3). A new runtime dependency is an owner decision.

**Measured baseline** (28 Nov 2026; brotli quality 11, gzip level 9; sizes in bytes; KB = 1,024 bytes):

| What | Raw | gzip | brotli |
|---|---|---|---|
| Hub binary today, `linux/amd64`, `CGO_ENABLED=0 -trimpath -ldflags="-s -w"` | 15,151,264 (14.4 MiB) | | |
| Today's HTML admin, `admin_ui/` (31 files, sum of file sizes) | about 51 KB | 2,425 (admin.css) + 621 (admin.js) | |
| Nuxt 4.6.4 + reka-ui 2.11 skeleton, `ssr: false`, 2 pages, Dialog + Tabs + AlertDialog: all of `_nuxt` | 242,568 | 88,505 | 78,717 |
| of which the entry chunk | 185,936 | 68,545 | 61,111 |
| Renderer TS minified (`template.ts` + `symbols.ts` + `examples.ts` + `aiPrompt.ts`) | 54,301 | 18,397 | 16,147 |

So the floor is about 95 KB brotli before any admin page. The budget leaves room for about 25 pages and their components, but not for a second UI library.

**Budget (hard; `size-check.mjs` fails CI above any line)**

| # | Measure | Limit |
|---|---|---|
| B1 | Sum of every `.br` file plus every raw file in `admin_dist`: the whole admin app as a browser fetches it | **350 KB** (358,400 bytes) |
| B2 | Initial load: `index.html.br` + `boot.*.js.br` + the entry chunk's `.br` + the CSS and `modulepreload`s `index.html` names | **100 KB** (102,400 bytes) |
| B3 | Binary growth from the embedded admin: `linux/amd64` hub built with `admin_dist` minus the same build with only `.gitkeep` | **< 1 MiB** (1,048,576 bytes) |
| B4 | Hub binary, `linux/amd64`, Dockerfile flags | **≤ 16 MiB** (16,777,216 bytes) |

- B3 counts both encodings, so it lands near twice B1: about 2 × 170 KB for the expected app.
- B4 also catches Go code growth from the admin rewrite. It leaves about 1.6 MB of headroom over today.
- Raising any limit is an owner decision, made by editing this table in a reviewed PR.
- `size-check.mjs` prints all four numbers on every run, so a PR shows its delta.

## 2. Frozen JSON admin API

Base path: `/admin/api`.

**Requests**
- Bodies are `application/json`, except the sound upload (2.9).
- A write with a non-empty body and another `Content-Type` gets 415 `unsupported_media_type`. A write without a body (DELETE, take-over, logout) needs no `Content-Type`.
- JSON bodies are limited to 64 KiB (`maxJSONBody`), the sign-in body to 4 KiB. Unknown fields are ignored, as in the sender API's `decodeJSON` (plain `json.Unmarshal`); an unparsable body gives 400 `invalid_json`.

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
| 405 | `method_not_allowed` | | a non-GET/HEAD request to the shell (never produced under `/admin/api`, see 2.2) |
| 409 | `exists` | | create with a live id |
| 409 | `in_use` | `used_by` | admin delete of a template named by a live channel or any feed, or of a sound named by a live channel |
| 409 | `version_conflict` | `version` (current) | template saved by someone else since it was loaded |
| 409 | `managed` | `managed_by` | admin edit or delete of a marked object |
| 409 | `already_revoked` | `revoked_at` | key revoke twice |
| 409 | `not_allowed` | | test message to a channel the person may not use |
| 413 | `too_large` | | body over its limit |
| 415 | `unsupported_media_type` | | |
| 429 | `locked` | `retry_after` (seconds) | sign-in lockout, plus the `Retry-After` header |
| 500 | `internal` | | logged with the error, never details to the client |

### 2.2 Auth, session, CSRF

**Route kinds** (`adminAPIRoutes()` is one table that the tests enumerate; the HTML admin's `adminRoutes()` stays as it is until WP11):

| Kind | Checks, in order |
|---|---|
| `adminShell` | headers only (public) |
| `adminLogin` | headers, Origin/Referer (403 `bad_origin`), lockout (429), JSON content type (415), body limit 4 KiB (413), decode (400), password (see below) |
| `adminRead` | headers, session (401) |
| `adminWrite` | headers, session (401), Origin/Referer (403 `bad_origin`), `X-CSRF-Token` constant-time against the session's token (403 `bad_csrf`), then content type and body limit |
| `adminUpload` | same as `adminWrite`, but multipart with the upload limit |

- Every method other than GET and HEAD on a signed-in route is `adminWrite` or `adminUpload`. That covers POST, PUT and DELETE.
- The catch-all `/admin/api/` (and the exact `/admin/api`) dispatches on the method. Go's mux sends a wrong-method request on a known path (for example `DELETE /admin/api/settings`) to this catch-all, not to a 405, as measured.
  - GET and HEAD run the `adminRead` checks: 401 signed out, then 404.
  - Every other method runs the `adminWrite` checks (session 401, origin 403, CSRF 403) and then answers 404 `not_found`. A typo path never skips the origin and token checks.
  - No route under `/admin/api` answers 405.

**Sign-in, in this exact order** (the lockout tests depend on it):
1. The headers.
2. Origin/Referer: 403 `bad_origin`.
3. The lockout: 429 `locked` while the address waits. This happens before the body is read and before PBKDF2, so a locked address costs nothing whatever it sends.
4. The content type: 415.
5. The body limit, 4 KiB: 413.
6. The JSON decode into `{password any}`: 400 `invalid_json` for unparsable JSON.
7. The PBKDF2 compare. A missing, non-string or empty `password` counts as a wrong password: `fail()`, then 401 `wrong_password`.

Responses 403, 413, 415 and 400 do not count as failures. Today's code also checks the lockout before the password and counts `""` as a failure. The new part is that the lockout check comes before the body is read.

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
  - Sign-out stays stateless, as today: it clears the cookie in this browser but does not revoke it. A copied cookie stays valid until its expiry (12 h at most) or until the admin password changes. The README says so.

**SPA side**
- `useApi` sends `X-CSRF-Token` on every non-GET.
- On 401 it clears the session and goes to `/login?next=<path>`.
  - Before it leaves, the template editor writes its unsaved state (id, body text, sample data, `base_version`) to `sessionStorage` under `admin:draft:<route path>`. The editor restores it after sign-in and offers "Discard". Other forms are short and are not kept. Nothing in the draft is secret.
  - `next` is honoured only through `utils/next.ts: safeNext(next)`. It returns `next` only when all of these hold, and `/` otherwise:
    - it starts with exactly one `/` (not `//`, not `/\`);
    - it contains no `\` and no control character (with a single leading `/` there is no room for a scheme);
    - it is unchanged by decoding (`/%2f%2fevil` is refused);
    - `router.resolve(next)` matches a real route other than `/login`.

    Navigation then uses `navigateTo(next)` with an internal path only, never `external: true`.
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
  - call `saveChannel(id, in, store.ByAdmin)`, whose store write refuses a marked row (3.1).
  - The audience is always sent by the admin, so the sender-side "omitted keeps the stored one" rule does not come into play.
- `DELETE /admin/api/channels/{id}`: 204 (soft delete), 404, 409 `managed`.
- `POST /admin/api/channels/{id}/take-over`: 200 with the object (`managed_by: ""`), or 404. Idempotent.

### 2.6 Groups

Group object: `{"id": "oncall", "members": ["alex", "bob"], "managed_by": "", "used_by": [{"id": "alerts", "name": "Alerts", "mode": "only"}]}`.
- `used_by` lists the live channels whose audience names the group. It is a different shape from the template and sound `Use` on purpose: only channels name groups, and the effect sentence needs `mode`. The SPA's delete dialog derives the effect sentence from `mode` (`utils/format.ts: groupEffect`). It also keeps the "Feeds can name a group too" note, and "No channel uses this group" when the list is empty.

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

List item: `{"id", "version": 3, "nodes": 11, "used_by": [Use], "managed_by"}`. `nodes` is today's `adminNodes`, and 0 if the body is unreadable.

`Use` is `{"kind": "channel", "id", "name"}` for a live channel, or `{"kind": "feed", "id", "external_user_id", "name"}` for a feed whose published `template_id` or admin override names the template (`name` is the feed's effective title). Sounds use the same `Use` shape, with channels only.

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
  - Otherwise: `saveTemplate(id, base_version+1, body, store.ByAdmin)`, 200 with the detail and `"changed": true`.
  - Also 404, 409 `managed`, 400 `invalid_template`.
  - The store's `WHERE excluded.version > templates.version AND templates.managed_by = ''` guards the race between the check and the write. A version race maps to `version_conflict`; a row marked in between maps to `managed` (3.1).
- `DELETE /admin/api/templates/{id}`: 204, 404, 409 `in_use` with `used_by`, 409 `managed`.
  - The admin's in-use rule is wider than the sender API's: a feed naming the template, through its published `template_id` or the admin override, also blocks the delete. The sender `DELETE /api/v1/templates/{id}` keeps today's channel-only rule, so openapi is unchanged.
  - A feed whose template was deleted anyway (through the sender API) behaves as today. The device gets the stale `template_id`. The admin feed page shows "Template <id> no longer exists" next to it.
- `POST /admin/api/templates/{id}/take-over`: 200 or 404.

The editor checks the template live with the shared TS `check()` (parity-tested against the Go validator's `cases.json`). The server stays the authority on save. The editor turns its text into the request object itself: `JSON.parse` of the textarea after `\r\n` becomes `\n` (a vitest, 6.4). The server never sees the text. There is no "check" endpoint: the live check replaces the old "Check without saving" round trip.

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

- A feed nobody overrode has `"override": null` as a whole (not an object of three nulls).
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
    - `fields.template_id`: an unknown template ("" is allowed: automatic layout);
    - `fields.audience…`: `checkAudience` or `checkGroupsExist`;
    - `fields.audience`: "A personal feed is only for its person." for a non-null audience on a personal feed.
  - Afterwards it calls the same widget reload as a publish. The devices are those allowed by the **old or the new** effective audience, so a device that just lost access reloads and drops the feed.
  - Logs "admin: feed override saved" with `feed_id` and `external_user_id`.
- Resetting to the publisher's values is a PUT with three `null`s. There is no separate route.

Feeds carry no `managed_by`: they are published by software, not Terraform. The admin does not delete feeds (out of scope).

### 2.9 Sounds

Sound object: `{"id", "content_type": "audio/x-caf", "size": 32051, "sha256_prefix": "a1b2c3d4e5f6", "used_by": [Use], "managed_by"}` (`Use` as in 2.7, channels only). `sha256_prefix` is the first 12 hex characters, and the full hash is never sent. The SPA shows the type label (CAF/WAV/AIFF) and the size ("31.3 KB").

Endpoints:
- `GET /admin/api/sounds` returns `{"sounds": [...]}`.
- `PUT /admin/api/sounds/{id}` (`adminUpload`) creates or replaces a sound.
  - The body is `multipart/form-data`. The handler reads the first part named `file` and ignores every other part. It calls `r.MultipartForm.RemoveAll()` when it is done.
  - The part's `filename` is used only for the extension fallback of `adminSoundType` (magic bytes first). It is **never stored, never logged and never returned**.
  - `Sound.Filename` stays `id + ext`, produced by `saveSound` exactly as for the sender API (`catalog.go`). That field reaches the relay and push payloads through `SoundFilename`, so a client-chosen name must never reach it.
  - The id is in the path and must match `idPattern` (400 `fields.id`).
  - Session, origin and `X-CSRF-Token` are checked **before** the body is read. The body is limited to `maxSoundBytes + 64 KiB`, and 413 `too_large` above that.
  - Returns 200 with the object (201 when it created one).
  - 400 `fields.file`, with the sentence for each case:
    - no file or an empty file: "Choose a sound file."
    - `unsupported_media_type`: "This is not a CAF, WAV or AIFF file. Convert it first, for example in a sound editor."
    - over 1 MB but under the cap (`body_too_large`): "This file is larger than 1 MB. Choose a smaller one."
    - `sound_too_long`: "This sound is 30 seconds or longer. A notification sound must be shorter than 30 seconds."
    - other: "This does not look like a valid <TYPE> file. Check that it is not damaged and try again."
  - 409 `managed` when the existing sound is marked (decided in the store write, 3.1).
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
| layout links `/favicon.ico`, `/_hub/favicon.svg`, `/_hub/apple-touch-icon.png` | the same three links in `app.head` (1.2) |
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
| catch-all `/admin/` | shell catch-all (public; 404 for missing asset paths, 1.3) + API catch-all `/admin/api/` (401 / 404, method-dispatched, 2.2) |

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

**Provenance: the guard is part of the write**
- `Channel.ManagedBy`, `Sound.ManagedBy`, a new `Template.ManagedBy` and `Group.ManagedBy` are read everywhere these are scanned.
- Every catalog write and delete takes who is writing:

  ```go
  // By says who writes a catalog object. Sender writes carry the X-Hansho-Managed-By value ("" clears the mark);
  // admin writes are refused by the store itself when the row is marked, so a check and a write can never race.
  type By struct{ ManagedBy string; Admin bool }
  var ByAdmin = By{Admin: true}
  ```
  The signatures become `UpsertChannel(c, by)`, `DeleteChannel(id, now, by)`, `PutGroup(id, members, by)`, `DeleteGroup(id, by)`, `PutTemplate(id, version, body, by)`, `DeleteTemplate(id, by)`, `PutSound(snd, by)` and `DeleteSound(id, by)`.
- A sender write sets `managed_by = excluded.managed_by` on conflict (`by.ManagedBy`).
- An admin write sets `managed_by = ''` and adds `WHERE <table>.managed_by = ''` to the `ON CONFLICT … DO UPDATE`. `PutTemplate` combines it with its version guard. `PutGroup` does the same on its `groups` row inside its transaction, before it touches `group_members`, and rolls back when that changes no row.
- An admin delete adds `AND managed_by = ''`.
- When an admin write or delete changes no row and the row exists, the store re-reads it inside the same transaction. It returns `ErrManaged` when the row is marked, else `ErrVersionConflict` (templates) or `ErrNotFound`. The API maps `ErrManaged` to 409 `managed`.
- `DeleteTemplate(id, ByAdmin)` also refuses while a feed names the template, published or as an override: `NOT EXISTS (SELECT 1 FROM feeds WHERE template_id = ? OR admin_template_id = ?)`, reported as `ErrInUse`. The sender variant keeps the channel-only check, and the message of `ErrInUse` becomes "still in use".
- `TemplateUses(id)` returns the channels and feeds for `used_by` (2.7).
- `ClearManagedBy(table, id string) (bool, error)` is the take-over: a single `UPDATE … SET managed_by = ''`. `table` must be one of the four, otherwise it panics. It returns false when the object does not exist (a deleted channel counts as missing).
- A sender write that lands after a take-over marks the object again, as intended (behaviour 37).
- Delete does not touch the mark. A soft-deleted channel that is re-created gets the mark of the creating write.
- The HTML admin passes `By{}` until WP11 deletes it. It then behaves exactly as today: like any write without the header, it clears a mark.

**Feeds**
- `Feed` gains `AdminTitle, AdminTemplateID *string` and `AdminAudience *Audience`. `Title`, `TemplateID` and `Audience` stay the **published** values.
- New read-side `EffectiveTitle` and `EffectiveTemplateID`, next to the existing `Effective` audience.
- Today two expressions decide a feed's audience: `feedAudienceCols` (used by `GetFeed`, `GetFeedForUser`, `ListFeeds`) and an inline `COALESCE(f.audience_json, c.audience_json, '')` in `ListFeedsForUser`, the query behind `GET /device/v1/feeds`. Both are replaced by one constant:
  ```go
  const feedEffectiveAudienceSQL = `COALESCE(f.admin_audience_json, f.audience_json, c.audience_json, '')`
  const feedEffectiveTitleSQL    = `COALESCE(f.admin_title, f.title)`
  const feedEffectiveTemplateSQL = `COALESCE(f.admin_template_id, f.template_id)`
  ```
  `feedCols`, `ListFeeds` and `ListFeedsForUser` all use them.
- An admin audience is therefore enforced by `GET /device/v1/feeds`, `GET /device/v1/feeds/{id}` and the reload fan-out, not only shown (ADR 0001).
- A store test fails if `feeds.go` contains any other `audience_json` `COALESCE`.
- `scanFeed` and `feedCols` grow from 9 to 12 columns (the three raw `admin_*` values, so the admin can show published and override side by side). `GetFeed`, `GetFeedForUser` and `ListFeeds` change with them. `FeedListing` carries the effective title.
- The effective title and template are `COALESCE(f.admin_title, f.title)` and `COALESCE(f.admin_template_id, f.template_id)`.
  - The device routes (`listFeeds`, `getFeed`) and `ListFeedsForUser` switch to the effective values.
  - `template_id` is not part of the feed signature (id, updated_at, sha256(data)), so nothing changes for verification.
  - An override does **not** bump `updated_at`. `updated_at` stays the publisher's data time. The apps re-fetch on every reload without comparing it: `[private] app/HanshoKit/Sources/HanshoApp/FeedService.swift` `refresh` and `[private] android/engine/…/services/FeedService.kt` `refresh` both GET, verify and overwrite the cache unconditionally. So the override's reload shows the new template and title. Behaviour 39 pins the hub side.
- `UpsertFeed` is unchanged: it writes only published columns.
- `SetFeedOverride(id, user string, title, templateID *string, aud *Audience) (bool, error)` writes the three admin columns in one `UPDATE`, and never touches `updated_at`.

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

Record this as **[private] ADR 0005** "A feed's admin edits are overrides beside the publisher's values" (WP12).

## 4. Provenance and the provider change

**Hub, sender API (`catalog.go`, `audience.go`)**
- `PUT /api/v1/{channels,groups,templates,sounds}/{id}` reads `X-Hansho-Managed-By`.
  - It is trimmed and must match `^[a-z][a-z0-9-]{0,31}$`. Anything else gives 400 `invalid_request` with field `X-Hansho-Managed-By`.
  - Absent means `""`.
- The value is passed as `store.By{ManagedBy: v}` to `saveChannel(id, in, by)`, `saveGroup(id, members, by)`, `saveTemplate(id, version, body, by)` and `saveSound(id, ct, data, by)`.
- A template PUT that carries the header still has to carry a higher `version`, as every template PUT does. Otherwise it is 409 `version_conflict` and nothing is marked. The provider already reads the current version and sends the next one (`resource_template.go`).
- So a write without the header clears the mark, and Terraform can always overwrite.
- DELETE ignores the header.
- Sender `GET` views do not expose `managed_by`, so openapi is unchanged.
- The header is documented in `hub/README.md` ("Provenance"), not in the spec. It is a convention between the hub and our provider (ADR 0004 governs SDK surface, which is not touched).

**Hub, admin**
- Every admin write and delete of a marked object returns 409 `managed`.
- `ManagedBadge` shows "Managed by Terraform" (or "Managed by <value>") and makes the form read-only with `disabled` and `aria-readonly`. The note says: "Terraform owns this. Change it in your Terraform code; changes here would be undone by the next apply."
- "Take over in the admin" opens a reka `AlertDialog`: "Terraform only writes an object when it finds a difference. Until then this stays unmarked and editable here. The next apply that finds a difference overwrites what you changed here and marks it again, unless you remove it from your Terraform state (`terraform state rm` or a `removed` block)."
  - On confirm it calls `POST …/take-over`.
  - Log line "admin: took over" with `kind`, `id` and `managed_by`.
- **Marking follows diffs.** Terraform runs Update only when the plan differs, and the template resource sends no PUT when the stored body already equals the wanted one. So:
  - objects that Terraform already manages stay unmarked until Terraform next changes them, and a provider upgrade does not change them;
  - an object taken over and left equal to the Terraform config is not marked again.

  This is a documented limit, not something to fix. A fix would need the sender GET to expose the mark, which is an openapi change, and that is out of scope.
- Unmarked catalog pages keep a softer general note: "If you manage this hub with Terraform or scripts, the next apply that finds a difference overwrites changes made here."
- The README gives the one workaround that always works: change a field in the Terraform config (for a template, its body) and apply. `terraform apply -replace` is **not** a workaround. It deletes first, and that fails with 409 `in_use` for a template or sound a channel uses.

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

**Owner:** the public repo owns the renderer, at `hub/admin-ui/app/template/`.
- Template fixtures already live in the public repo (`hub/internal/template/testdata`), and the website's `template.test.ts` reads them from a public clone (`HANSHO_PUBLIC`, default `../hansho-public`). `[private] app/scripts/sync-template-fixtures.sh` copies them only into the Swift test resources. The renderer now follows the same public-to-private direction.
- The validator it ports (`hub/internal/template/validate.go`) and its parity fixtures are already public.
- The private repo can check that its copy is current, because it can read the public repo. The reverse is impossible.

**Licence: MIT.** `hub/` is AGPL-3.0 (CONTRIBUTING). Code that a private, network-served website copies must not carry AGPL source-offer duties. So:
- `hub/admin-ui/app/template/LICENSE` is MIT, and every file in the folder starts with `// SPDX-License-Identifier: MIT` (`<!-- … -->` in `.vue`).
- `symbols.ts` keeps its ISC Lucide notice under the SPDX line.
- `CONTRIBUTING.md` "Licensing of contributions" gains one sentence: "Contributions to `hub/admin-ui/app/template/` are licensed under MIT, like `sdk/`."
- The owner confirms the publication (IP) and the licence when merging WP8 (8).

**Contents of the shared folder** (as it exists today in `[private] web/`)
- From `web/app/utils/`: `template.ts` (validator, binder, `componentReference`), and `timerFormat.ts` (`formatTimer`, which `TplNode` imports; it is a separate file today), `symbols.ts`, `templateExamples.ts` (renamed `examples.ts`) and `aiPrompt.ts`.
- From `web/app/components/template/`: `TplNode.vue`, `TplCard.vue`, `TplSurface.vue` and `TplPhone.vue`.
- From `web/app/components/`: `MarkIcon.vue`. The website's `FlowDiagram`, `LiveMock` and `PhoneLock` use it too, so web imports it from `~/template/MarkIcon.vue` afterwards (WP12).
- Nothing else. The web-only `highlight.ts`, `snippets.ts`, `sdks.ts`, `strike.ts`, `levels.ts` and `nav.ts` stay in web (1.6).

**Portability rules** (so both apps import the folder untouched):
- Relative imports with the **explicit `.ts` extension** (`./template.ts`), the web's current convention. `node --test` runs these files with type stripping, and an extensionless import fails there with `ERR_MODULE_NOT_FOUND`.
  - `.vue` files import `./TplCard.vue` and `./template.ts`.
  - No `~` alias and no auto-imports: today's `~/utils/template` and `~/utils/symbols` imports in `TplNode`, `TplCard` and `TplSurface` become relative.
  - The admin's `tsconfig.json` sets `allowImportingTsExtensions`.
  - A CI grep (WP10) fails on `from '~`, `from "~` or an extensionless relative import inside `app/template/`.
- Explicit `import { computed, ref, watch } from 'vue'`, and components imported explicitly (`TplSurface` imports `MarkIcon` itself).
- The only CSS variables used are `--ease`, `--sumi` and `--hi`. `.keep-dark` is defined in both apps' `main.css`.
- **No `v-html` anywhere, the renderer included.**
  - `symbols.ts` stores each icon as structured elements, `[tag, attrs][]`, instead of an SVG string. The tags are `path`, `circle`, `rect`, `line`, `polyline` and `polygon` (all the current table uses). The attributes are `d cx cy r x y x1 y1 x2 y2 width height rx ry points fill`.
  - `TplNode` renders `<component :is="tag" v-bind="attrs">` only when the tag is in that whitelist. A one-off conversion script turns the table into this form. It is not kept.
  - This drops both `eslint-disable vue/no-v-html` comments (`TplNode.vue` lines 104 and 130 today). The CI `v-html` grep then has no exception.
- `symbolIcon(name)` looks names up with `Object.hasOwn(names, n)` and `Object.hasOwn(icons, id)`, so `__proto__` or `constructor` resolves to no icon.
- **Images are off unless a page turns them on.** `TplPhone` provides `tplImages` (`provide/inject`). `TplNode` injects it with the default `false`, so no component on the way down can drop it.
  - With `false`, an `image` node always renders the `.tplb-photo` placeholder and never an `<img src=node.url>`. That is required by "no external request" and `img-src 'self'`.
  - The website's builder provides `true` where it wants real images.
- The admin ticks `now` once a second while the editor is open.

**Tests** (`template.test.ts`, `node:test`, no dependencies, runs in both repos):
- Validator parity with `hub/internal/template/testdata/*.json` and `cases.json`.
- The binder tests that today's web test has inline (numbers from numeric strings, clamps, `foreach` budget). There are no `bind/` fixture files, and none are created.
- Every starter in `examples.ts` passes `check()` and binds (replaces `TestAdminStartersAreValid`).
- `aiPrompt()` mentions every component in `componentReference()` (replaces `TestAdminAIPromptCoversTheValidator`).
- `symbolIcon('__proto__')`, `symbolIcon('constructor')` and `symbolIcon('<svg onload=x>')` return null.
- Fixtures are read from `$HANSHO_PUBLIC/hub/internal/template/testdata` when `HANSHO_PUBLIC` is set (the web's existing variable), else relative to the test file (`../../../internal/template/testdata/`), which holds in the public repo.

**The private side** (WP12):
- `[private] app/scripts/sync-template-fixtures.sh` also copies `hub/admin-ui/app/template/` into `web/app/template/`, with a "generated from Recodive/hansho@<sha>, do not edit" header under the SPDX line.
- The web pages and components import from `~/template/...`, and the old copies are deleted.
- The web's `template.test.ts` keeps only its web-only checks (highlight, snippets, SDK and docs parity).
- Web gains a `test` script that runs both files with `HANSHO_PUBLIC` defaulting to `../../hansho-public`. Web has no test script today.

**The editor** (`templates/[id].vue`)
- Layout:
  - A textarea with reka `Tabs` (Template / Sample data).
  - The live `check()` result under it, with the path, in a `role="status"` or `role="alert"` region.
  - The preview: `TplPhone` > `TplSurface` (notification, activity, widget) with `bind(template, data)`.
- **The preview renders only a body that passed `check()`.** While the text is invalid it keeps showing the last valid render, dimmed, with "Showing the last valid version". It shows an empty state if there has been none. It never renders an unvalidated tree.
- Controls: a starter picker and a copy-AI-prompt button (using `aiPrompt(reference, body, lastError)`).
- The old "Preview in the template builder" external link goes.
- The renderer is imported only by `pages/templates/*`, so it is a route chunk and not part of the entry (1.6).

## 6. Behaviours that must survive, and the test strategy

### 6.1 Preserved (each becomes or stays a Go test in `hub/internal/api`)

**Gating and headers**
1. With `HUB_ADMIN` unset, every one of these is a 404: `/admin`, `/admin/`, `/admin/login`, `/admin/keys`, `/admin/_nuxt/x.js`, `/admin/api/session`, `POST /admin/api/login`.
2. The hub refuses to start with an admin password under 12 characters, as today in `config.go`.
3. Every admin response carries the five headers of 1.3, checked by `checkAdminHeaders` on the shell, assets, 401, 403, 404, 413, 429 and success. That includes a missing asset (`/admin/_nuxt/missing.js`, `/admin/foo.css`), which is 404 and never `index.html`.
4. The shell, run through `TestAdminBuiltUI` against the real build (it decodes `index.html.gz` and the CSS with `compress/gzip`), has:
   - no inline executable script, no `<style>`, no `style=` and no `on*=`;
   - no external URL;
   - every `src` and `href` resolving to a file in the FS, or starting with `/_hub/` or being `/favicon.ico`;
   - the `boot.*.js` script is a classic script (no `type=module`, `async` or `defer`), the module entry has no `async`, and both are present in the FS;
   - every `url()` in the CSS resolving to a file in the FS or under `/_hub/`.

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
19. `TestAdminAPIRoutesNeedSignIn` enumerates `adminAPIRoutes()` (new name: the old `TestAdminRoutesNeedSignIn` keeps testing the HTML admin until WP11):
    - every `adminRead`, `adminWrite` and `adminUpload` route answers 401 `signed_out` without a session, the API catch-all included;
    - signed in, an unknown `/admin/api/x` gives 404, and so does the exact `/admin/api` (with the admin headers, no mux redirect);
    - a known path with a wrong method (`DELETE /admin/api/settings`) is handled by the catch-all, never a 405;
    - the public set is exactly the shell and `POST /admin/api/login`.
20. `TestAdminAPIWritesNeedCSRF` enumerates every write and upload route and gives 403 for:
    - no token, a wrong token, an empty token;
    - a token from another session;
    - another Origin, no Origin and Referer, a foreign Referer.
    The enumeration includes the API catch-all with `POST /admin/api/nope` and no token (403, not 404). A refused pair request creates no ticket and returns no `hansho://` link. The check order is session, then origin, then token, then body.
21. Size limits:
    - A JSON body over 64 KiB gives 413 `too_large`, and a 3,000-member group fits.
    - An upload over the cap gives 413.
    - An upload between 1 MB and the cap gives 400 `fields.file`.
    - An upload without a session gives 401, and its body is not read. The test sends `PUT /admin/api/sounds/x` with a 2 MB body through a reader whose `Read` fails the test.
    - The same holds for an upload with a bad origin or token: 403, body not read.

**Rendering and logging**
22. User text is never HTML. The SPA uses interpolation only, and a vitest renders `Bob <b>phone</b>` as text. `v-html` is banned by a grep in CI over all of `hub/admin-ui/app`, with no exception: the renderer draws icons from structured data (5).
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
    - a feed override naming template X makes `DELETE /admin/api/templates/X` give 409 `in_use` with a `feed` entry in `used_by`, and so does a feed's published `template_id`;
    - the sender `DELETE /api/v1/templates/X` in the same state still succeeds (channel-only rule, openapi unchanged).
    (The old `\r\n` normalisation moves to the editor, as a vitest: the server now receives a JSON object, not text.)
32. Sounds:
    - for every fixture file, the admin's accept/refuse verdict equals the sender API's `PUT`;
    - a file with no extension and WAV bytes is accepted;
    - an existing id is replaced;
    - in use gives 409;
    - an upload whose part is named `../../x\n.caf` is stored with `Store.SoundFilename(id) == id + ".caf"`, and the client name appears in no response and no log line;
    - parts other than the first `file` are ignored.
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
36. A sender PUT with `X-Hansho-Managed-By: terraform` marks the object, and one without the header clears it. This holds on all four kinds, including a template PUT (with a higher version; a same-version PUT with the header is 409 `version_conflict` and marks nothing). A bad header value gives 400. DELETE does not care.
37. Admin PUT and DELETE on a marked object give 409 `managed` and change nothing. Take-over clears the mark, after which the admin can edit. The sender API can still overwrite and re-mark a taken-over object.
    - The guard is in the store. A store test calls each admin write and delete (`By{Admin: true}`) directly on a row marked after the API-level read would have happened: `ErrManaged`, row unchanged, mark kept. This is deterministic, with no timing race in the test, and covers all four kinds and `PutGroup`'s members.

**Feed overrides**
38. After an override, a re-publish with a different title, template and audience changes `published` but not `effective`.
39. The device listing and `getFeed` use the effective title and template. After an override, `GET /device/v1/feeds/{id}` shows the new `template_id` with the **unchanged** `updated_at` and a valid signature.
40. An admin `only` audience hides the feed from a device outside it on `GET /device/v1/feeds` (absent from the list), on `GET /device/v1/feeds/{id}` (403 `no_access`, as today) and in the reload fan-out. An admin audience that widens a feed shows it on all three. The store test of 3.1 (no second audience `COALESCE`) runs with these.
41. A reset (three nulls) restores the published values.
42. A personal feed refuses an audience override.
43. The reload goes to devices in the old or new audience.

**Templates**
44. A PUT with a stale `base_version` gives 409 `version_conflict` with the current version, and nothing is written.

**Serving and footprint**
45. Shell serving over a `fstest.MapFS` holding `index.html.br`, `index.html.gz`, `_nuxt/a.js.br`, `_nuxt/a.js.gz` and `.gitkeep`:
    - `Accept-Encoding: br, gzip` gets the `.br` bytes with `Content-Encoding: br`;
    - `gzip` gets the `.gz` bytes;
    - `identity`, `br;q=0, gzip;q=0` or no header gets the decoded bytes with no `Content-Encoding`;
    - every one carries `Vary: Accept-Encoding` and the type of the original extension.

    `/admin/.gitkeep` and `/admin/_nuxt/.x` are 404. `/admin/channels/alerts` gets `index.html` (200), `/admin/_nuxt/missing.js` gets 404, and an FS without `index.html` gives the 503.
46. `TestHubDirectDependencies`: `hub/go.mod` requires directly only `modernc.org/sqlite` and `rsc.io/qr`.

**Sign-in order**
47. A locked address gets 429 for a malformed body, a wrong content type and an oversized body, and the body is not read. `{}` and `{"password": 1}` each count as one of the five free tries. 400, 403, 413 and 415 count as none.

### 6.3 Deliberately changed (called out in the PR and the README)

- **No JavaScript, no admin.** The README claim "server-rendered … works without JavaScript" is removed. `<noscript>` says the admin needs JavaScript.
- **Public shell.** The shell and assets load without a session, because they contain no data. Only `/admin/api` is gated.
- **Redirects become status codes.** The API answers 401 JSON where pages answered 303 to `/admin/login`, and the SPA router does the redirect.
- **JSON sign-in.** Sign-in answers JSON (200/401/429/403) instead of 303 or HTML.
- **CSRF in a header.** The token moves from a form field to `X-CSRF-Token` and is checked before the body is read. A broken body now gives 400 `invalid_json`, not 403.
- **Sign-in reads no body while locked.** The lockout check moves before the body is read.
- **Sign-out is stateless (unchanged, now stated).** It clears the cookie but does not revoke it. A copied cookie works until expiry or a password change.
- **Compressed admin assets.** The admin is served pre-compressed with `Vary: Accept-Encoding` (1.3, 1.6).
- **CSP.** It gains `connect-src 'self'`. Nothing else changes.
- **Template conflicts.** A save made while someone else raised the version is refused (409), instead of silently becoming the next version.
- **Confirm pages.** They become dialogs, and there are no GET confirm routes.
- **Feeds.** They are editable, through overrides.
- **Duplicated code removed.** The AI prompt and starters exist once, in TypeScript.

### 6.4 Test layers

**Go**
- `admin_api_test.go` (framework: 1 to 23, 45, 47), `provenance_test.go` (36, plus the sender half of 37: re-marking after take-over), `admin_api_catalog_test.go` (29-33, 37-44), `admin_api_people_test.go` (24-28, 34, 35), `hub/cmd/hub/footprint_test.go` (46).
- Until WP11 the old `admin_test.go`, `admin_catalog_test.go` and `admin_templates_test.go` keep testing the HTML admin. WP11 deletes them with it (mapping in 7).
- They use a new `apiBrowser` in `admin_api_test.go` (cookie jar, address, `signIn` through `POST /admin/api/login`, JSON bodies, the CSRF header from `/session`), plus a `fstest.MapFS` UI. They reuse `checkAdminHeaders` and `captureLog` from `admin_test.go`. WP11 moves those two helpers into `admin_api_test.go` before it deletes `admin_test.go`. No new test in the package may reuse an old test's name.
- `TestAdminBuiltUI` skips when `admin_dist/index.html.gz` is absent and runs in the CI `admin` job.

**Contract: golden responses** (Go writes them, TypeScript types them)
- Every JSON handler test writes the response body it asserts to `hub/internal/api/testdata/admin/<area>-<endpoint>-<case>.json`. It compares the body with the file and fails on a difference. `HANSHO_GEN_ADMIN_GOLDEN=1 go test ./internal/api -run Admin` rewrites the files, the same pattern as the webhook vectors.
- `hub/admin-ui/test/contract/*.ts` imports each file and writes `… satisfies <Type>` against `app/api/contract.ts`, and `pnpm typecheck` checks them.
- A field rename on either side then fails CI. A WP that changes a shape changes Go, the golden file and `contract.ts` in one PR. Go tests stay Node-free: they only read and write JSON.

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
- Template editor:
  - a starter loads, the live check shows its path, and the preview renders;
  - an invalid body keeps the last valid preview and never renders the unvalidated tree;
  - `\r\n` in the textarea becomes `\n` in the request object;
  - an `image` node with `url: "https://evil.example/x.png"` renders no `<img>` and no element with a `src` attribute or a `url(` style;
  - a 401 during save stores the draft in `sessionStorage` and restores it after sign-in.
- `TplNode` icons: a known symbol renders only whitelisted SVG elements, and `__proto__`, `constructor` and `<svg onload=x>` render no icon.
- `safeNext`: `//evil.example`, `/\evil.example`, `https://x`, `javascript:x`, `/%2f%2fevil`, `/login` and an unknown route all give `/`, while `/channels/alerts?x=1` is kept.
- Login: 401 and 429 messages; a signed-in visit to `/login` goes to `/`.
- `useApi`: the CSRF header, 401 redirect, one `bad_csrf` retry.

**The one Playwright e2e** (`hub/admin-ui/e2e/admin.spec.ts`)
- Setup: it builds the hub with the generated UI, starts it with `stubrelay` and the env of 1.5 (`HUB_PUBLIC_URL=https://localhost:<port>`), and runs headless Chromium against `http://localhost:<port>/admin/`. Chromium keeps `Secure` cookies on `localhost`, so no TLS listener is needed.
- The hub runs with `HUB_ADMIN_SPA=true` until WP11 makes the SPA the only admin.
- Listeners for `securitypolicyviolation`, `console.error` and requests to another origin are attached before the first navigation and stay on for the whole run. Any event fails the test.
- The flow:
  1. Sign in.
  2. Visit every page of 1.1 once.
  3. Create a channel with a button.
  4. Create a template from a starter that contains an `image` node with an `https://` URL, and see the preview. Zero cross-origin requests is the assertion.
  5. Mark a group through the sender API with the header, see the badge, and take it over.
  6. Override a feed.
  7. Send a test message and open its status.
  8. Sign out.
- Along the way it opens every overlay kind the app uses at least once: `Dialog` (a confirm), `AlertDialog` (take-over), `Tabs` (the editor), a `Toast` (after a save) and a `Tooltip`. Selects are native `<select>` (1.2, 8).
- That is the real check that reka-ui and Vue never need inline style or script under the strict CSP.

## 7. Work packages

Rules:
- Each WP lists the only files it may create, change or delete. Where a WP owns a section of a shared file, the section is named.
- A WP ends with `gofmt`, `go vet` and `go test ./...` green in `hub/`, and from WP5 on with `pnpm test` and `pnpm typecheck` green in `hub/admin-ui`. From WP10 on `pnpm size` must pass too. The hub stays green and **releasable after every WP**.
- The contract in section 2 is fixed. A WP that needs a change edits this file in the same PR and says so.
- No WP adds a Go dependency (1.6). Only WP5 touches `package.json` and the lockfile.

| WP | Scope | Files it owns | Depends on |
|---|---|---|---|
| **WP1 Store + sender provenance** | Migration 006. Store fields and methods of 3.1: `By`/`ByAdmin`, the guarded writes and deletes, `ErrManaged`, `ClearManagedBy`, `TemplateUses`, the admin template in-use rule with feeds, the three `feedEffective*SQL` constants used by `feedCols`, `ListFeeds` and `ListFeedsForUser`, the 12-column `scanFeed`, `SetFeedOverride`. Header parsing on the four sender PUTs, passed as `By` to the four `save*`. `saveFeed` extracted from `putFeed` (validation + upsert + `notifyFeed(old, new Audience)`). Device feed routes use effective values. **Mechanically** passes `store.By{}` at the HTML admin's call sites, so it behaves as today. README "Provenance" (marking follows diffs, the one workaround). | `hub/internal/store/migrations/006_provenance_and_feed_overrides.sql`, `hub/internal/store/{catalog,audience,feeds}.go`, new `hub/internal/store/provenance_test.go`, `hub/internal/api/{catalog,audience,feeds}.go`, new `hub/internal/api/provenance_test.go`, one-line edits in `hub/internal/api/admin_{channels,groups,templates,sounds}.go`, mechanical `By` argument edits in the existing callers `hub/internal/store/{audience_test,store_test}.go` and `hub/internal/delivery/{activities_test,helpers_test,pages_test}.go`, `hub/README.md` (Provenance section only) | none |
| **WP2 Admin JSON framework (Go), beside the HTML admin** | New `admin_api.go` with everything below. **Nothing of the HTML admin is deleted or changed in behaviour**, its CSP included: the API and shell wrapper sets its own CSP with `connect-src 'self'`. `adminFieldText` is new code with today's sentences copied; the old mappers stay until WP11. Goldens for session and login. `TestHubDirectDependencies`. | new `hub/internal/api/admin_api.go`, new `admin_api_errors.go`, new `admin_api_test.go`, `admin_api_catalog.go` and `admin_api_people.go` (empty stubs only, then handed to WP3 and WP4), `hub/internal/api/testdata/admin/session-*.json`, `admin.go` (`mountAdmin` only), `api.go` (Deps field + font route only), `hub/internal/config/config.go` (`AdminSPA` only), `admin_dist/.gitkeep`, `home_assets/atkinson-hyperlegible-700.woff2`, new `hub/cmd/hub/footprint_test.go`, root `.gitignore` | WP1 |
| **WP3 Admin catalog API (Go)** | Channels, groups, templates, sounds, feeds, take-over endpoints (2.5-2.9), with goldens. Calls the existing helpers where they live (`adminNodes`, `adminCompact`, `adminUses`, `adminSoundType`, `adminSoundNames`, `lc`). | `hub/internal/api/admin_api_catalog.go` (may split into `admin_api_catalog_*.go`), new `admin_api_catalog_test.go`, `hub/internal/api/testdata/admin/catalog-*.json` | WP1, WP2 |
| **WP4 Admin people API (Go)** | Pair (+QR path), people, keys, send, messages, settings (2.3, 2.4, 2.10, 2.11), with goldens. Adds `adminQR(text) (size int, path string, err error)` (same `rsc.io/qr` encoding as `qrSVG`, which stays until WP11). Adds `Store.CreateAPIKeyID(name) (id int64, key string, err error)`, with `CreateAPIKey` kept as a wrapper so `cmd/hub` and existing tests do not change. Calls `adminPersons` and `adminSettingsList` where they live. | `hub/internal/api/admin_api_people.go` (may split into `admin_api_people_*.go`), new `admin_api_people_test.go`, `hub/internal/api/testdata/admin/people-*.json`, `hub/internal/store/apikeys.go` (the additive method) | WP2 |
| **WP5 SPA foundation** | Everything in the list below this table. **Installs every dependency and devDependency any later WP needs**: `nuxt` and `reka-ui` (the only runtime dependencies), plus `vitest`, `@nuxt/test-utils`, `@vue/test-utils`, `happy-dom`, `vue-tsc`, `typescript` 5 and `@playwright/test`. So no parallel WP touches `package.json` or the lockfile. | `hub/admin-ui/{package.json,pnpm-lock.yaml,pnpm-workspace.yaml,nuxt.config.ts,tsconfig.json,vitest.config.ts,playwright.config.ts}`, `hub/admin-ui/scripts/**`, `hub/admin-ui/app/{app.vue,error.vue,assets,api,composables,middleware,components,utils}/**`, `hub/admin-ui/app/pages/{login,index}.vue`, `hub/admin-ui/app/template/template.test.ts` (placeholder, handed to WP8), `hub/admin-ui/test/foundation-*.test.ts`, `hub/admin-ui/test/contract/foundation.ts`, this file (1.2 devProxy note only) | contract only (can start with WP2) |
| **WP6 SPA pages: people side** | `pair.vue`, `people.vue`, `keys.vue`, `send.vue`, `messages/[id].vue`, `settings.vue` + tests + contract types | those pages, `hub/admin-ui/test/people-*.test.ts`, `hub/admin-ui/test/contract/people.ts` | WP5 (runs against WP4) |
| **WP7 SPA pages: catalog side** | `channels/*`, `groups/*`, `sounds.vue`, `feeds/*` + tests + contract types | those pages, `hub/admin-ui/test/catalog-*.test.ts`, `hub/admin-ui/test/contract/catalog.ts` | WP5 (runs against WP3) |
| **WP8 Renderer + template pages** | Bring the renderer into `app/template/` (5) under MIT: LICENSE, SPDX headers, the `.ts` imports, structured icons (no `v-html`), `Object.hasOwn`, the injected `tplImages`, and the real `template.test.ts` (replacing the placeholder). Then the `templates/*` pages with the check-gated live preview and the `sessionStorage` draft, with tests and contract types. | `hub/admin-ui/app/template/**`, `hub/admin-ui/app/pages/templates/**`, `hub/admin-ui/test/template-*.test.ts`, `hub/admin-ui/test/contract/templates.ts`, `CONTRIBUTING.md` ("Licensing of contributions" only) | WP5 (runs against WP3) |
| **WP9 Provider** | RoundTripper client (4), tests for header, no-redirect and timeout. New CI workflow with `setup-terraform` (pinned by SHA) running `gofmt`, `go vet` and `go test`. README: marking follows diffs; no `-replace` advice. | `terraform-provider-hansho/internal/provider/{provider.go,fakehub_test.go,provider_test.go}`, `terraform-provider-hansho/README.md`, new `.github/workflows/terraform-provider.yml` | none (can run with WP1) |
| **WP10 Build, CI, e2e, docs** | Dockerfile node stage, `.dockerignore`. A `hub.yml` job `admin` (steps below the table). `renovate.json` rule for `hub/admin-ui/**`, own group "Hub admin UI" with pinned ranges, placed **after** the `hub/**` rule (the later rule's `groupName` wins). README "Admin UI" (preview behind `HUB_ADMIN_SPA`) and "Develop" sections. CONTRIBUTING commands. | `hub/Dockerfile`, `hub/.dockerignore`, `.github/workflows/hub.yml`, `renovate.json`, `hub/admin-ui/e2e/**`, `hub/README.md` (Admin UI + Develop sections), `CONTRIBUTING.md` ("Layout and checks" only) | WP3, WP4, WP6, WP7, WP8 |
| **WP11 Switch-over (Go)** | The SPA becomes the only admin. Everything in the list below this table. | `hub/internal/api/admin.go`, new `hub/internal/api/admin_helpers.go`, `hub/internal/api/admin_api_test.go` (receives `checkAdminHeaders` and `captureLog`), `hub/internal/config/config.go` (`AdminSPA` removal), deletes `hub/internal/api/admin_ui/`, `admin_{channels,groups,templates,sounds,feeds,pair,people,keys,send,settings,template_ai,template_starters}.go`, `admin_test.go`, `admin_catalog_test.go`, `admin_templates_test.go`; one-line edits in `hub/admin-ui/scripts/dev-hub.sh` and `hub/admin-ui/e2e/admin.spec.ts` (drop `HUB_ADMIN_SPA`); `hub/README.md` (Admin UI section) | WP10 |
| **WP12 [private] repo** | Everything in the list below this table. | [private] `app/scripts/sync-template-fixtures.sh`, `web/package.json` (test script only), `web/app/template/**`, `web/app/utils/{template,symbols,templateExamples,aiPrompt}.ts` (deleted), `web/app/components/template/**` and `web/app/components/MarkIcon.vue` (deleted), the web pages and components that import them (imports only), `web/app/utils/template.test.ts`, `docs/adr/0005-*.md`, `docs/adr/0006-*.md`, `GLOSSARY.md` | WP8 merged |

**WP2 contents**
- In `admin_api.go`: the API route kinds, the wrapper, JSON errors, the login, logout and session endpoints with the sign-in order of 2.2, and the CSRF header.
- Also there: the method-dispatching catch-all and the explicit `/admin/api`.
- Shell serving from `Deps.AdminUI` with the negotiation of 1.3, the 503 when the UI is not built, and the CSP.
- `mountAdmin` registers `adminAPIRoutes()` whenever `HUB_ADMIN` is on. With the **temporary** `HUB_ADMIN_SPA=true` (`Cfg.AdminSPA`, documented as a preview switch) it registers the shell instead of the HTML pages; otherwise the HTML admin stays exactly as today.
- `adminAPIRoutes()` calls `s.adminCatalogRoutes()` and `s.adminPeopleRoutes()`.

**WP5 contents**
- Scaffold and config.
- The scripts: `externalize.mjs`, `compress.mjs`, `size-check.mjs`, `to-hub.sh` and `dev-hub.sh`.
- `main.css` (written, 1.2), `app.vue`, `error.vue` and `api/contract.ts` (all of section 2).
- `useApi` (with the 401 draft hook), `useSession`, `useToasts`, the auth middleware, `utils/next.ts`, `login.vue` and `index.vue`.
- All shared components: `AppNav`, `FormField`, `ConfirmDialog`, `ManagedBadge`, `CopyButton`, `ApiCall`, `AudiencePicker`, `ActionRows`, `QrCode`, and `LevelSelect` (a native `<select>`).
- `utils/format.ts`, the vitest setup and their tests.
- A placeholder `app/template/template.test.ts` with one passing test, so the `test` script is green under Node 24 before WP8.
- The devProxy check of 1.2, recorded in this file.

**The WP10 `admin` job**
1. setup-node and setup-go.
2. `pnpm install --frozen-lockfile`.
3. `pnpm test`, `pnpm typecheck` and `pnpm generate`.
4. `pnpm size`: B1-B4, `CGO_ENABLED=0`, the renderer-not-in-entry check.
5. The greps over `hub/admin-ui/app`: `v-html` with no exception; `from '~` and extensionless relative imports in `app/template/`; the banned reka primitives `ScrollArea*`, `Select*`, `Combobox*` and the bare `Viewport` (each renders a `<style>` element in reka-ui 2.11); `@keyframes` in `assets/`.
6. `to-hub.sh`, then `go test -run TestAdminBuiltUI ./internal/api`.
7. The Playwright e2e.

**WP11 contents**
- `mountAdmin` always registers the shell. `HUB_ADMIN_SPA` and `Cfg.AdminSPA` go.
- The HTML admin goes: `admin_ui/`, every page handler, the old field mappers, `qrSVG`, `adminLines`, `adminIndent`, `adminCall`, `adminChannelPutBody` and every page-view struct.
- The survivors move into `admin_helpers.go`, unchanged: `adminPersons`, `adminSettingsList`, `adminSoundType`, `adminSoundNames`, `adminNodes`, `adminCompact`, `adminUses` (and the group variant) and `lc`.
- `admin.go` keeps only the session, cookie, limiter and password code that `admin_api.go` uses.
- The three old test files are deleted. Each old test is already covered (table below).
- README: the 6.3 changes, and the "works without JavaScript" claim removed.

**WP12 contents**
- The sync script copies the renderer (5) with its LICENSE.
- Web imports switch to `~/template`, and the old copies are deleted.
- The web `test` script with the `HANSHO_PUBLIC` default.
- ADR 0005 (feed overrides) and ADR 0006 ("Terraform provenance is an advisory mark; the admin defers to it; marking follows Terraform diffs").
- Glossary entries **Managed object** and **Admin override**.

**Where each old admin test lives after WP11**

| Old test | Covered by |
|---|---|
| `TestAdminOffByDefault` | `admin_api_test.go` (1) |
| `TestAdminSignInAndOut` | `admin_api_test.go` (5-8) |
| `TestAdminLoginChecksOrigin` | `admin_api_test.go` (10) |
| `TestAdminLoginRateLimit` | `admin_api_test.go` (14-18, 47) |
| `TestAdminSessionChecks` | `admin_api_test.go` (11-13) |
| `TestAdminRoutesNeedSignIn`, `TestAdminNewPagesLoad` | `admin_api_test.go` (19); e2e step 2 |
| `TestAdminPostsNeedCSRFToken`, `TestAdminUploadChecksOriginAndToken` | `admin_api_test.go` (20, 21) |
| `TestAdminPair`, `TestAdminPeople`, `TestAdminKeys` | `admin_api_people_test.go` (24-28) |
| `TestAdminSend`, `TestAdminSettings` | `admin_api_people_test.go` (34, 35) |
| `TestAdminChannels`, `TestAdminGroups` | `admin_api_catalog_test.go` (29, 30) |
| `TestAdminTemplates`, `TestAdminSounds`, `TestAdminFeeds` | `admin_api_catalog_test.go` (31-33, 44) |
| `TestAdminStartersAreValid`, `TestAdminAIPromptCoversTheValidator` | `app/template/template.test.ts` (5) |

**Order**
1. WP1 and WP9 run in parallel.
2. Then WP2, with WP5 starting at the same time against the contract.
3. Then WP3 and WP4 in parallel, with WP6, WP7 and WP8 once WP5 lands.
4. Then WP10.
5. Then WP11.
6. WP12 once WP8 has merged, in parallel with WP10 and WP11.

**Release rule**
- `main` is releasable after every WP, and there is no integration branch.
- Until WP11 the HTML admin is the default. The SPA is reachable only with `HUB_ADMIN_SPA=true`, which the README calls a preview.
- `/admin/api/*` is live from WP2 on, behind the same session, origin and CSRF checks as the HTML admin.

## 8. Risks and out of scope

**Risks**
- **CSP with real components.** One reka Dialog was measured under the strict CSP.
  - reka-ui 2.11 renders a `<style>` element in `ScrollAreaViewport`, `SelectViewport`, `ComboboxViewport` and the bare exported `Viewport` (found by grep). `style-src 'self'` blocks it. These are banned by name in CI, and the admin uses native `<select>` and native overflow.
  - The other primitives used (AlertDialog, Tabs, RadioGroup, Toast, Tooltip) render no `<style>` element. They set style through the CSSOM, which CSP does not block. They stay unverified in a browser until the e2e opens each one (6.4).
  - Mitigations: the e2e fails on any violation, and `externalize.mjs` fails the build on inline style or script.
  - If a primitive needs inline style, replace that primitive. Do not loosen the CSP.
- **A Nuxt upgrade changes the bootstrap**, for example a second inline script or the importmap returning. `externalize.mjs` handles up to two scripts and fails outside 1-2, and Renovate PRs then fail CI. If Nuxt ever needs an inline script that cannot be moved, the fallback is hashes in the CSP. That is an owner decision, because the owner asked for no inline script.
- **A dependency upgrade breaks the budget.** Nuxt, Vue or reka-ui growth shows up as a failing `pnpm size` on the Renovate PR. The answer is to trim the app or decline the upgrade, not to raise the number silently: a raise is an owner decision (1.6).
- **Publishing private source.** The template renderer, `symbols.ts` (ISC Lucide icons, notice kept), the examples and the AI prompt become public in Recodive/hansho, under MIT (5). There are no secrets in them. The owner confirms the publication and the licence when merging WP8.
- **Password managers.** A fetch-based login inside a real `<form>` triggers the save prompt in Chrome and Firefox. Safari may not offer it. This is accepted, and documented.
- **Safari and `pnpm dev`.** The `Secure` cookie on `http://localhost` is dropped. Develop in Chrome or Firefox.
- **Unmarked Terraform objects** until Terraform's next diff (4). Mitigated by the general note and the README workaround. Accepted as a documented limit.
- **Overrides hide the publisher's intent.** A publisher that narrows its feed's audience is overruled by an admin audience. This is by design, and shown on the feed page.
- **Reproducibility.** `index.html` embeds `prerenderedAt`, so builds are not bit-identical. That is acceptable, because the JS and CSS and the moved bootstrap are deterministic with the fixed `buildId`. Brotli and gzip output from `node:zlib` is deterministic for the same input, and `compress.mjs` writes no gzip timestamp or name.
- **Two CI toolchains for the hub.** Node is needed only for the `admin` job and the image build. `go build`, `go test` and the SDK integration build stay Node-free.
- **Two admins for a while.** Between WP2 and WP11 the HTML admin and the JSON API share the session cookie and the store. The HTML admin writes with `By{}`, so it can clear a Terraform mark, exactly as any write without the header does today. WP11 ends this.

**Out of scope**
- Admin i18n.
- Theme toggle (the admin follows `prefers-color-scheme`, as today).
- Deleting feeds from the admin.
- Exposing `managed_by` or overrides in the sender API or openapi, and with it re-marking unchanged objects.
- Optimistic concurrency for channels, groups, sounds and feed overrides.
- Cache headers other than `no-store` (assets are pre-compressed, 1.6, but not cached).
- Revoking a session on sign-out (stateless, 2.2).
- Playing sounds in the admin.
- A separate admin listener (`HUB_ADMIN_ADDR` stays refused).
- A runtime setting that serves the admin UI from disk.
- SSR.
- Sharing anything with the website beyond the renderer folder. `main.css` is written for the admin from the web's tokens and may diverge, because only the renderer must match.

## Appendix: Critique dispositions

The 33 review points, in review order. "Applied in part" means the defect was real and is fixed, but part of the proposed fix was rejected for the reason given. Tally: 27 applied, 6 applied in part, 0 rejected outright. Partials count as applied, so 33 applied and 0 rejected.

| # | Severity | Point | Disposition | Why |
|---|---|---|---|---|
| 1 | high | Template PUTs, provider no-op PUTs, take-over wording | applied in part | The dialog and README are reworded ("the next apply that finds a difference"). The header-plus-higher-version rule is stated, and `-replace` is dropped. Rejected: making the provider PUT when the hub reports an object unmarked, because that needs the mark in the sender GET, an openapi change. |
| 2 | high | Extensionless imports break `node --test` | applied | Explicit `.ts` imports, `allowImportingTsExtensions`, CI grep (5). Verified: the web's `aiPrompt.ts` and `template.test.ts` already import `./template.ts`. |
| 3 | high | `v-html` ban versus `TplNode` | applied | Option (b): structured icon elements. The table also has circle, rect, line, polyline and polygon, so a tag and attribute whitelist replaces `<path :d>` alone (5). |
| 4 | high | Big-bang WP2 leaves no tests and no UI | applied | Strangler: the API and SPA land beside the HTML admin behind `HUB_ADMIN_SPA`. WP11 switches over and deletes, with a per-test mapping. No integration branch (7). A mount-time switch was chosen over a temporary path, because `baseURL` is compiled into the bundle. |
| 5 | high | AGPL renderer copied into the private site | applied | The folder is MIT, with LICENSE, SPDX headers and a CONTRIBUTING sentence. It stays in place rather than moving to `sdk/`, so the admin needs no extra sync (5). |
| 6 | medium | `ListFeedsForUser` has its own audience COALESCE | applied | Verified at `store/feeds.go:129`. Merged with 18. |
| 7 | medium | Template delete ignores feed references | applied | The admin in-use rule includes published and override feed references, and `used_by` gains `kind: "feed"`. The sender rule stays channel-only to keep openapi unchanged. A feed whose template was deleted anyway behaves as today (2.7, 3.1). |
| 8 | medium | SPA fallback answers HTML for missing assets | applied | Extension or `_nuxt` paths are 404; only extensionless paths fall back (1.3, behaviours 3 and 45). |
| 9 | medium | Open redirect through `next` | applied | `safeNext` and its vitest (2.2, 6.4). |
| 10 | medium | Copied `main.css` points at `/fonts/` | applied | Verified: the web CSS declares 7 `/fonts/` faces. `main.css` is now written for the admin, with `/_hub/` faces only, and the CSS `url()` check is in `externalize.mjs` (1.2). |
| 11 | medium | pnpm setup diverges from web; overrides dropped | applied | Verified: the web Dockerfile uses `npm install -g pnpm@12.21.0`, and `security.yml` runs OSV over every lockfile. The web's install line and full `pnpm-workspace.yaml` are used (1.1, 1.4). |
| 12 | medium | `test` script before WP8; vitest picks up the node:test file | applied in part | `test.include` is set and WP5 ships a placeholder test. Not reproduced: `node --test` on an empty glob exits 0 on Node 26.13. The placeholder stays for Node 24. Rejected: `TEMPLATE_FIXTURES`. The real variable is `HANSHO_PUBLIC`, and web has no `fixtures/` folder. |
| 13 | medium | Hand-written contract drifts from Go | applied | Golden response files written by the Go tests, typed with `satisfies` in `test/contract/` (6.4). |
| 14 | medium | Managed check and write are two steps | applied | The guard is part of the store write and delete; take-over is one UPDATE (3.1). Merged with 20. |
| 15 | low | Dev flow: CSP in dev, devProxy, Go walking `node_modules` | applied in part | (1) `dev-hub.sh --built` serves a real build with the real CSP. The proposed `HUB_ADMIN_UI_DIR` is rejected, so the shipped binary never reads the UI from disk. (2) The devProxy is marked unmeasured, with a check in WP5. (3) Rejected: the nuxt 4.6.4 and reka-ui 2.11 trees contain no `.go` files (checked). |
| 16 | low | Lost editor work on 401; favicon parity | applied | A `sessionStorage` draft for the template editor only, and the old layout's three icon links (2.2, 1.2). Verified: the old layout links `/favicon.ico`. |
| 17 | low | Renovate rule order; node image pinning | applied | The new rule goes after `hub/**`. The node image stays unpinned on purpose, like `golang:1.27` (1.4, 7). |
| 18 | high | Audience enforcement misses the device feed list | applied | `feedEffectiveAudienceSQL` is shared by `feedCols`, `ListFeeds` and `ListFeedsForUser`. A store grep test, and behaviour 40 covers the list, the detail and the reload (3.1, 6.2). |
| 19 | high | Client filename stored as `Sound.Filename` | applied | Verified: `catalog.go:411` stores `id + ext`, and `messages.go` sends it on through `SoundFilename`. The client name is used only for the extension fallback. First `file` part only, `RemoveAll`, and a test (2.9, 32). |
| 20 | high | Managed check-then-act race | applied in part | The store guard is applied, with `ErrManaged`. The proposed racing concurrency test is replaced by a deterministic store test on a row marked between the read and the write (37), which is not flaky. |
| 21 | high | `v-html` in `TplNode`; `symbolIcon` without `hasOwn` | applied | Verified at `TplNode.vue:105,131` and `symbols.ts:357`. No `v-html`, `Object.hasOwn`, and tests with `__proto__`, `constructor` and `<svg onload=x>` (5). |
| 22 | high | Unvalidated preview; `images` prop can be dropped | applied | The preview is gated on `check()`, `tplImages` is provided and injected with default `false`, a vitest covers an image URL, and the e2e asserts zero cross-origin requests (5, 6.4). |
| 23 | medium | Web `@font-face` URLs 404 in the hub | applied | Same as 10. |
| 24 | medium | `next` not validated | applied | Same as 9. |
| 25 | medium | Dotfiles, missing chunks and `/admin/api` fall to the shell | applied in part | Applied: an explicit extension list, a dotfile 404, a missing-asset 404, and an explicit `/admin/api` route (the mux answers a 307 without admin headers, measured). Rejected: dropping `all:`, because `//go:embed admin_dist` with only `.gitkeep` fails to compile (measured). The tracked `.DS_Store` is in the private repo; here `.gitignore` already ignores it. |
| 26 | medium | Wrong method reaches the catch-all; the 405 can never happen | applied | Measured with Go 1.27's mux. The catch-all dispatches on the method, write methods get the full write checks, and there is no 405 under `/admin/api` (2.1, 2.2, 19, 20). |
| 27 | medium | Sign-in check order unspecified | applied | The exact order, with the lockout before the body, a 4 KiB limit, and what counts as a failure. Behaviour 47 (2.2). |
| 28 | medium | Overrides can dangle | applied | Same as 7. |
| 29 | medium | Override does not move `updated_at` | applied | Verified that both apps re-fetch unconditionally (`FeedService.swift` and `FeedService.kt` `refresh`). No bump; behaviour 39 pins it (3.1). |
| 30 | medium | Provenance gap with the provider | applied in part | The wording is applied, and template marking needs a higher version. Rejected: an idempotent PUT on every Create and Update, because Terraform calls Update only on a diff, so an unchanged object would still not be re-marked. `-replace` is not offered either: it fails with 409 `in_use` (4). |
| 31 | medium | CSP only checked by one e2e flow | applied | `inlineStyles: false`. The ban covers every reka primitive found to render `<style>` (Select, Combobox and the bare `Viewport` as well as ScrollArea). More HTML checks, and an e2e that visits every page and every overlay kind (1.2, 8, 6.4). |
| 32 | low | Externalized script name and prefix inconsistent | applied | One name, `boot.<sha256-8>.js`, a prefix taken from the entry `src`, only `index.html` ships, and the order is asserted (1.2, 4). |
| 33 | low | CRLF rule, stateless logout, upload body test | applied | The CRLF rule moves to a vitest, sign-out is documented as stateless, and the failing-reader upload test is added (2.2, 6.1, 6.3). |
