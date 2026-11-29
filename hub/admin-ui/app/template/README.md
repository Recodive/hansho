# Shared template renderer

Owned here, MIT (see `LICENSE`), not under the hub's AGPL. The private website copies this folder with its `sync-template-fixtures.sh`; do not edit the copy there.

- Explicit `.ts` relative imports, no `~` alias, no auto-imports: both apps import the folder untouched.
- No `v-html`. Icons are structured elements (`symbols.ts`), drawn only for whitelisted tags and attributes.
- Images are drawn only where a page provides `tplImages: true` (`TplPhone`'s `images` prop). The admin never does.
- `template.test.ts` reads the hub's fixtures: `node --test app/template/*.test.ts`.
