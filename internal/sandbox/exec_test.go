package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngineCommand(t *testing.T) {
	t.Setenv("DOCUMENT_PROTOCOL_CLIENT_KEY", "private")
	job := t.TempDir()
	scratch := filepath.Join(job, "profile")
	if err := os.Mkdir(scratch, 0700); err != nil {
		t.Fatal(err)
	}
	cmd, err := Command(job, scratch, "soffice", "--version")
	if err != nil {
		t.Fatal(err)
	}
	if len(cmd.Args) < 4 || cmd.Args[1] != mode || cmd.Args[2] != "soffice" {
		t.Fatal("engine bypassed helper")
	}
	for _, entry := range cmd.Env {
		if strings.HasPrefix(entry, "DOCUMENT_") || strings.HasPrefix(entry, "LD_") {
			t.Fatal("inherited environment")
		}
	}
	if _, err := Command(job, t.TempDir(), "soffice"); err == nil {
		t.Fatal("accepted unrelated scratch directory")
	}
	if _, err := Command("/", scratch, "soffice"); err == nil {
		t.Fatal("accepted root as job")
	}
	if err := run("other", nil); err == nil {
		t.Fatal("accepted unrelated engine")
	}
}

func TestCredentialResolvesSymlinks(t *testing.T) {
	alias := filepath.Join(t.TempDir(), "credential")
	if err := os.Symlink("/usr/lib", alias); err != nil {
		t.Fatal(err)
	}
	if err := CheckCredential(alias); err == nil {
		t.Fatal("allowed credentials under read grant")
	}
}
