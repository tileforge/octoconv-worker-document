# Run the Document worker

[Overview](../README.md) · [Worker Protocol](https://github.com/tileforge/octoconv/blob/main/docs/WORKER-PROTOCOL.md)

## Prepare the test environment

Use a dedicated, isolated host with LibreOffice and trusted fixtures.
This worker executes `soffice` without Landlock. Keep untrusted files off
this host until filesystem confinement is implemented and measured.

Have the operator register `octoconv.convert.document` version 1 using the
[conversion manifest](../schema/manifest-document-convert.json).
Keep the manifest bytes unchanged. The current Core accepts this manifest
for conversion and excludes the separate render pairs from its registry.
There is no Standalone profile or automated enrollment for Document.

## Manual configuration

Use direct file access (`WORKER_FILE_ACCESS=direct` on Core). Provide
signed HTTPS links that work without redirects. File downloads and uploads
carry no session or attempt token, so a gateway that requires those tokens
cannot serve this worker.

The worker needs a writable job directory under `TMPDIR` or, by default,
`/tmp`.

Build the binary from this repository with Go 1.27.3 or later.
Use one approved worker UUID and one matching manifest per process.
Mount credentials read-only. The certificate's worker UUID must match
the approved identity, and the manifest must match the approved bytes.

```bash
go build -o ./bin/document-worker ./cmd/document-worker
export DOCUMENT_PROTOCOL_CORE_URL='https://workers.example.org:8443'
export DOCUMENT_PROTOCOL_CLIENT_CERT=/identity/public.crt
export DOCUMENT_PROTOCOL_CLIENT_KEY=/identity/private.key
export DOCUMENT_PROTOCOL_CLIENT_CA=/identity/ca.crt
export DOCUMENT_PROTOCOL_WORKER_ID="$(cat /identity/worker.id)"
export DOCUMENT_PROTOCOL_MANIFEST_PATH=schema/manifest-document-convert.json
./bin/document-worker
```

Replace the example Core hostname with your installation's DNS name.
Leave `DOCUMENT_WORKER_CONCURRENCY` unset or set it to `1`.
The worker refuses to start with `DATABASE_URL` or `REDIS_ADDR` set.
It pulls one job at a time over [Worker Protocol v2](https://github.com/tileforge/octoconv/blob/main/docs/WORKER-PROTOCOL.md).
The route prefix remains `/worker/v1/`.

## Try a PDF export

From a machine with a configured Core client, use `budget.xlsx` as input.
Submit the request only after the operator has approved the worker.

Run the following commands in Bash with curl and your client API key.

```bash
API=http://127.0.0.1:8090
read -rs -p 'OctoConv API key ' OCTOCONV_API_KEY
printf 'Authorization: ApiKey %s\n' "$OCTOCONV_API_KEY" |
  curl -q --noproxy 127.0.0.1 -fsS "$API/v1/jobs" -H @- \
  -F operation=convert -F target=pdf \
  -F file=@budget.xlsx
```

Use the returned `job_id` to [check the job](https://github.com/tileforge/octoconv/blob/main/docs/API.md) with the same key.

The worker writes a PDF to the assigned output URL and reports its size,
content type and SHA-256 digest. The process never receives storage credentials.
