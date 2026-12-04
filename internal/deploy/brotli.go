package deploy

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
)

// AddBrotliFiles creates maximum-quality compressed companions after all assets,
// including dispatched packages and SRI metadata, have been finalized.
func (d *Deployer) AddBrotliFiles(groups [][]*Package) error {
	if !d.opts.AddBrotliFiles {
		return nil
	}
	var files []string
	seen := map[string]bool{}
	areas := map[string]bool{}
	for _, group := range groups {
		for _, p := range group {
			areas[p.Area] = true
			dir, _ := d.packageDirs(p)
			// Locale symlinks share their companions with the real package.
			dir, err := filepath.EvalSymlinks(dir)
			if err != nil {
				return fmt.Errorf("Brotli package %s: %w", p.Path(), err)
			}
			if seen[dir] {
				continue
			}
			seen[dir] = true
			err = filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() || strings.HasSuffix(file, ".br") {
					return nil
				}
				info, err := os.Stat(file)
				if err != nil {
					return err
				}
				if info.Mode().IsRegular() {
					files = append(files, file)
				}
				return nil
			})
			if err != nil {
				return fmt.Errorf("Brotli package %s: %w", p.Path(), err)
			}
		}
	}
	for area := range areas {
		file := filepath.Join(d.env.Root, "pub", "static", area, sriFile)
		if _, err := os.Stat(file); err == nil {
			files = append(files, file)
		} else if !os.IsNotExist(err) {
			return err
		}
	}

	jobs := make(chan string)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs []error
	for range max(1, d.opts.Jobs) {
		wg.Go(func() {
			for file := range jobs {
				if err := writeBrotliFile(file); err != nil {
					mu.Lock()
					errs = append(errs, fmt.Errorf("Brotli %s: %w", file, err))
					mu.Unlock()
				}
			}
		})
	}
	for _, file := range files {
		jobs <- file
	}
	close(jobs)
	wg.Wait()
	return errors.Join(errs...)
}

func writeBrotliFile(file string) error {
	src, err := os.Open(file)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(filepath.Dir(file), ".brotli-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	w := brotli.NewWriterLevel(tmp, brotli.BestCompression)
	_, copyErr := io.Copy(w, src)
	compressErr := w.Close()
	modeErr := tmp.Chmod(0o644)
	closeErr := tmp.Close()
	if err := errors.Join(copyErr, compressErr, modeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file+".br")
}
