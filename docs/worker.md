# Run the Document worker

[Overview](../README.md) · [Worker Protocol](https://github.com/tileforge/octoconv/blob/main/docs/WORKER-PROTOCOL.md)

## Isolation

Use the [Debian 12 image](../Dockerfile) or provide the same Linux paths.
`/usr/bin/soffice`, `/usr/bin/pdftoppm` and `/usr/bin/qpdf` are required for preflight.
The worker exits before HELLO when the kernel lacks Landlock ABI 3,
a ruleset cannot be installed or the sample ODT fails to produce a
nonblank preview. Run `document-worker --check-sandbox` to check a host.

Run one unprivileged process per container. Give each container a private
writable `/tmp` and `/var/tmp`. LibreOffice needs permission to create
sockets and unlink files under `/tmp` for single-instance IPC. Never
share that directory with the host or other workers. Put credentials
in a separate read-only mount such as `/identity`.

The subprocess gets a private job directory, a minimal environment and
[read grants for the engine and its runtime](../internal/sandbox/landlock_linux.go).
Only LibreOffice gets IPC permissions. Landlock ABI 4 and later also
restrict TCP connections in the helper. Apply network policy separately
to restrict container egress. The parent still needs Core and storage.

## Registration

Have the operator register `octoconv.convert.document` version 1 using the
[conversion manifest](../schema/manifest-document-convert.json).
Keep the manifest bytes unchanged.
Standalone installations that support the `document` profile provision the
identity automatically. For remote enrollment select `document` and use
`--type document` in the [enrollment guide](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/REMOTE.md).
Use `remote DOCUMENT /usr/local/bin/document-worker` as launcher arguments.

For previews, use the [render manifest](../schema/manifest-document-render.json)
and a separate `document-render` identity. This requires the
[Standalone profiles in Core #164](https://github.com/tileforge/octoconv/blob/e73325bf99b91a1299435069bf6a5ced7a6eb4cb/deploy/standalone/README.md#enable-png-previews).
For local jobs add `document-render` to `COMPOSE_PROFILES`. For a remote
worker, [enroll the role](https://github.com/tileforge/octoconv/blob/e73325bf99b91a1299435069bf6a5ced7a6eb4cb/deploy/standalone/REMOTE.md#remote-document-worker)
with `REMOTE_WORKERS=document-render` and `--type document-render`.
The binary and environment prefix are the same. Check `operations.render.document`
in `GET /v1/formats` before requesting a PNG. The preview is 1280 × 1280 pixels.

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

## Automatic previews

With a compatible Core, include a multipart field named `preview` when
submitting a conversion. For example, `{"enabled":true,"sizes":[128,512,1280],"format":"webp"}`
requests three square stills from the original input. The feature is off
by default. The conversion worker uses its local renderer and the same
job directory. No separate render profile is required for these files.
Read `outputs` by role. Missing previews do not replace the primary result.

Automatic previews look for content on at most the first eight pages.
Explicit render requests keep their existing page selection.
