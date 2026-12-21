//go:build integration && linux

package convert

import (
	"context"
	"testing"
	"time"
)

func TestDocumentSandbox(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if err := CheckSandbox(ctx); err != nil {
		t.Fatal(err)
	}
}
