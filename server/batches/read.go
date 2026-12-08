// Package batches reads the uploads of batch checks (a ZIP, or the files
// of a multipart form) under strict limits, and builds the summary of a
// batch from its jobs: as JSON, CSV and an HTML report. The batch and its
// jobs are the jobs manager's (jobs.Manager.SubmitBatch).
package batches

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tim-riep/invocheck/server/store"
)

// Limits bound an upload.
type Limits struct {
	// MaxFiles is the most files checked in one batch.
	MaxFiles int
	// MaxBytes is the most bytes of all files together, uncompressed.
	MaxBytes int64
	// MaxFile is the most bytes of one file, uncompressed (the largest
	// single invoice, http.max_body).
	MaxFile int64
}

// MaxRatio is the most a ZIP entry larger than RatioFloor may be
// compressed by; more is taken for a ZIP bomb.
const (
	MaxRatio   = 200
	RatioFloor = 1 << 20
)

// MaxEntries is the most entries a ZIP may list, skipped ones included,
// as a multiple of Limits.MaxFiles.
const MaxEntries = 4

// MaxName is the longest entry name that is accepted.
const MaxName = 512

var (
	// ErrTooLarge: the upload is beyond a limit (413).
	ErrTooLarge = errors.New("batches: too large")
	// ErrBad: the upload is not a readable or not a safe archive (400).
	ErrBad = errors.New("batches: bad upload")
	// ErrEmpty: the upload holds no file to check (400).
	ErrEmpty = errors.New("batches: no file to check")
)

// Error is an error of an upload with a message for the client; it is
// one of ErrTooLarge, ErrBad and ErrEmpty.
type Error struct {
	Kind    error
	Message string
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Kind }

func errorf(kind error, format string, args ...any) error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// File is a file of an upload to check.
type File struct {
	Name string
	// Size is the size it says it has (a ZIP header), or has.
	Size int64
	open func() ([]byte, error)
}

// Read returns the file's data, at most the size it said it has.
func (f File) Read() ([]byte, error) { return f.open() }

// Upload is a read upload: the files to check in their order, and the
// entries that are not checked.
type Upload struct {
	Files   []File
	Skipped []store.Skipped
	size    int64
}

// IsZIP reports whether data starts like a ZIP archive.
func IsZIP(data []byte) bool {
	return bytes.HasPrefix(data, []byte("PK\x03\x04")) || bytes.HasPrefix(data, []byte("PK\x05\x06"))
}

// ReadZIP reads the entries of a ZIP archive. Directories, entries of
// macOS metadata and hidden files are skipped silently; entries that are
// not .xml or .pdf, encrypted, nested archives or of an unknown
// compression are skipped with the reason. An entry whose name is not a
// safe relative path (absolute, "..", control characters) refuses the
// archive (ErrBad), as does more than MaxEntries times MaxFiles entries;
// more than MaxFiles files, a file larger than MaxFile, more than
// MaxBytes in all or an entry compressed more than MaxRatio refuse it
// with ErrTooLarge. The entries are read only by File.Read, which reads
// no more than an entry said it has.
func ReadZIP(data []byte, l Limits) (*Upload, error) {
	u := &Upload{}
	if err := u.addZIP(data, "", l); err != nil {
		return nil, err
	}
	return u, u.done()
}

func (u *Upload) addZIP(data []byte, outer string, l Limits) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errorf(ErrBad, "%sthe archive cannot be read: %v", prefix(outer), err)
	}
	if len(zr.File) > MaxEntries*l.MaxFiles {
		return errorf(ErrTooLarge, "%sthe archive has %d entries; at most %d are read", prefix(outer), len(zr.File), MaxEntries*l.MaxFiles)
	}
	for _, f := range zr.File {
		name, err := safeName(f.Name)
		if err != nil {
			return errorf(ErrBad, "%sentry %q: %v", prefix(outer), clip(f.Name), err)
		}
		if outer != "" {
			name = outer + "/" + name
		}
		base := path.Base(name)
		switch {
		case f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/"):
			continue
		case strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(base, "."):
			continue
		case f.Flags&0x1 != 0:
			u.skip(name, "encrypted")
			continue
		case f.Method != zip.Store && f.Method != zip.Deflate:
			u.skip(name, "unknown compression method")
			continue
		}
		switch ext := strings.ToLower(path.Ext(base)); ext {
		case ".xml", ".pdf":
		case ".zip":
			u.skip(name, "a nested archive is not read")
			continue
		default:
			u.skip(name, "not an .xml or .pdf file")
			continue
		}
		size := int64(f.UncompressedSize64)
		if f.UncompressedSize64 > uint64(l.MaxFile) {
			return errorf(ErrTooLarge, "entry %q has %d bytes; a file may have at most %d", name, f.UncompressedSize64, l.MaxFile)
		}
		if size > RatioFloor && f.CompressedSize64 > 0 && f.UncompressedSize64/f.CompressedSize64 > MaxRatio {
			return errorf(ErrTooLarge, "entry %q is compressed more than %d:1; the archive is refused", name, MaxRatio)
		}
		if size > RatioFloor && f.CompressedSize64 == 0 {
			return errorf(ErrTooLarge, "entry %q is compressed more than %d:1; the archive is refused", name, MaxRatio)
		}
		if err := u.add(name, size, l, func() ([]byte, error) { return readEntry(f, name) }); err != nil {
			return err
		}
	}
	return nil
}

