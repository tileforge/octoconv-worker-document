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
12 ordered pairs. Send no conversion options. This worker rejects a
nonempty `parameters` object, including `pdf_profile`.

## Quick start

Verify the manifest, session messages and completion reports for all
12 conversions with Go 1.27.3 or later. These tests use a local HTTPS
server and a test converter. They require no Core installation.

```bash
go test ./internal/convert -run '^TestPairsMatchTheManifestAndFilters$' -v
go test ./cmd/document-worker -v \
  -run '^Test(ProtocolV2SessionAndReports|TwelvePairsPostAnAcceptedComplete)$'
```

For actual document conversion, provide `soffice` on `PATH`. The separate
[preview tests](internal/convert/documentrender_test.go) also use `pdftoppm`.
Run `go test -v ./...` to see which checks ran on this machine.

## Deployment status

The client speaks [Worker Protocol v2](https://github.com/tileforge/octoconv/blob/main/docs/WORKER-PROTOCOL.md). The conversion
capability stays at version 1. [Standalone](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md) does not
provision the Document worker. This process has no Landlock isolation.
Use trusted fixtures in an isolated environment until confinement is verified.

The [render manifest](schema/manifest-document-render.json) describes six
Office-to-PNG pairs. The current Core registry rejects this manifest.
See [worker setup](docs/worker.md) for the supported conversion path.

## Development

Run from the repository root with Go 1.27.3 or later.

```bash
go build ./...
go vet ./...
go test ./...
```
