// Package sandbox confines each document engine in a separate process.
package sandbox

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const mode = "__document-engine"
const SetupExit = 78

// Command re-executes this binary. Only the child is restricted, so the
// worker can still communicate with Core. The job directory is its cwd.
func Command(job, scratch, name string, args ...string) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(job) || !filepath.IsAbs(scratch) {
		return nil, fmt.Errorf("expected absolute working directories")
	}
	job, err = filepath.EvalSymlinks(job)
	if err != nil {
		return nil, err
	}
	scratch, err = filepath.EvalSymlinks(scratch)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(job, scratch)
	if err != nil || !filepath.IsLocal(rel) || job == "/" || job == "/tmp" || job == "/var/tmp" {
		return nil, fmt.Errorf("expected scratch space inside a private job directory")
	}
	cmd := exec.Command(self, append([]string{mode, name}, args...)...)
	cmd.Dir = job
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "HOME=" + scratch, "TMPDIR=" + scratch}
	return cmd, nil
}

// RunHelper must be called before reading credentials or starting goroutines.
func RunHelper() {
	if len(os.Args) < 2 || os.Args[1] != mode {
		return
	}
	if len(os.Args) < 3 {
		os.Exit(SetupExit)
	}
	if err := run(os.Args[2], os.Args[3:]); err != nil {
		fmt.Fprintln(os.Stderr, "document sandbox:", err)
	}
	os.Exit(SetupExit)
}

// CheckCredential rejects key material in the engine's read grants or
// in the directory where LibreOffice removes its IPC sockets.
func CheckCredential(path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return err
	}
	for _, dir := range []string{"/tmp", "/usr/lib", "/etc/libreoffice", "/etc/fonts", "/usr/share/fonts"} {
		rel, err := filepath.Rel(dir, abs)
		if err == nil && filepath.IsLocal(rel) {
			return fmt.Errorf("credential inside an engine grant: %s", dir)
		}
	}
	return nil
}

func run(name string, args []string) error {
	switch name {
	case "soffice", "pdftoppm", "qpdf":
	default:
		return fmt.Errorf("unknown document engine")
	}
	path := "/usr/bin/" + name
	if err := confine(path); err != nil {
		return err
	}
	if len(args) == 2 && args[0] == "--check-outside" {
		// Probe a worker-owned file that was readable and writable before
		// restriction. The check never writes bytes or truncates the file.
		for _, flags := range []int{os.O_RDONLY, os.O_WRONLY} {
			f, err := os.OpenFile(args[1], flags, 0)
			if err == nil {
				f.Close()
				return fmt.Errorf("outside file accessible")
			}
			if !errors.Is(err, syscall.EACCES) {
				return fmt.Errorf("outside check inconclusive: %w", err)
			}
		}
		os.Exit(0)
	}
	return syscall.Exec(path, append([]string{path}, args...), os.Environ())
}
