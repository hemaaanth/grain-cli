# grain

A lightweight, single-binary CLI for the [Grain API](https://developers.grain.com/),
designed for AI agents ([why](https://justin.poehnelt.com/posts/rewrite-your-cli-for-ai-agents/)).
Go stdlib only, no dependencies.

## Install
```bash
go build -o grain .          # or: make build
sudo mv grain /usr/local/bin # optional
```

## Auth
```bash
export GRAIN_TOKEN=...        # Personal or Workspace access token
# from https://grain.com/app/settings/integrations?tab=api
```
Overridable env: `GRAIN_BASE_URL`, `GRAIN_API_VERSION` (default `2025-10-31`).

## Use
```bash
grain help                 # command list + global flags
grain help recordings list # one command's details
grain schema               # full catalog as JSON (for agents)

grain recordings list --page-all --fields id,title
grain recordings transcript REC_ID --format srt
grain recordings tag-add REC_ID --tag "hot lead" --dry-run
```

## Global flags
| Flag | Purpose |
|------|---------|
| `--json <literal\|@file\|->` | Raw JSON request body; merges under typed flags. |
| `--fields <a,b,c.d>` | Keep only these dotted paths (recurses into arrays). |
| `--page-all` | Follow the cursor; stream all items as NDJSON. |
| `--dry-run` | Print the request (token redacted); make no call. |
| `--raw` | Compact JSON output. |
| `--out <file>` | Write binary output (e.g. `recordings download`) to a file. |
| `--timeout <secs>` | HTTP timeout (default 60). |
| `--token <t>` | Override `GRAIN_TOKEN`. |

## How it maps to the agent-CLI guide
- **Machine-readable** — JSON out, JSON errors on stderr, distinct exit codes (0/1/2/3).
- **Raw-payload input** — `--json` takes full API bodies; typed flags are optional sugar.
- **Introspection** — `grain schema` returns the whole command catalog as JSON.
- **Context protection** — `--fields` masks responses; `--page-all` streams NDJSON.
- **Input hardening** — path args reject traversal, control chars, `%`-encoding, slashes.
- **Dry-run** — `--dry-run` validates any mutation locally before it runs.
- **Rate limits** — honors `429`/`Retry-After` with automatic backoff + retry.

See [SKILL.md](./SKILL.md) for the agent-facing guide.

## Test
```bash
make test   # go vet + go test
```
