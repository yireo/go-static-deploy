package deploy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModuleLessImportsSharedThemeAndLibraryFiles(t *testing.T) {
	d, root := newFixtureDeployer(t)
	writeFixture(t, root, map[string]string{
		"modules/catalog/view/frontend/web/css/email.less":             "@import 'source/lib/_lib.less';\n@import 'source/_theme.less';\n@import 'source/_variables.less';\n.email { .lib(); color: @theme-color; background: @module-color; }",
		"lib/web/css/source/lib/_lib.less":                             ".lib() { display: block; }",
		"themes/parent/web/css/styles.less":                            "@import 'source/lib/_lib.less';\n.a { .lib(); }",
		"themes/parent/web/css/source/_theme.less":                     "@theme-color: red;",
		"themes/parent/web/css/source/_variables.less":                 "@module-color: yellow;",
		"modules/catalog/view/frontend/web/css/source/_variables.less": "@module-color: blue;",
	})
	d.opts.LessCompiler = LessCompilerGo
	d.opts.StrictLess = true
	d.opts.NoTranslations, d.opts.NoJsBundle, d.opts.NoSRI = true, true, true
	p := newPackage(d, "frontend", d.env.Theme("frontend", "Vendor/child"), "en_US")

	result := d.deployPackage(p, nil, nil)
	if len(result.Errors) != 0 || len(result.LessErrors) != 0 {
		t.Fatalf("deploying module email CSS: errors %v, LESS errors %v", result.Errors, result.LessErrors)
	}
	css, err := os.ReadFile(filepath.Join(root, "pub/static", p.Path(), "Vendor_Catalog/css/email.css"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"display:block", "color:red", "background:blue"} {
		if !strings.Contains(string(css), want) {
			t.Errorf("email CSS %q is missing %q", css, want)
		}
	}
}

func TestLessCompileErrorDoesNotFailDeployment(t *testing.T) {
	for _, strict := range []bool{false, true} {
		d, root := newFixtureDeployer(t)
		writeFixture(t, root, map[string]string{
			"modules/catalog/view/frontend/web/css/email.less": "@import 'source/lib/_missing.less';\n.e { .lib(); }\n",
		})
		d.opts.LessCompiler = LessCompilerGo
		d.opts.StrictLess = strict
		d.opts.NoTranslations, d.opts.NoJsBundle, d.opts.NoSRI = true, true, true
		p := newPackage(d, "frontend", d.env.Theme("frontend", "Vendor/child"), "en_US")

		r := d.deployPackage(p, nil, nil)
		if !strings.Contains(strings.Join(r.LessErrors, "\n"), "css/email.less") {
			t.Fatalf("strict=%v: want a LESS error for email.less, got %q (errors %q)", strict, r.LessErrors, r.Errors)
		}
		if got := len(r.Errors) > 0; got != strict {
			t.Fatalf("strict=%v: errors %q", strict, r.Errors)
		}
	}
}
