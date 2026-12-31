package convert

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type PDFJob struct {
	Sources  []string
	Options  PDFOptions
	Output   string
	MaxBytes int64
}

func (j PDFJob) Run(ctx context.Context) error {
	dir := filepath.Dir(j.Output)
	total := 0
	for _, src := range j.Sources {
		buf := &tailBuffer{max: 64}
		if err := runEngine(
			ctx, buf, dir, dir, "qpdf", "--show-npages", src,
		); err != nil {
			return err
		}
		n, err := strconv.Atoi(strings.TrimSpace(buf.String()))
		if err != nil || n < 1 || n > MaxPDFPages-total {
			return errors.New("invalid PDF page count")
		}
		total += n
	}
	pages, err := j.Options.PageNumbers(total)
	if err != nil {
		return err
	}
	switch j.Options.Action {
	case "merge":
		args := append([]string{"--empty", "--pages"}, j.Sources...)
		args = append(args, "--", j.Output)
		return j.run(ctx, args...)
	case "extract":
		return j.run(ctx, "--empty", "--pages", j.Sources[0], j.Options.Pages, "--", j.Output)
	case "rotate":
		rotation := "--rotate=+" + strconv.Itoa(j.Options.Angle)
		if j.Options.Pages != "" {
			rotation += ":" + j.Options.Pages
		}
		return j.run(ctx, j.Sources[0], rotation, j.Output)
	case "split":
		if len(pages) == 0 {
			if total > MaxSplitPages {
				return errors.New("too many files in PDF split")
			}
			for i := 1; i <= total; i++ {
				pages = append(pages, i)
			}
		}
		return j.split(ctx, pages)
	default:
		return errPDFOptions
	}
}

func (j PDFJob) run(ctx context.Context, args ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(j.Output)
	return runCommand(ctx, dir, dir, "qpdf", args...)
}

type limitedPDFFile struct {
	file *os.File
	left int64
}

func (w *limitedPDFFile) Write(p []byte) (int, error) {
	if int64(len(p)) > w.left {
		return 0, errors.New("PDF artifact exceeds output limit")
	}
	n, err := w.file.Write(p)
	w.left -= int64(n)
	return n, err
}

// Extract one page at a time to bound scratch usage even if every page
// shares large resources. Count local headers and the ZIP directory too.
func (j PDFJob) split(ctx context.Context, pages []int) error {
	out, err := os.OpenFile(j.Output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	zipOut := zip.NewWriter(&limitedPDFFile{file: out, left: j.MaxBytes})
	tmp := filepath.Join(filepath.Dir(j.Output), "page.pdf")
	for _, num := range pages {
		if err := j.run(ctx, "--empty", "--pages", j.Sources[0], strconv.Itoa(num), "--", tmp); err != nil {
			return err
		}
		if err := addPage(zipOut, tmp, num); err != nil {
			return err
		}
		if err := os.Remove(tmp); err != nil {
			return err
		}
	}
	return zipOut.Close()
}

func addPage(dst *zip.Writer, path string, num int) error {
	f, info, err := OpenJobFile(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if info.Size() == 0 {
		return errors.New("empty PDF page")
	}
	header := &zip.FileHeader{Name: fmt.Sprintf("page-%04d.pdf", num), Method: zip.Store}
	w, err := dst.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}
