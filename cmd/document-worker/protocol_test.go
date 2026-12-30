package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/tileforge/octoconv-worker-document/internal/convert"
)

func TestProtocolDialReadsDocumentVariables(t *testing.T) {
	dir := t.TempDir()
	cert := filepath.Join(dir, "cert.pem")
	key := filepath.Join(dir, "key.pem")
	ca := filepath.Join(dir, "ca.pem")
	manifest := filepath.Join(dir, "manifest.json")
	for _, path := range []string{cert, key, ca, manifest} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	id := uuid.New()
	t.Setenv("DOCUMENT_PROTOCOL_CORE_URL", "https://core.example")
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_CERT", cert)
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_KEY", key)
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_CA", ca)
	t.Setenv("DOCUMENT_PROTOCOL_WORKER_ID", id.String())
	t.Setenv("DOCUMENT_PROTOCOL_MANIFEST_PATH", manifest)
	t.Setenv("DOCUMENT_WORKER_CONCURRENCY", "")
	t.Setenv("DOCUMENT_ENGINE_TIMEOUT", "90s")
	dial, err := loadProtocolDial()
	if err != nil {
		t.Fatal(err)
	}
	if !dial.ready || dial.workerID != id || dial.freeSlots != 1 || dial.core.Host != "core.example" || dial.engineLimit != 90*time.Second {
		t.Fatalf("dial %+v", dial)
	}
	t.Setenv("DOCUMENT_WORKER_CONCURRENCY", "1 # one slot")
	dial, err = loadProtocolDial()
	if err != nil || dial.freeSlots != 1 {
		t.Fatalf("dial %+v %v", dial, err)
	}
}

