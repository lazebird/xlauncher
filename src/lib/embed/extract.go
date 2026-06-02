package embed

import (
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ExtractGZ decompresses a gzip file from src and writes the result to dst.
// dst is treated as a directory; the output filename is the basename of dst.
// The resulting file is made executable (0755).
func ExtractGZ(src io.Reader, dst string) error {
	if err := os.MkdirAll(dst, 0755); err != nil {
		return fmt.Errorf("create dir %s: %w", dst, err)
	}

	gr, err := gzip.NewReader(src)
	if err != nil {
		return fmt.Errorf("gzip reader: %w", err)
	}
	defer gr.Close()

	outPath := filepath.Join(dst, "extracted")
	out, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", outPath, err)
	}
	defer out.Close()

	if _, err := io.Copy(out, gr); err != nil {
		return fmt.Errorf("extract to %s: %w", outPath, err)
	}

	if err := os.Chmod(outPath, 0755); err != nil {
		return fmt.Errorf("chmod %s: %w", outPath, err)
	}

	return nil
}
