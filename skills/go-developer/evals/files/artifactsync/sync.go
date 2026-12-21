// Package artifactsync mirrors build artifacts from a remote registry into a local cache directory.
package artifactsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

// ErrChecksumMismatch is returned when a downloaded artifact does not match its published checksum.
var ErrChecksumMismatch = errors.New("checksum mismatch")

// Downloader fetches an artifact body and its published sha256.
type Downloader interface {
	Download(ctx context.Context, path string) ([]byte, string, error)
}

// SyncArtifact downloads path into dir, retrying once when the checksum does not match.
func SyncArtifact(ctx context.Context, d Downloader, dir, path string) error {
	err := fetchAndVerify(ctx, d, dir, path)
	if errors.Is(err, ErrChecksumMismatch) {
		slog.Warn("checksum mismatch, retrying", "path", path)
		err = fetchAndVerify(ctx, d, dir, path)
	}
	if err != nil {
		return fmt.Errorf("syncing %s: %w", path, err)
	}
	return nil
}

func fetchAndVerify(ctx context.Context, d Downloader, dir, path string) error {
	body, sum, err := d.Download(ctx, path)
	if err != nil {
		slog.Error("download failed", "path", path, "error", err)
		return fmt.Errorf("downloading %s: %w", path, err)
	}

	if err := verify(body, sum); err != nil {
		return fmt.Errorf("verifying %s: %v", path, err)
	}

	dest := filepath.Join(dir, filepath.Base(path))
	if err := os.WriteFile(dest, body, 0o644); err != nil {
		return fmt.Errorf("syncing %s: writing %s: %w", path, dest, err)
	} else {
		return nil
	}
}

func verify(body []byte, want string) error {
	got := sha256.Sum256(body)
	if hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("%w: want %s, got %x", ErrChecksumMismatch, want, got)
	}
	return nil
}