func TestProtocolDialRejectsExtraSlots(t *testing.T) {
	dir := t.TempDir()
	cert := filepath.Join(dir, "cert.pem")
	key := filepath.Join(dir, "key.pem")
	ca := filepath.Join(dir, "ca.pem")
	manifest := filepath.Join(dir, "manifest.json")
	for _, path := range []string{cert, key, ca, manifest} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	id := uuid.New()
	t.Setenv("DOCUMENT_PROTOCOL_CORE_URL", "https://core.example")
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_CERT", cert)
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_KEY", key)
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_CA", ca)
	t.Setenv("DOCUMENT_PROTOCOL_WORKER_ID", id.String())
	t.Setenv("DOCUMENT_PROTOCOL_MANIFEST_PATH", manifest)
	for _, value := range []string{"2", "0", "nope"} {
		t.Setenv("DOCUMENT_WORKER_CONCURRENCY", value)
		if _, err := loadProtocolDial(); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
}

func TestProtocolDialRejectsPartialEnvironment(t *testing.T) {
	for _, key := range []string{
		"DOCUMENT_PROTOCOL_CORE_URL",
		"DOCUMENT_PROTOCOL_CLIENT_CERT",
		"DOCUMENT_PROTOCOL_CLIENT_KEY",
		"DOCUMENT_PROTOCOL_CLIENT_CA",
		"DOCUMENT_PROTOCOL_WORKER_ID",
		"DOCUMENT_PROTOCOL_MANIFEST_PATH",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("DOCUMENT_PROTOCOL_CORE_URL", "https://core.example")
	if _, err := loadProtocolDial(); err == nil {
		t.Fatal("partial dial")
	}
}

func TestProtocolDialRejectsCleartextAndUppercaseID(t *testing.T) {
	dir := t.TempDir()
	cert := filepath.Join(dir, "cert.pem")
	key := filepath.Join(dir, "key.pem")
	ca := filepath.Join(dir, "ca.pem")
	manifest := filepath.Join(dir, "manifest.json")
	for _, path := range []string{cert, key, ca, manifest} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	id := uuid.New()
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_CERT", cert)
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_KEY", key)
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_CA", ca)
	t.Setenv("DOCUMENT_PROTOCOL_MANIFEST_PATH", manifest)
	t.Setenv("DOCUMENT_PROTOCOL_WORKER_ID", id.String())
	t.Setenv("DOCUMENT_PROTOCOL_CORE_URL", "http://core.example")
	if _, err := loadProtocolDial(); err == nil {
		t.Fatal("http dial")
	}
	t.Setenv("DOCUMENT_PROTOCOL_CORE_URL", "https://core.example")
	t.Setenv("DOCUMENT_PROTOCOL_WORKER_ID", strings.ToUpper(id.String()))
	if _, err := loadProtocolDial(); err == nil {
		t.Fatal("uppercase worker id")
	}
}

func TestRefuseLegacyStores(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("REDIS_ADDR", "")
	if err := refuseLegacyStores(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", "postgres://db.example/octo")
	if err := refuseLegacyStores(); err == nil {
		t.Fatal("database url")
	}
	t.Setenv("DATABASE_URL", "")
	t.Setenv("REDIS_ADDR", "redis.example:6379")
	if err := refuseLegacyStores(); err == nil {
		t.Fatal("redis")
	}
}

func TestManifestOperation(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "schema", "manifest-document-convert.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := manifestOperation(raw)
	if err != nil || got != convert.OperationConvert {
		t.Fatalf("operation %q %v", got, err)
	}
	renderRaw, err := os.ReadFile(filepath.Join("..", "..", "schema", "manifest-document-render.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err = manifestOperation(renderRaw)
	if err != nil || got != convert.OperationRender {
		t.Fatalf("render operation %q %v", got, err)
	}
	optimizeRaw, err := os.ReadFile(filepath.Join("..", "..", "schema", "manifest-document-optimize.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err = manifestOperation(optimizeRaw)
	if err != nil || got != optimizeOp {
		t.Fatalf("optimize operation %q %v", got, err)
	}
	for _, body := range []string{
		`{"capabilities":[{"legacy":{"operation":"convert","engine":"cad"}}]}`,
		`{"capabilities":[{"legacy":{"operation":"render","engine":"cad"}}]}`,
		`{"capabilities":[{"legacy":{"operation":"convert","engine":"document"}},{"legacy":{"operation":"convert","engine":"document"}}]}`,
	} {
		if _, err := manifestOperation([]byte(body)); err == nil {
			t.Fatalf("accepted %s", body)
		}
	}
}

func TestModuleDoesNotImportStores(t *testing.T) {
	forbidden := []string{
		"database/sql",
		"github.com/jackc/pgx",
		"github.com/redis/go-redis",
		"github.com/hibiken/asynq",
		"github.com/minio/minio-go",
	}
	set := token.NewFileSet()
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "vendor") {
			return fs.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(set, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			imported := strings.Trim(spec.Path.Value, `"`)
			for _, bad := range forbidden {
				if imported == bad || strings.HasPrefix(imported, bad+"/") {
					t.Fatalf("%s imports %s", path, imported)
				}
			}
		}
		if entry.Name() != "main.go" {
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if bytes.Contains(body, []byte("DATABASE_URL")) || bytes.Contains(body, []byte("REDIS_ADDR")) {
				t.Fatalf("%s names a legacy store", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAssignmentOutputs(t *testing.T) {
	primary := fileLinkJSON{Role: "primary", Ordinal: 0, Href: "https://files/primary", Format: "pdf"}
	got, ok := assignmentOutputs([]fileLinkJSON{primary})
	if !ok || got.Href != primary.Href {
		t.Fatalf("primary %+v ok=%v", got, ok)
	}
	if _, ok = assignmentOutputs([]fileLinkJSON{primary, {Role: "measurements", Ordinal: 0, Href: "https://files/m", Format: "json"}}); ok {
		t.Fatal("measurements accepted")
	}
	if _, ok = assignmentOutputs([]fileLinkJSON{primary, primary}); ok {
		t.Fatal("two primaries accepted")
	}
	if _, ok = assignmentOutputs([]fileLinkJSON{{Role: "primary", Ordinal: 1, Href: "https://files/primary", Format: "pdf"}}); ok {
		t.Fatal("ordinal accepted")
	}
}

func TestDocumentRenderAssignment(t *testing.T) {
	t.Run("Unserved", func(t *testing.T) {
		fails, puts := runRenderAssignment(t, []byte("%PDF-1.4"), "pdf", "png")
		if fails != 1 || len(puts) != 0 {
			t.Fatalf("fails %d puts %d", fails, len(puts))
		}
	})
	t.Run("Undrawable", func(t *testing.T) {
		fails, puts := runRenderAssignment(t, []byte("not a docx"), "docx", "png")
		if fails != 1 || len(puts) != 0 {
			t.Fatalf("fails %d puts %d", fails, len(puts))
		}
	})
	t.Run("Content", func(t *testing.T) {
		src := docxBytes("X")
		dir := t.TempDir()
		in := filepath.Join(dir, "in.docx")
		out := filepath.Join(dir, "out.png")
		if err := os.WriteFile(in, src, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := (convert.DocumentRenderConverter{}).Convert(context.Background(), in, out, nil); err != nil {
			t.Skip("render engines are not available")
		}
		want, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		fails, puts := runRenderAssignment(t, src, "docx", "png")
		if fails != 0 || len(puts) != 1 {
			t.Fatalf("fails %d puts %d", fails, len(puts))
		}
		for _, put := range puts {
			if !bytes.Equal(put.body, want) || put.contentType != "image/png" {
				t.Fatalf("put %d %s", len(put.body), put.contentType)
			}
		}
	})
	t.Run("Odt", func(t *testing.T) {
		conv, ok := convert.Default.LookupOp(convert.OperationRender, "odt", "png")
		if !ok {
			t.Fatal("odt render missing")
		}
		if _, ok := conv.(convert.DocumentRenderConverter); !ok {
			t.Fatalf("converter %T", conv)
		}
		src := odtBytes()
		dir := t.TempDir()
		in := filepath.Join(dir, "in.odt")
		out := filepath.Join(dir, "out.png")
		if err := os.WriteFile(in, src, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := conv.Convert(context.Background(), in, out, nil); err != nil {
			t.Skip("render engines are not available")
		}
		want, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		fails, puts := runRenderAssignment(t, src, "odt", "png")
		if fails != 0 || len(puts) != 1 {
			t.Fatalf("fails %d puts %d", fails, len(puts))
		}
		for _, put := range puts {
			if !bytes.Equal(put.body, want) || put.contentType != "image/png" {
				t.Fatalf("put %d %s", len(put.body), put.contentType)
			}
		}
	})
	t.Run("UndrawableSheet", func(t *testing.T) {
		dir := t.TempDir()
		in := filepath.Join(dir, "in.xlsx")
		out := filepath.Join(dir, "out.png")
		if err := os.WriteFile(in, []byte("not a workbook"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := (convert.DocumentRenderConverter{}).Convert(context.Background(), in, out, nil); err == nil {
			t.Fatal("corrupt xlsx drawn")
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("png left")
		}
		fails, puts := runRenderAssignment(t, []byte("not a workbook"), "xlsx", "png")
		if fails != 1 || len(puts) != 0 {
			t.Fatalf("fails %d puts %d", fails, len(puts))
		}
	})
	t.Run("AllBlank", func(t *testing.T) {
		src := docxBytes("")
		dir := t.TempDir()
		in := filepath.Join(dir, "in.docx")
		out := filepath.Join(dir, "out.png")
		if err := os.WriteFile(in, src, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := (convert.DocumentRenderConverter{}).Convert(context.Background(), in, out, nil); err != nil {
			t.Skip("render engines are not available")
		}
		want, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		fails, puts := runRenderAssignment(t, src, "docx", "png")
		if fails != 0 || len(puts) != 1 {
			t.Fatalf("fails %d puts %d", fails, len(puts))
		}
		for _, put := range puts {
			if !bytes.Equal(put.body, want) {
				t.Fatal("blank put")
			}
		}
	})
}

func runRenderAssignment(t *testing.T, src []byte, from, to string) (int, map[string]putBody) {
	t.Helper()
	return runDocumentAssignment(t, src, from, to, convert.OperationRender, nil)
}

func runDocumentAssignment(t *testing.T, src []byte, from, to, op string, setup func(*protocolClient, *assignmentJSON)) (int, map[string]putBody) {
	t.Helper()
	var mu sync.Mutex
	fails := 0
	puts := map[string]putBody{}
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write(src)
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			puts[r.URL.Path] = putBody{body: body, contentType: r.Header.Get("Content-Type")}
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			if strings.Contains(r.URL.Path, "/fail") {
				mu.Lock()
				fails++
				mu.Unlock()
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}), nil)
	c.fileHTTP = c.coreHTTP
	c.operation = op
	c.engineLimit = time.Minute
	c.leaseSeconds = 30
	c.sessionToken = "token"
	href := c.core.String() + "/objects/" + op
	asgn := assignmentJSON{
		CapabilityID: "octoconv." + c.operation + ".document", CapabilityVersion: 1,
		AttemptID:       op + "-" + from,
		AttemptToken:    "attempt-token",
		AttemptDeadline: time.Now().Add(30 * time.Minute).Format(time.RFC3339Nano),
		LeaseExpiresAt:  time.Now().Add(time.Hour).Format(time.RFC3339Nano),
		Limits:          limitsJSON{MaxOutputBytes: convert.MaxFileBytes},
		Inputs:          []fileLinkJSON{{Role: "source", Ordinal: 0, Href: href, Format: from}},
		Outputs:         []fileLinkJSON{{Role: "primary", Ordinal: 0, Href: href, Format: to}},
	}
	if setup != nil {
		setup(c, &asgn)
	}
	if err := c.runAssignment(context.Background(), asgn, controlJSON{}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	return fails, puts
}

func odtBytes() []byte {
	content := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" office:version="1.3">` +
		`<office:automatic-styles><style:style style:name="T1" style:family="text"><style:text-properties fo:font-size="72pt" fo:font-weight="bold" fo:color="#000000"/></style:style></office:automatic-styles>` +
		`<office:body><office:text><text:p><text:span text:style-name="T1">X</text:span></text:p></office:text></office:body>` +
		`</office:document-content>`
	manifest := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">` +
		`<manifest:file-entry manifest:full-path="/" manifest:media-type="application/vnd.oasis.opendocument.text"/>` +
		`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>` +
		`</manifest:manifest>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	header := &zip.FileHeader{Name: "mimetype", Method: zip.Store}
	w, err := zw.CreateHeader(header)
	if err != nil {
		panic(err)
	}
	if _, err := w.Write([]byte("application/vnd.oasis.opendocument.text")); err != nil {
		panic(err)
	}
	for name, contents := range map[string]string{
		"content.xml":           content,
		"META-INF/manifest.xml": manifest,
	} {
		w, err := zw.Create(name)
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(contents)); err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func docxBytes(text string) []byte {
	body := `<w:p><w:r><w:t>` + text + `</w:t></w:r></w:p>`
	if text == "" {
		body = `<w:p/>`
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body + `</w:body></w:document>`,
	}
	for name, contents := range files {
		w, err := zw.Create(name)
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(contents)); err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func TestDocumentEngineCode(t *testing.T) {
	if documentEngineCode(context.DeadlineExceeded) != "timeout" {
		t.Fatal("timeout")
	}
	if documentEngineCode(os.ErrNotExist) != "engine_error" {
		t.Fatal("engine")
	}
}

type deadlineTrip struct {
	base http.RoundTripper
	ok   bool
	left time.Duration
}

func (d *deadlineTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	if !d.ok {
		if dl, ok := r.Context().Deadline(); ok {
			d.ok = true
			d.left = time.Until(dl)
		}
	}
	return d.base.RoundTrip(r)
}

func protocolTestClient(t *testing.T, handler http.Handler, trip *deadlineTrip) *protocolClient {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	core, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	httpClient := srv.Client()
	if trip != nil {
		trip.base = httpClient.Transport
		httpClient.Transport = trip
	}
	return &protocolClient{
		core:     core,
		coreHTTP: httpClient,
		term:     make(chan struct{}),
	}
}

func TestHelloRequestHasDeadline(t *testing.T) {
	trip := &deadlineTrip{}
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"protocol_version":2,"session_id":"sess","session_token":"token","lease_seconds":30,"pull_wait_seconds":0,"heartbeat_interval_seconds":10}`)
	}), trip)
	if _, err := c.hello(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !trip.ok {
		t.Fatal("hello has no deadline")
	}
	if trip.left > helloTimeout || trip.left < helloTimeout-2*time.Second {
		t.Fatalf("hello deadline %s", trip.left)
	}
}

func TestRenewRetryWaitStaysInsideTheLease(t *testing.T) {
	if got := renewRetryWait(time.Time{}, 1); got != time.Second {
		t.Fatalf("first backoff %s", got)
	}
	if got := renewRetryWait(time.Time{}, 2); got != 2*time.Second {
		t.Fatalf("second backoff %s", got)
	}
	if got := renewRetryWait(time.Time{}, 3); got != 4*time.Second {
		t.Fatalf("third backoff %s", got)
	}
	if got := renewRetryWait(time.Time{}, 6); got != 8*time.Second {
		t.Fatalf("capped backoff %s", got)
	}
	if got := renewRetryWait(time.Now().Add(-time.Second), 1); got != 0 {
		t.Fatalf("expired lease %s", got)
	}
	until := time.Now().Add(15 * time.Second)
	for failures := 1; failures <= 6; failures++ {
		wait := renewRetryWait(until, failures)
		if wait <= 0 || !time.Now().Add(wait).Before(until) {
			t.Fatalf("failures %d wait %s until %s", failures, wait, until)
		}
	}
	short := time.Now().Add(500 * time.Millisecond)
	wait := renewRetryWait(short, 4)
	if wait <= 0 || !time.Now().Add(wait).Before(short) {
		t.Fatalf("short lease wait %s", wait)
	}
}

func TestFailedRenewRetriesBeforeExpiry(t *testing.T) {
	var mu sync.Mutex
	posts := 0
	leaseUntil := time.Now().Add(2 * time.Second)
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/lease") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mu.Lock()
		posts++
		n := posts
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		raw, err := json.Marshal(map[string]any{
			"protocol_version": 2,
			"lease_expires_at": time.Now().Add(time.Hour).Format(time.RFC3339Nano),
		})
		if err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}), nil)
	c.leaseSeconds = 0
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempt, cancelAttempt := context.WithCancelCause(parent)
	defer cancelAttempt(context.Canceled)
	var flag stopFlag
	done := make(chan struct{})
	go func() {
		c.renewLoop(parent, attempt, cancelAttempt, &flag, assignmentJSON{AttemptID: "attempt", AttemptToken: "tok"}, leaseUntil, time.Now().Add(time.Hour))
		close(done)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		n := posts
		mu.Unlock()
		if n >= 2 || !time.Now().Before(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	got := posts
	mu.Unlock()
	if got < 2 || !time.Now().Before(leaseUntil) {
		t.Fatalf("posts %d at %s before %s", got, time.Now(), leaseUntil)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("renew loop")
	}
	if flag.outcome() == "lease_lost" {
		t.Fatal("lease lost after a recovered renew")
	}
}

func TestRenewFailuresStopAtExpiry(t *testing.T) {
	var mu sync.Mutex
	posts := 0
	leaseUntil := time.Now().Add(600 * time.Millisecond)
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/lease") {
			mu.Lock()
			posts++
			mu.Unlock()
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}), nil)
	c.leaseSeconds = 0
	parent := context.Background()
	attempt, cancelAttempt := context.WithCancelCause(parent)
	defer cancelAttempt(context.Canceled)
	var flag stopFlag
	done := make(chan struct{})
	go func() {
		c.renewLoop(parent, attempt, cancelAttempt, &flag, assignmentJSON{AttemptID: "attempt", AttemptToken: "tok"}, leaseUntil, time.Now().Add(time.Hour))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("renew loop")
	}
	since := time.Since(leaseUntil)
	if since < -50*time.Millisecond || since > 750*time.Millisecond {
		t.Fatalf("stopped %s after expiry", since)
	}
	mu.Lock()
	got := posts
	mu.Unlock()
	if got < 2 || flag.outcome() != "lease_lost" {
		t.Fatalf("posts %d outcome %s", got, flag.outcome())
	}
}

type blockConverter struct {
	entered chan struct{}
}

func (blockConverter) Pairs() []convert.Pair { return nil }

func (b blockConverter) Convert(ctx context.Context, _, _ string, _ map[string]any) error {
	close(b.entered)
	<-ctx.Done()
	return ctx.Err()
}

func TestHeartbeatSessionClosedStopsTheAttempt(t *testing.T) {
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte("source"))
			return
		}
		if strings.Contains(r.URL.Path, "/heartbeat") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":"session_closed"}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}), nil)
	c.fileHTTP = c.coreHTTP
	c.operation = convert.OperationConvert
	c.engineLimit = time.Minute
	c.sessionID = "sess"
	c.sessionToken = "token"
	c.leaseSeconds = 30
	entered := make(chan struct{})
	c.lookupOp = func(op, from, to string) (convert.Converter, bool) {
		if op == convert.OperationConvert && from == "docx" && to == "pdf" {
			return blockConverter{entered: entered}, true
		}
		return nil, false
	}
	later := time.Now().Add(time.Hour).Format(time.RFC3339Nano)
	href := c.core.String() + "/objects/docx"
	asgn := assignmentJSON{
		CapabilityID: "octoconv." + c.operation + ".document", CapabilityVersion: 1,
		AttemptID:       "attempt",
		AttemptToken:    "attempt-token",
		AttemptDeadline: later,
		LeaseExpiresAt:  later,
		Limits:          limitsJSON{MaxOutputBytes: convert.MaxFileBytes},
		Inputs:          []fileLinkJSON{{Role: "source", Ordinal: 0, Href: href, Format: "docx"}},
		Outputs:         []fileLinkJSON{{Role: "primary", Ordinal: 0, Href: href, Format: "pdf"}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() {
		select {
		case <-entered:
		case <-ctx.Done():
			return
		}
		_ = c.postHeartbeat(ctx, protocolOnlyBody())
	}()
	err := c.runAssignment(ctx, asgn, controlJSON{})
	if !errors.Is(err, errSessionClosed) {
		t.Fatalf("assignment %v", err)
	}
	if !errors.Is(c.sessionFailure(), errSessionClosed) {
		t.Fatal("session stayed open")
	}
}

func TestHeartbeatLoopStopsAfterSessionClosed(t *testing.T) {
	var mu sync.Mutex
	heartbeats := 0
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		heartbeats++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"session_closed"}`))
	}), nil)
	c.sessionID = "sess"
	c.sessionToken = "token"
	c.beatEvery = 15 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c.heartbeatLoop(ctx)
	mu.Lock()
	got := heartbeats
	mu.Unlock()
	if got != 1 || !errors.Is(c.sessionFailure(), errSessionClosed) {
		t.Fatalf("heartbeats %d session %v", got, c.sessionFailure())
	}
}

func TestHeartbeatErrorLeavesTheAttemptRunning(t *testing.T) {
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}), nil)
	c.sessionID = "sess"
	c.sessionToken = "token"
	attempt, cancel := context.WithCancelCause(context.Background())
	defer cancel(context.Canceled)
	var flag stopFlag
	c.setActive(&liveAttempt{
		asgn:   assignmentJSON{AttemptID: "attempt"},
		parent: context.Background(),
		cancel: cancel,
		flag:   &flag,
	})
	if err := c.postHeartbeat(context.Background(), protocolOnlyBody()); err != nil {
		t.Fatal(err)
	}
	if c.sessionFailure() != nil || attempt.Err() != nil || flag.outcome() != "" {
		t.Fatalf("session %v attempt %v outcome %s", c.sessionFailure(), attempt.Err(), flag.outcome())
	}
}

type fixedConverter struct {
	body []byte
}

func (fixedConverter) Pairs() []convert.Pair { return nil }

func (f fixedConverter) Convert(_ context.Context, _, outPath string, _ map[string]any) error {
	return os.WriteFile(outPath, f.body, 0o600)
}

func TestTwelvePairsPostAnAcceptedComplete(t *testing.T) {
	pairs := (convert.LibreOfficeConverter{}).Pairs()
	if len(pairs) != 12 {
		t.Fatalf("pairs %d", len(pairs))
	}
	var mu sync.Mutex
	puts := map[string]putBody{}
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte("source"))
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			puts[r.URL.Path] = putBody{body: body, contentType: r.Header.Get("Content-Type")}
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				return
			}
			if strings.Contains(r.URL.Path, "/complete") {
				if r.Header.Get("Octoconv-Attempt") == "" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				mu.Lock()
				err = acceptDocumentComplete(raw, puts)
				mu.Unlock()
				if err != nil {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusConflict)
					_, _ = w.Write([]byte(`{"code":"artifact_rejected"}`))
					return
				}
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}), nil)
	c.fileHTTP = c.coreHTTP
	c.operation = convert.OperationConvert
	c.engineLimit = time.Minute
	c.leaseSeconds = 30
	c.sessionToken = "token"
	for _, pair := range pairs {
		body := []byte(pair.From + "->" + pair.To)
		c.lookupOp = func(op, from, to string) (convert.Converter, bool) {
			if op != convert.OperationConvert || from != pair.From || to != pair.To {
				return nil, false
			}
			return fixedConverter{body: body}, true
		}
		href := c.core.String() + "/objects/" + pair.From + "-" + pair.To
		asgn := assignmentJSON{
			CapabilityID: "octoconv." + c.operation + ".document", CapabilityVersion: 1,
			AttemptID:       pair.From + "-" + pair.To,
			AttemptToken:    "attempt-token",
			AttemptDeadline: time.Now().Add(30 * time.Minute).Format(time.RFC3339Nano),
			LeaseExpiresAt:  time.Now().Add(time.Hour).Format(time.RFC3339Nano),
			Limits:          limitsJSON{MaxOutputBytes: convert.MaxFileBytes},
			Inputs:          []fileLinkJSON{{Role: "source", Ordinal: 0, Href: href, Format: pair.From}},
			Outputs:         []fileLinkJSON{{Role: "primary", Ordinal: 0, Href: href, Format: pair.To}},
		}
		if err := c.runAssignment(context.Background(), asgn, controlJSON{}); err != nil {
			t.Fatalf("%s to %s: %v", pair.From, pair.To, err)
		}
		mu.Lock()
		put := puts["/objects/"+pair.From+"-"+pair.To]
		mu.Unlock()
		if !bytes.Equal(put.body, body) {
			t.Fatalf("%s to %s put %q", pair.From, pair.To, put.body)
		}
		if put.contentType != convert.MIMEType(pair.To) {
			t.Fatalf("%s to %s content type %s", pair.From, pair.To, put.contentType)
		}
	}
}

type putBody struct {
	body        []byte
	contentType string
}

func acceptDocumentComplete(raw []byte, puts map[string]putBody) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var body struct {
		ProtocolVersion int `json:"protocol_version"`
		Artifacts       []struct {
			Role        string `json:"role"`
			Ordinal     int    `json:"ordinal"`
			Format      string `json:"format"`
			ContentType string `json:"content_type"`
			SHA256      string `json:"sha256"`
			ByteSize    int64  `json:"byte_size"`
		} `json:"artifacts"`
	}
	if err := dec.Decode(&body); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return os.ErrInvalid
	}
	if body.ProtocolVersion != 2 || len(body.Artifacts) != 1 {
		return os.ErrInvalid
	}
	art := body.Artifacts[0]
	if art.Role != "primary" || art.Ordinal != 0 || art.Format == "" {
		return os.ErrInvalid
	}
	if art.ContentType != convert.MIMEType(art.Format) || art.ByteSize < 0 || art.ByteSize > convert.MaxFileBytes {
		return os.ErrInvalid
	}
	if len(art.SHA256) != 64 || strings.ToLower(art.SHA256) != art.SHA256 {
		return os.ErrInvalid
	}
	var matched bool
	for _, put := range puts {
		sum := sha256.Sum256(put.body)
		if hex.EncodeToString(sum[:]) != art.SHA256 {
			continue
		}
		if put.contentType != art.ContentType || int64(len(put.body)) != art.ByteSize {
			return os.ErrInvalid
		}
		matched = true
	}
	if !matched {
		return os.ErrInvalid
	}
	return nil
}

func TestAttemptDeadlineStopsStalledDownload(t *testing.T) {
	failed := make(chan []byte, 1)
	c := protocolTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			<-r.Context().Done()
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if strings.Contains(r.URL.Path, "/fail") {
			failed <- raw
		}
		w.WriteHeader(http.StatusNoContent)
	}), nil)
	c.fileHTTP = c.coreHTTP
	c.operation = convert.OperationConvert
	c.engineLimit = time.Minute
	href := c.core.String() + "/objects"
	asgn := assignmentJSON{
		CapabilityID: "octoconv." + c.operation + ".document", CapabilityVersion: 1,
		AttemptID:       "attempt",
		AttemptToken:    "tok",
		AttemptDeadline: time.Now().Add(200 * time.Millisecond).Format(time.RFC3339Nano),
		LeaseExpiresAt:  time.Now().Add(time.Hour).Format(time.RFC3339Nano),
		Inputs:          []fileLinkJSON{{Role: "source", Ordinal: 0, Href: href, Format: "docx"}},
		Outputs:         []fileLinkJSON{{Role: "primary", Ordinal: 0, Href: href, Format: "pdf"}},
	}
	done := make(chan error, 1)
	go func() {
		done <- c.runAssignment(context.Background(), asgn, controlJSON{})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("attempt ignored the deadline")
	}
	select {
	case body := <-failed:
		if !strings.Contains(string(body), `"engine_code":"timeout"`) {
			t.Fatalf("fail body %s", body)
		}
	default:
		t.Fatal("fail was not posted")
	}
}
