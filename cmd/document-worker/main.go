// Command document-worker runs one approved document capability over Worker Protocol v2.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/tileforge/octoconv-worker-document/internal/convert"
	"github.com/tileforge/octoconv-worker-document/internal/sandbox"
)

func main() {
	sandbox.RunHelper()
	if err := refuseLegacyStores(); err != nil {
		log.Fatalf("document protocol: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	checkCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	err := convert.CheckSandbox(checkCtx)
	cancel()
	if err != nil {
		log.Fatalf("document sandbox check: %v", err)
	}
	log.Print("document sandbox ready: LibreOffice, Poppler and qpdf verified")
	if len(os.Args) == 2 && os.Args[1] == "--check-sandbox" {
		return
	}
	dial, err := loadProtocolDial()
	if err != nil {
		log.Fatalf("document protocol: %v", err)
	}
	log.Printf("📄 document protocol worker starting")
	if err := runProtocol(ctx, dial); err != nil {
		log.Fatalf("document protocol: %v", err)
	}
}

func refuseLegacyStores() error {
	if os.Getenv("DATABASE_URL") != "" || os.Getenv("REDIS_ADDR") != "" {
		return errors.New("DATABASE_URL and REDIS_ADDR are not used")
	}
	return nil
}

func documentFreeSlots() (int, error) {
	raw := os.Getenv("DOCUMENT_WORKER_CONCURRENCY")
	if raw == "" {
		return 1, nil
	}
	n, err := strconv.Atoi(firstField(raw))
	if err != nil || n != 1 {
		return 0, errors.New("DOCUMENT_WORKER_CONCURRENCY must be 1")
	}
	return 1, nil
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(firstField(v)); err == nil {
			return d
		}
	}
	return def
}

func firstField(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return s[:i]
		}
	}
	return s
}
