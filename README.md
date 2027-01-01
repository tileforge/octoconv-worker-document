# 🐙 OctoConv Document Worker

Export spreadsheets, slides and text documents to PDF with LibreOffice.
You can also convert editable files, fill Word templates and work with PDF pages.

<p align="center">
  <picture>
    <source media="(max-width: 600px)" srcset="assets/readme/hero-mobile.svg">
    <img src="assets/readme/hero.svg" width="100%"
         alt="Spreadsheet cells travel from an XLSX workbook to a PDF page.">
  </picture>
</p>

[Quick start](#quick-start) · [Formats](#formats) · [PDF tools](#pdf-tools) · [Compression](#pdf-optimization) · [Templates](#word-templates) ·
[Worker setup](docs/worker.md) · [Manifest](schema/manifest-document-convert.json)

## Quick start

**Run the worker** on a Linux host or VM with Landlock ABI 3 or newer.
From the root of a fresh [OctoConv Standalone](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md) checkout, run

```sh
./octoconv install --profiles document
```

**Existing installation.** Changing profiles can restart Core. During a
maintenance window, stop new submissions, [pause active roles](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md#pause-for-maintenance)
and wait for running jobs to finish. Add `document` to `COMPOSE_PROFILES`
in `deploy/standalone/.env`, keeping the profiles already enabled.
From `deploy/standalone`, run `(unset COMPOSE_PROFILES && docker compose up -d --build)`
so the shell does not override the saved list. Check worker sessions
and resume only the roles you paused.

**Export a workbook to PDF.** Run this example from the Core checkout root.
Use Bash, curl 7.76+ and a [client key](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md#client-access).

```bash
# Use a trusted host. Before entering a key, check that Core owns the
# loopback port with docker compose ps core in deploy/standalone.
# Set API_PORT to the published port if it differs from 8090.
API="http://127.0.0.1:${API_PORT:-8090}"
read -rs -p 'OctoConv API key ' OCTOCONV_API_KEY
printf 'Authorization: ApiKey %s\n' "$OCTOCONV_API_KEY" |
  curl -q --noproxy 127.0.0.1 -sS --fail-with-body "$API/v1/jobs" -H @- \
  -F operation=convert -F target=pdf \
  -F file=@internal/e2e/testdata/sample.xlsx
```

Enter the `job_id` from the response to [check the job](https://github.com/tileforge/octoconv/blob/main/docs/API.md).

```bash
read -r -p 'Job ID ' JOB_ID
printf 'Authorization: ApiKey %s\n' "$OCTOCONV_API_KEY" |
  curl -q --noproxy 127.0.0.1 -sS --fail-with-body "$API/v1/jobs/$JOB_ID" -H @-
```

Repeat the status request while the job is `queued` or `active`. If it
fails, check `error_code`. When it is `done`, open `download_url` with the
[installation CA](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md#client-access).
Keep the signed link private and send the API key only to Core.

**Expected result** — A PDF showing the workbook's `name` and `value` columns.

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
sandbox. Page numbers start at 1. Set `opts.action` to the action below.
Choose `target=zip` for `split` and `target=pdf` for the other actions.
See [multipart examples](https://github.com/tileforge/octoconv/blob/main/docs/API.md#pdf-tools) for file order and option syntax.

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

## PDF optimization

Enable the separate `document-optimize` profile with the
[optimization manifest](schema/manifest-document-optimize.json).
Submit one PDF with `operation=optimize` and `target=pdf`. The default
`mode=lossless` compresses PDF streams and structure. Explicit `mode=lossy`
also allows qpdf to recompress eligible embedded images as JPEG.
Neither mode accepts a quality setting.

The worker rejects signed and encrypted documents. It checks both PDFs
and compares page counts. If the valid rewrite saves no bytes, you get
the original file unchanged. The same 100 MiB and 5,000-page limits apply.

## Word templates

Use the optional [document-template manifest](schema/manifest-document-template.json)
with the `document-template` profile and `operation=template`.
Set `target=docx` or `target=pdf`. Supply a DOCX, a JSON object, then any PNG or
JPEG attachments in repeated `file` parts. Core sends the image basenames in
`extensions.template.images`. The worker uses them only as lookup keys.

Send up to 12 images with unique basenames. The [API](https://github.com/tileforge/octoconv/blob/main/docs/API.md#word-templates)
accepts up to 2 MiB of JSON, 8 MiB per image and 50 MiB in total, subject
to lower server limits.

| Template text | Result |
|---|---|
| `{{ customer.name }}` | A scalar from a nested JSON object |
| `{{ date \| date }}` | ISO date or RFC 3339 timestamp as DD.MM.YYYY |
| `{{ amount \| number:2 }}` | Number rounded to 2 decimal places (0–6 allowed) |
| `{{ total \| currency:EUR }}` | Amount with two decimals and a three-letter currency code |
| `{{ image part.photo 180 }}` | The attached image named by `part.photo`, 180 pixels wide |
| `{{ qr number 96 }}` | A QR code for the string in `number` |

Add `:en` to a formatter for English presentation. Supply totals and taxes
as numeric data. The template language does not evaluate formulas or scripts.
Put each image or QR tag in its own paragraph. Widths are optional, from 32 to
600 pixels. The aspect ratio is preserved.

Start the first cell of a data row with `{{#each items}}` and end the last
cell with `{{/each}}`. Each object in the array generates one row. Use its
field names directly or `{{ root.number }}` for a document field. An empty
list removes the data row. Nested loops are unsupported.

Use `{{#if delivery}}`, optionally `{{else}}`, and `{{/if}}` in separate
paragraphs at the same level. The condition must be a boolean. Placeholders
can span Word runs within a paragraph, including in headers and footers.

For PDF the filled DOCX is passed to the same isolated LibreOffice exporter.
Missing keys, invalid values, external relationships, macros, unsupported
fields and unsafe packages fail the job. No template data is fetched from
a filesystem path or URL supplied in the JSON. Use a macro-free DOCX with
standard WordprocessingML namespaces. Keep the template under 32 MiB
uncompressed including at most 6 MiB of XML. Each loop is limited to 1,000
rows and generated text plus copied row markup to 4 MiB per document.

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

[Standalone](https://github.com/tileforge/octoconv/tree/main/deploy/standalone) provisions a worker identity
and manifest for each role using Worker Protocol v2.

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

Verify the manifest, session messages and completion reports for all
12 conversions with Go 1.27.3 or later. These tests use a local HTTPS
server and a test converter. They require no Core installation.

```bash
go test ./internal/convert -run '^TestPairsMatchTheManifestAndFilters$' -v
go test ./cmd/document-worker -v \
  -run '^Test(ProtocolV2SessionAndReports|TwelvePairsPostAnAcceptedComplete)$'
```

## License

This repository does not specify a project license.
