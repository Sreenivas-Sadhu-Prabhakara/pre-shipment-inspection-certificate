package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// maxReportBytes caps one uploaded test report.
const maxReportBytes = 20 << 20 // 20 MiB

var shaName = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Blobs keeps uploaded test reports as files named by their SHA-256, in a
// folder beside the data file. A report is written and flushed before the
// data file names it, so the data file never points at a file that is not
// there. Every read re-hashes the file: a report damaged on disk is refused
// out loud, never handed back as if it were the one uploaded.
type Blobs struct{ dir string }

// Put stores the upload and returns its hash and size.
func (b *Blobs) Put(r io.Reader) (string, int64, error) {
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return "", 0, fmt.Errorf("could not create %s: %w", b.dir, err)
	}
	tmp, err := os.CreateTemp(b.dir, "upload-*")
	if err != nil {
		return "", 0, fmt.Errorf("could not write in %s: %w", b.dir, err)
	}
	defer os.Remove(tmp.Name()) // harmless once renamed
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(r, maxReportBytes+1))
	if err == nil && n > maxReportBytes {
		err = fmt.Errorf("the file is larger than %d MiB", maxReportBytes>>20)
	}
	if err == nil && n == 0 {
		err = errors.New("the file is empty")
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", 0, err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	if err := os.Rename(tmp.Name(), filepath.Join(b.dir, sum)); err != nil {
		return "", 0, fmt.Errorf("could not store the report: %w", err)
	}
	return sum, n, nil
}

// Get reads a stored report and checks it still has the hash it was stored under.
func (b *Blobs) Get(sum string) ([]byte, error) {
	if !shaName.MatchString(sum) {
		return nil, errors.New("not a report hash")
	}
	raw, err := os.ReadFile(filepath.Join(b.dir, sum))
	if err != nil {
		return nil, fmt.Errorf("the stored report is missing from %s: restore the folder from your backup", b.dir)
	}
	got := sha256.Sum256(raw)
	if hex.EncodeToString(got[:]) != sum {
		return nil, fmt.Errorf("the stored report in %s has changed since it was uploaded (its SHA-256 no longer matches): restore it from your backup or upload it again", b.dir)
	}
	return raw, nil
}

// Remove deletes a stored report no file uses any more.
func (b *Blobs) Remove(sum string) {
	if shaName.MatchString(sum) {
		_ = os.Remove(filepath.Join(b.dir, sum))
	}
}
