# 🐙 OctoConv Document Worker

Convert spreadsheets, slides and text documents with LibreOffice. Export any of
six Office formats to PDF or switch between Office and OpenDocument formats.

<p align="center">
  <picture>
    <source media="(max-width: 600px)" srcset="assets/readme/hero-mobile.svg">
    <img src="assets/readme/hero.svg" width="100%"
         alt="Spreadsheet cells travel from an XLSX workbook to a PDF page.">
  </picture>
</p>

[Quick start](#quick-start) · [Formats](#formats) · [Worker setup](docs/worker.md) · [Conversion manifest](schema/manifest-document-convert.json)

## Formats

| Source | PDF export | Editable conversion |
|---|---|---|
| DOCX or ODT | PDF | DOCX ↔ ODT |
| XLSX or ODS | PDF | XLSX ↔ ODS |
| PPTX or ODP | PDF | PPTX ↔ ODP |

The [conversion manifest](schema/manifest-document-convert.json) contains
12 ordered pairs. This conversion role rejects a nonempty `parameters`
object, including `pdf_profile`.

## PDF tools

Use the separate [PDF manifest](schema/manifest-document-pdf.json) and the
`document-pdf` profile with `operation=pdf`. qpdf runs inside the document
sandbox. Page numbers start at 1.

| Action | Files | Result | Options |
|---|---|---|---|
| `merge` | 2–32 PDFs | PDF in upload order | None |
| `extract` | 1 PDF | One PDF | Required `pages` such as `1,3-5` |
| `split` | 1 PDF | ZIP of individual PDFs | Optional `pages`, up to 200 outputs |
| `rotate` | 1 PDF | PDF | Clockwise `angle` of 90, 180 or 270 and optional `pages` |

Use ascending, nonoverlapping ranges. Each request is limited to 5,000
source pages and 100 MiB of combined inputs, subject to lower Core limits.
Page assembly copies the selected pages. Document-level bookmarks and
interactive forms may be lost. Rewriting a PDF invalidates digital signatures.
Keep the originals.

## Quick start

Verify the manifest, session messages and completion reports for all
12 conversions with Go 1.27.3 or later. These tests use a local HTTPS
server and a test converter. They require no Core installation.

```bash
go test ./internal/convert -run '^TestPairsMatchTheManifestAndFilters$' -v
go test ./cmd/document-worker -v \
  -run '^Test(ProtocolV2SessionAndReports|TwelvePairsPostAnAcceptedComplete)$'
```

## Run with Landlock

Each LibreOffice and Poppler process starts inside its own Landlock
ruleset. The worker checks both engines and verifies denial of access to
an unrelated file before connecting to Core. Use Linux with Landlock
ABI 3 or newer and a private, writable `/tmp` per container.

Run the startup check from the worker checkout without credentials.

```bash
docker build -t octoconv-document .
docker run --rm --network none --read-only --cap-drop ALL \
  --security-opt no-new-privileges:true --tmpfs /tmp --tmpfs /var/tmp \
  octoconv-document --check-sandbox
```

With a [Standalone](https://github.com/tileforge/octoconv/tree/main/deploy/standalone)
version that includes the `document` profile, add it to `COMPOSE_PROFILES`
in `deploy/standalone/.env`. Run `docker compose up -d --build` from that
directory. This enables Office conversions over Worker Protocol v2.

The [render manifest](schema/manifest-document-render.json) describes six
Office-to-PNG pairs. Use a checkout that includes the
[Standalone preview profiles](https://github.com/tileforge/octoconv/blob/e73325bf99b91a1299435069bf6a5ced7a6eb4cb/deploy/standalone/README.md#enable-png-previews)
from [Core #164](https://github.com/tileforge/octoconv/pull/164).
Enable `document-render` separately from `document` and submit `operation=render` with
`target=png`. Omit conversion options. See [worker setup](docs/worker.md)
for the separate identities.

## Optional resource metrics

Set `OCTOCONV_WORKER_METRICS=1` inside a dedicated container with a private
cgroup v2 namespace to report CPU usage, memory and process uptime to Core.
100% CPU represents one logical CPU. Set `OCTOCONV_WORKER_VERSION` to an
optional build identifier. Unsupported counters are omitted. By default
the worker sends the original protocol v2 heartbeat.

## Development

From the repository root with [mise](https://mise.jdx.dev/), run

```sh
mise install
mise run build
mise run lint
mise run test
```

The worker binary goes into `bin/`. The tasks use Go's existing build,
vet and test commands.

Without mise, use Go 1.27.3 or later.

```bash
go build ./...
go vet ./...
go test ./...
```
