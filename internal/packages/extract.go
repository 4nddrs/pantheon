package packages

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/4nddrs/pantheon/internal/security"
)

// extractTarGz unpacks an archive into dest without trusting a single path in it.
//
// Everything unusual is a hard error rather than something to sanitise: the
// authoring tool produces plain files and directories, so anything else is either
// a bug or an attack.
func extractTarGz(r io.Reader, dest string, limits Limits) error {
	if limits.MaxFiles <= 0 {
		limits = DefaultLimits()
	}

	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("not a gzip stream: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	seen := make(map[string]bool)
	var total int64
	var files int

	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("reading archive: %w", err)
		}

		name := strings.TrimSuffix(header.Name, "/")
		if name == "" || name == "." {
			continue
		}
		if err := security.ValidateRelativePath(name); err != nil {
			return fmt.Errorf("unsafe archive entry %q: %w", header.Name, err)
		}
		if seen[name] {
			// Two entries claiming the same path is the classic way to smuggle a
			// different file past a scanner that reads only the first.
			return fmt.Errorf("duplicate archive entry %q", name)
		}
		seen[name] = true

		files++
		if files > limits.MaxFiles {
			return fmt.Errorf("archive contains more than %d entries", limits.MaxFiles)
		}

		target := filepath.Join(dest, filepath.FromSlash(name))
		if !security.IsContained(dest, target) {
			return fmt.Errorf("archive entry %q escapes the destination", header.Name)
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}

		case tar.TypeReg:
			if header.Size < 0 {
				return fmt.Errorf("archive entry %q has a negative size", name)
			}
			total += header.Size
			if total > limits.MaxExtractedBytes {
				return fmt.Errorf("archive expands beyond %d bytes", limits.MaxExtractedBytes)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if header.FileInfo().Mode()&0o111 != 0 {
				mode = 0o755
			}
			if err := writeEntry(target, tr, header.Size, mode); err != nil {
				return err
			}

		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("archive entry %q is a link; links are not allowed in a package", name)

		case tar.TypeXGlobalHeader, tar.TypeXHeader:
			// Metadata only; nothing to extract.

		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			return fmt.Errorf("archive entry %q is a special file; only regular files and directories are allowed", name)

		default:
			return fmt.Errorf("archive entry %q has an unsupported type", name)
		}
	}

	if total == 0 && files == 0 {
		return errors.New("archive is empty")
	}
	return nil
}

// writeEntry copies exactly size bytes, so a header that lies about its length
// cannot make us read into the next entry.
func writeEntry(target string, src io.Reader, size int64, mode os.FileMode) error {
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()

	written, err := io.CopyN(out, src, size)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if written != size {
		return fmt.Errorf("archive entry is truncated: wrote %d of %d bytes", written, size)
	}
	return nil
}
