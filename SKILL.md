---
name: grain
description: Drive the Grain API from the terminal. Use for listing recordings, fetching transcripts, managing tags/sharing, and webhooks. Prefer this over ad-hoc curl.
---

# grain — Grain API CLI (agent guide)

`grain` wraps the Grain public API. Output is JSON on stdout; errors are JSON on
stderr with a non-zero exit code. Auth comes from the `GRAIN_TOKEN` env var.

## Invariants (follow these)

- **Discover before guessing.** Run `grain schema` for the full command catalog
  as JSON (paths, args, flags, pagination). Run `grain help <command>` for one.
- **Always `--dry-run` a mutation first.** For any PUT/POST/PATCH/DELETE, run it
  once with `--dry-run` to see the exact request (token redacted), then re-run
  without it. Prevents wrong-parameter data loss.
- **Add `--fields` to every list/get.** Keep responses small:
  `--fields id,title,speakers.name`. Dotted paths recurse into arrays.
- **Use `--page-all` for full lists.** It follows the cursor and streams one
  object per line (NDJSON) instead of loading one giant array.
- **`--json` is the escape hatch.** Typed flags (`--title`, `--tag`, `--url`…)
  are conveniences that map to body fields. For any field they don't cover, pass
  the raw body: `--json '{"field":"value"}'`, `--json @body.json`, or `--json -`
  (stdin). Typed flags override matching keys in `--json`.

## Exit codes
`0` ok · `1` usage/local error · `2` API 4xx · `3` API 5xx or network.

## Examples
```bash
export GRAIN_TOKEN=grain_pat_...

grain recordings list --page-all --fields id,title,url        # all recordings, trimmed
grain recordings get REC_ID --fields id,title
grain recordings transcript REC_ID --format vtt > out.vtt     # json|txt|vtt|srt
grain recordings tag-add REC_ID --tag "hot lead" --dry-run    # preview, then drop --dry-run
grain hooks create --url https://x/y --action recording_added --dry-run
grain users list --page-all --fields id,name,email
```
