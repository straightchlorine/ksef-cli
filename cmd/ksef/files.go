package main

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// sameFile says whether two paths lead to one file, through links too. A path
// that does not exist is no file at all.
func sameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// upoPathOf is where the receipt of an invoice file is saved. A file there
// marks the invoice as sent. invoicePath should end in .xml; otherwise .upo.xml
// is appended.
func upoPathOf(invoicePath string) string {
	return strings.TrimSuffix(invoicePath, ".xml") + ".upo.xml"
}

// invoicePathOf is the invoice file a receipt file belongs to, and whether the
// name is that of a receipt at all. It undoes upoPathOf for an invoice named
// FILE.xml.
func invoicePathOf(upoPath string) (string, bool) {
	base, ok := strings.CutSuffix(upoPath, ".upo.xml")
	if !ok {
		return "", false
	}

	return base + ".xml", true
}

// invoiceFile is an invoice read from a file: its bytes, as they were checked
// and are sent, and its head.
type invoiceFile struct {
	Path string
	XML  []byte
	Head *fa3.Head
}

// readInvoice reads an invoice file and its head, and refuses a file that is no
// FA invoice.
func readInvoice(path string) (invoiceFile, error) {
	xml, err := os.ReadFile(path)
	if err != nil {
		return invoiceFile{}, err
	}

	head, err := fa3.ParseHead(xml)
	if err != nil {
		return invoiceFile{}, fmt.Errorf("%s: %w", path, err)
	}

	return invoiceFile{Path: path, XML: xml, Head: head}, nil
}

// receiptOf returns the receipt file beside an invoice file, and whether it
// exists: a receipt there marks the invoice as sent.
func receiptOf(invoicePath string) (upo string, sent bool) {
	upo = upoPathOf(invoicePath)
	_, err := os.Stat(upo)

	return upo, err == nil
}

// alreadySent returns an error when the receipt of invoicePath exists.
func alreadySent(invoicePath string) error {
	if upo, sent := receiptOf(invoicePath); sent {
		return fmt.Errorf("%s exists - this invoice looks already sent", upo)
	}

	return nil
}

// writeNew creates path with mode 0644 and writes data into it. It never
// replaces a file and leaves none behind when it fails, so a half-written
// receipt cannot mark an invoice as sent.
func writeNew(path string, data []byte) error {
	return writeNewMode(path, data, 0o644)
}

// writeNewMode is writeNew with the mode of the new file. The data goes to a
// temporary file in the same directory first and is linked to path once it is
// on disk: the link fails if path exists, and path never shows half the data,
// even when the process is killed. A filesystem without links gets an
// exclusive create instead.
func writeNewMode(path string, data []byte, perm os.FileMode) error {
	tmp, err := writeTemp(path, data, perm)
	if err != nil {
		return namePath(err, path)
	}
	defer func() { _ = os.Remove(tmp) }() // the name of the temporary file is not needed any more

	err = os.Link(tmp, path)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}

	return writeExclusive(path, data, perm)
}

// writeExclusive creates path, writes data and removes the file when that
// fails.
func writeExclusive(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}

	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path) // the write error is the one to report
		return err
	}

	return nil
}

// replaceFile makes path hold data in one step, by renaming a temporary file
// over it: a reader sees the old file or the new one, never half of it. The
// file keeps the mode of the one it replaces; perm is for a new file.
func replaceFile(path string, data []byte, perm os.FileMode) error {
	old, statErr := os.Stat(path)
	if statErr == nil {
		perm = old.Mode().Perm()
	}

	tmp, err := writeTemp(path, data, perm)
	if err != nil {
		return namePath(err, path)
	}

	// the umask must not narrow the mode the file had
	if statErr == nil {
		err = os.Chmod(tmp, perm)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp) // the first error is the one to report
		return err
	}

	return nil
}

// writeTemp writes data to a new hidden file beside path, flushes it to disk
// and returns its name. It removes the file when anything fails.
func writeTemp(path string, data []byte, perm os.FileMode) (string, error) {
	dir, base := filepath.Split(path)

	for {
		tmp := dir + "." + base + "." + strconv.FormatUint(rand.Uint64(), 36) + ".tmp"

		f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}

		_, err = f.Write(data)
		if err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(tmp) // the write error is the one to report
			return "", err
		}

		return tmp, nil
	}
}

// namePath makes a path error name path instead of the temporary file that
// failed, which the user never asked for.
func namePath(err error, path string) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		pathErr.Path = path
	}

	return err
}