// readEntry reads an entry, refusing more bytes than its header says.
func readEntry(f *zip.File, name string) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, errorf(ErrBad, "entry %q cannot be read: %v", name, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, int64(f.UncompressedSize64)+1))
	if err != nil {
		return nil, errorf(ErrBad, "entry %q cannot be read: %v", name, err)
	}
	if uint64(len(data)) > f.UncompressedSize64 {
		return nil, errorf(ErrBad, "entry %q is larger than its header says", name)
	}
	return data, nil
}

// AddFile adds a file of a multipart form: a ZIP is read as ReadZIP
// reads it (its entries' names below the file's name), any other file is
// checked as it is. Done checks what is left of the limits.
func (u *Upload) AddFile(name string, data []byte, l Limits) error {
	clean, err := safeName(name)
	if err != nil || clean == "" {
		clean = fmt.Sprintf("file-%d", len(u.Files)+len(u.Skipped)+1)
	}
	if IsZIP(data) {
		return u.addZIP(data, strings.TrimSuffix(clean, path.Ext(clean)), l)
	}
	if int64(len(data)) > l.MaxFile {
		return errorf(ErrTooLarge, "file %q has %d bytes; a file may have at most %d", clean, len(data), l.MaxFile)
	}
	if len(data) == 0 {
		u.skip(clean, "empty")
		return nil
	}
	return u.add(clean, int64(len(data)), l, func() ([]byte, error) { return data, nil })
}

func (u *Upload) add(name string, size int64, l Limits, open func() ([]byte, error)) error {
	if len(u.Files) >= l.MaxFiles {
		return errorf(ErrTooLarge, "the batch has more than %d files", l.MaxFiles)
	}
	if u.size += size; u.size > l.MaxBytes {
		return errorf(ErrTooLarge, "the files of the batch have more than %d bytes uncompressed", l.MaxBytes)
	}
	u.Files = append(u.Files, File{Name: name, Size: size, open: open})
	return nil
}

func (u *Upload) skip(name, reason string) {
	if len(u.Skipped) < 1000 {
		u.Skipped = append(u.Skipped, store.Skipped{Name: name, Reason: reason})
	}
}

// Done reports ErrEmpty if the upload has no file to check.
func (u *Upload) Done() error { return u.done() }

func (u *Upload) done() error {
	if len(u.Files) == 0 {
		return errorf(ErrEmpty, "the upload has no .xml or .pdf file to check")
	}
	return nil
}

// safeName returns the name of an entry as a clean relative path, or an
// error if it is not a safe one.
func safeName(name string) (string, error) {
	if len(name) > MaxName {
		return "", errors.New("the name is too long")
	}
	if !utf8.ValidString(name) {
		name = strings.ToValidUTF8(name, "_")
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", errors.New("the name has control characters")
		}
	}
	n := strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(n, "/") || (len(n) > 1 && n[1] == ':') {
		return "", errors.New("the name is an absolute path")
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return "", errors.New("the name leaves the archive (..)")
		}
	}
	return strings.TrimPrefix(path.Clean("/"+n), "/"), nil
}

func prefix(outer string) string {
	if outer == "" {
		return ""
	}
	return outer + ": "
}

func clip(s string) string {
	if len(s) > 80 {
		return strings.ToValidUTF8(s[:80], "") + "..."
	}
	return s
}
