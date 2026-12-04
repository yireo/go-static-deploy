package deploy

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/yireo/go-static-deploy/internal/magento"
)

func TestAddBrotliFiles(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
			root := t.TempDir()
			d := &Deployer{env: &magento.Env{Root: root}, opts: Options{AddBrotliFiles: enabled, Jobs: 2}}
			p := &Package{Area: "frontend", Theme: &magento.Theme{Code: "Test/theme"}, Locale: "en_US"}
			dir, _ := d.packageDirs(p)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			data := bytes.Repeat([]byte("static content\n"), 100)
			for _, name := range []string{"foobar.js", "styles.min.css", "bundle.js", "sri-hashes.json", "empty", "image.png"} {
				content := data
				if name == "empty" {
					content = nil
				}
				if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			source := filepath.Join(root, "source.js")
			if err := os.WriteFile(source, data, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(source, filepath.Join(dir, "linked.js")); err != nil {
				t.Fatal(err)
			}
			locale := &Package{Area: p.Area, Theme: p.Theme, Locale: "nl_NL"}
			localeDir, _ := d.packageDirs(locale)
			if err := os.Symlink("en_US", localeDir); err != nil {
				t.Fatal(err)
			}
			areaSRI := filepath.Join(root, "pub", "static", "frontend", sriFile)
			if err := os.WriteFile(areaSRI, data, 0o644); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := d.AddBrotliFiles([][]*Package{{p, locale}}); err != nil {
					t.Fatal(err)
				}
			}
			files := []string{areaSRI, filepath.Join(localeDir, "foobar.js")}
			for _, name := range []string{"foobar.js", "styles.min.css", "bundle.js", "sri-hashes.json", "empty", "image.png", "linked.js"} {
				files = append(files, filepath.Join(dir, name))
			}
			for _, file := range files {
				compressed, err := os.ReadFile(file + ".br")
				if !enabled {
					if !os.IsNotExist(err) {
						t.Fatalf("unexpected Brotli companion: %s (%v)", file, err)
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(brotli.NewReader(bytes.NewReader(compressed)))
				if err != nil {
					t.Fatal(err)
				}
				want, err := os.ReadFile(file)
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("round trip failed for %s: %v", file, err)
				}
				var best bytes.Buffer
				w := brotli.NewWriterLevel(&best, brotli.BestCompression)
				if _, err := w.Write(want); err != nil {
					t.Fatal(err)
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(compressed, best.Bytes()) {
					t.Fatalf("%s was not compressed at maximum quality", file)
				}
				if _, err := os.Stat(file + ".br.br"); !os.IsNotExist(err) {
					t.Fatalf("recursive compression: %s", file)
				}
			}
			if _, err := os.Stat(source + ".br"); !os.IsNotExist(err) {
				t.Fatal("compressed file was written into the source tree")
			}
		})
	}
}

func TestAddBrotliFilesReportsMissingPackage(t *testing.T) {
	d := &Deployer{env: &magento.Env{Root: t.TempDir()}, opts: Options{AddBrotliFiles: true}}
	p := &Package{Area: "frontend", Theme: &magento.Theme{Code: "Test/theme"}, Locale: "en_US"}
	if err := d.AddBrotliFiles([][]*Package{{p}}); err == nil {
		t.Fatal("expected an error for missing deployment output")
	}
}

func TestWriteBrotliFileFailureLeavesNoTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "asset.js")
	if err := os.WriteFile(file, []byte("asset"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A directory at the destination prevents publishing the compressed file.
	if err := os.Mkdir(file+".br", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeBrotliFile(file); err == nil {
		t.Fatal("expected a publication error")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("temporary files were left behind: %v", entries)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "asset" {
		t.Fatalf("original asset changed: %q, %v", data, err)
	}
}
