// Command go-static-deploy is a fast replacement for bin/magento setup:static-content:deploy
// that supports both Hyvä and Luma based themes.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	flag "github.com/spf13/pflag"

	"github.com/yireo/go-static-deploy/internal/deploy"
	"github.com/yireo/go-static-deploy/internal/magento"
	"github.com/yireo/go-static-deploy/internal/phpbridge"
)

var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	var (
		root, strategy, phpBinary, symlinkMode, mode string
		htmlMinify                                   string
		opts                                         deploy.Options
		force, withDB, lumaDispatch, noHTMLMinify    bool
		showVersion                                  bool
	)

	flag.StringVarP(&root, "root", "r", ".", "Path to the Magento root directory")
	flag.StringArrayVarP(&opts.Areas, "area", "a", nil, "Generate files only for the specified areas (repeatable, default: all)")
	flag.StringArrayVar(&opts.ExcludeAreas, "exclude-area", nil, "Do not generate files for the specified areas (repeatable)")
	flag.StringArrayVarP(&opts.Themes, "theme", "t", nil, "Generate static view files only for the specified themes (repeatable, default: all)")
	flag.StringArrayVar(&opts.ExcludeThemes, "exclude-theme", nil, "Do not generate files for the specified themes (repeatable)")
	flag.StringArrayVarP(&opts.Locales, "language", "l", nil, "Generate files only for the specified languages (repeatable)")
	flag.StringArrayVar(&opts.ExcludeLocales, "exclude-language", nil, "Do not generate files for the specified languages (repeatable)")
	flag.IntVarP(&opts.Jobs, "jobs", "j", 0, "Number of parallel jobs (0 = number of CPUs)")
	flag.StringVarP(&strategy, "strategy", "s", "quick", "Deployment strategy (only 'quick' is implemented)")
	flag.BoolVarP(&force, "force", "f", false, "Deploy files in any mode")
	flag.StringVar(&opts.ContentVersion, "content-version", "", "Custom version of static content")
	flag.BoolVar(&opts.RefreshVersion, "refresh-content-version-only", false, "Refresh the version of static content only")
	flag.BoolVar(&opts.NoJavascript, "no-javascript", false, "Do not deploy JavaScript files (also skips requirejs-config.js and js-translation.json)")
	flag.BoolVar(&opts.NoCSS, "no-css", false, "Do not deploy CSS files")
	flag.BoolVar(&opts.NoLess, "no-less", false, "Do not compile LESS files")
	flag.BoolVar(&opts.StrictLess, "strict-less", false, "Fail the deployment when a LESS file cannot be compiled (bin/magento only logs these errors)")
	flag.BoolVar(&opts.NoJsBundle, "no-js-bundle", false, "Do not create JavaScript bundles")
	flag.StringVar(&htmlMinify, "html-minify", deploy.HTMLMinifyAuto, "Minify PHTML templates into var/view_preprocessed: 'auto' (production mode with dev/template/minify_html enabled, or not known without --with-db), 'on' or 'off'")
	flag.StringVar(&opts.HTMLMinifier, "html-minifier", deploy.HTMLMinifierPHP, "PHTML template minifier: 'php' (Magento's own minifier) or 'go' (built-in port, experimental)")
	flag.BoolVar(&noHTMLMinify, "no-html-minify", false, "Do not minify PHTML templates (same as --html-minify=off)")
	flag.BoolVar(&opts.NoTranslations, "no-translations", false, "Do not generate js-translation.json")
	flag.BoolVar(&opts.NoSRI, "no-sri", false, "Do not generate sri-hashes.json")
	flag.BoolVar(&opts.AddBrotliFiles, "add-brotli-files", false, "Generate .br companions for deployed assets using maximum Brotli compression")
	flag.BoolVarP(&opts.Verbose, "verbose", "v", false, "Verbose output")
	flag.StringVar(&phpBinary, "php", "php", "Path to the PHP binary")
	flag.BoolVar(&withDB, "with-db", false, "Also read dev/* configuration and translations from the database")
	flag.StringVar(&symlinkMode, "symlink", "", "Use symlinks instead of copies: 'file', 'locale' or 'locale-contained'")
	flag.StringVar(&mode, "mode", "", "Override the Magento mode from app/etc/env.php (developer, default, production)")
	flag.StringVar(&opts.LessCompiler, "less-compiler", deploy.LessCompilerAuto, "LESS compiler: 'auto' (php when installed, otherwise go), 'php' (wikimedia/less.php, like Magento) or 'go' (built-in less.go, experimental)")
	flag.BoolVar(&lumaDispatch, "luma-dispatch", false, "Dispatch non-Hyvä themes to bin/magento setup:static-content:deploy")
	flag.BoolVar(&showVersion, "version", false, "Show the version")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] [languages...]\n\n", filepath.Base(os.Args[0]))
		fmt.Fprintf(os.Stderr, "Deploys static view files of Hyvä and Luma themes (compatible with bin/magento setup:static-content:deploy)\n\nOptions:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if showVersion {
		fmt.Println(version)
		return 0
	}

	switch symlinkMode {
	case deploy.SymlinkNone, deploy.SymlinkFile, deploy.SymlinkLocale, deploy.SymlinkLocaleContained:
	default:
		fmt.Fprintf(os.Stderr, "Error: --symlink must be 'file', 'locale' or 'locale-contained', got '%s'\n", symlinkMode)
		return 1
	}
	switch opts.LessCompiler {
	case deploy.LessCompilerAuto, deploy.LessCompilerGo, deploy.LessCompilerPHP:
	default:
		fmt.Fprintf(os.Stderr, "Error: --less-compiler must be 'auto', 'go' or 'php', got '%s'\n", opts.LessCompiler)
		return 1
	}
	if noHTMLMinify {
		htmlMinify = deploy.HTMLMinifyOff
	}
	switch htmlMinify {
	case deploy.HTMLMinifyAuto, deploy.HTMLMinifyOn, deploy.HTMLMinifyOff:
	default:
		fmt.Fprintf(os.Stderr, "Error: --html-minify must be 'auto', 'on' or 'off', got '%s'\n", htmlMinify)
		return 1
	}
	switch opts.HTMLMinifier {
	case deploy.HTMLMinifierPHP, deploy.HTMLMinifierGo:
	default:
		fmt.Fprintf(os.Stderr, "Error: --html-minifier must be 'php' or 'go', got '%s'\n", opts.HTMLMinifier)
		return 1
	}
	if strategy != "quick" {
		fmt.Fprintf(os.Stderr, "Warning: strategy %q is not implemented, using 'quick'\n", strategy)
	}
	opts.SymlinkMode = symlinkMode
	opts.Mode = mode
	opts.Locales = append(opts.Locales, flag.Args()...)
	if opts.Jobs <= 0 {
		opts.Jobs = runtime.NumCPU()
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	if _, err := os.Stat(filepath.Join(absRoot, "app", "etc", "config.php")); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s does not look like a Magento root (app/etc/config.php not found)\n", absRoot)
		return 1
	}

	start := time.Now()
	bridge, err := phpbridge.New(phpBinary, absRoot, withDB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	defer bridge.Cleanup()

	env, err := magento.Load(bridge)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	for _, w := range env.Warnings {
		fmt.Fprintf(os.Stderr, "Warning: %s\n", w)
	}
	effectiveMode := env.Mode
	if mode != "" {
		effectiveMode = mode
	}
	if effectiveMode != "production" && !force {
		fmt.Fprintf(os.Stderr, "Error: deploying static content is applicable only for production mode (current mode: %s). Use -f to force.\n", effectiveMode)
		return 1
	}
	lessCompiler, lessWarning, lessNotice := deploy.ResolveLessCompiler(opts.LessCompiler, effectiveMode, env.HasLessPHP, env.LessSourceMaps)
	opts.LessCompiler = lessCompiler
	if !opts.NoLess && !opts.NoCSS {
		if lessWarning != "" {
			fmt.Fprintf(os.Stderr, "Warning: %s\n", lessWarning)
		}
		if lessNotice != "" && opts.Verbose {
			fmt.Fprintf(os.Stderr, "Notice: %s\n", lessNotice)
		}
	}

	pool := bridge.NewPool(opts.Jobs)
	defer pool.Close()

	out := os.Stdout
	d := deploy.New(env, pool, withDB, opts, out)

	if opts.Verbose {
		fmt.Fprintf(out, "go-static-deploy %s\n", version)
		fmt.Fprintf(out, "Root: %s\nMode: %s\nPHP: %s (%s)\nJobs: %d\n", absRoot, effectiveMode, phpBinary, env.PHPVersion, opts.Jobs)
		fmt.Fprintf(out, "LESS compiler: %s\n", opts.LessCompiler)
		if symlinkMode != "" {
			fmt.Fprintf(out, "Symlink mode: %s\n", symlinkMode)
		}
		fmt.Fprintln(out)
	}

	contentVersion := d.ResolveVersion()
	if opts.RefreshVersion {
		if err := d.WriteVersion(contentVersion); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing deployed_version.txt: %v\n", err)
			return 1
		}
		fmt.Fprintf(out, "New content version: %s\n", contentVersion)
		return 0
	}
	opts.ContentVersion = contentVersion

	groups, err := d.Packages()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	var goGroups [][]*deploy.Package
	var dispatch []*deploy.Package
	for _, group := range groups {
		theme := group[0].Theme
		hyva := theme.IsHyva()
		if opts.Verbose {
			kind := "Luma"
			if hyva {
				kind = "Hyvä"
			}
			fmt.Fprintf(out, "🎨 %s detected as %s theme\n", theme.FullPath(), kind)
		}
		if !hyva && lumaDispatch {
			dispatch = append(dispatch, group...)
			continue
		}
		goGroups = append(goGroups, group)
	}
	if opts.Verbose {
		fmt.Fprintln(out)
	}

	exitCode := 0
	var results []deploy.Result
	if len(goGroups) > 0 {
		results = d.Run(goGroups)
		if printSummary(out, results, time.Since(start), opts.Verbose) {
			exitCode = 1
		}
	}

	if deploy.ShouldMinifyHTML(htmlMinify, effectiveMode, env.Config, withDB) {
		minifyStart := time.Now()
		count, err := d.MinifyTemplates()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error minifying PHTML templates: %v\n", err)
			exitCode = 1
		}
		fmt.Fprintf(out, "Minified %d PHTML templates (%s minifier) in %.2fs\n", count, opts.HTMLMinifier, time.Since(minifyStart).Seconds())
	}

	if len(dispatch) > 0 {
		if err := dispatchToMagento(absRoot, phpBinary, dispatch, opts, contentVersion, out); err != nil {
			fmt.Fprintf(os.Stderr, "Error deploying themes with bin/magento: %v\n", err)
			exitCode = 1
		}
	}

	// After bin/magento (--luma-dispatch): it removes the hashes of all areas when it starts
	if err := d.WriteSRIHashes(); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing sri-hashes.json: %v\n", err)
		exitCode = 1
	}

	// Compress finalized output, including assets written by bin/magento.
	if err := d.AddBrotliFiles(groups); err != nil {
		fmt.Fprintf(os.Stderr, "Error generating Brotli files: %v\n", err)
		exitCode = 1
	}

	// Only publish the new version once all assets and their companions are in place
	if exitCode == 0 {
		if err := d.WriteVersion(contentVersion); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing deployed_version.txt: %v\n", err)
			exitCode = 1
		}
	}

	return exitCode
}

func printSummary(out *os.File, results []deploy.Result, total time.Duration, verbose bool) bool {
	hasErrors := false
	var files int64
	fmt.Fprintln(out)
	for _, r := range results {
		files += r.Files
		if len(r.Errors) > 0 {
			hasErrors = true
			fmt.Fprintf(out, "✗ %s\n", r.Package)
			for _, e := range r.Errors {
				fmt.Fprintf(out, "    %s\n", e)
			}
		} else if len(r.LessErrors) > 0 {
			fmt.Fprintf(out, "⚠ %s\n", r.Package)
			for _, e := range r.LessErrors {
				fmt.Fprintf(out, "    %s\n", e)
			}
		}
		if verbose {
			for _, w := range r.Warnings {
				fmt.Fprintf(out, "  ⚠ %s: %s\n", r.Package, w)
			}
		}
	}
	fmt.Fprintf(out, "Deployed %d packages, %d files in %.2fs\n", len(results), files, total.Seconds())
	return hasErrors
}

func dispatchToMagento(root, php string, packages []*deploy.Package, opts deploy.Options, contentVersion string, out *os.File) error {
	args := []string{"bin/magento", "setup:static-content:deploy", "-f", "--content-version=" + contentVersion, "--no-html-minify"}
	var areas, themes, locales []string
	for _, p := range packages {
		if !slices.Contains(areas, p.Area) {
			areas = append(areas, p.Area)
		}
		if !slices.Contains(themes, p.Theme.Code) {
			themes = append(themes, p.Theme.Code)
		}
		if !slices.Contains(locales, p.Locale) {
			locales = append(locales, p.Locale)
		}
	}
	for _, a := range areas {
		args = append(args, "--area="+a)
	}
	for _, t := range themes {
		args = append(args, "--theme="+t)
	}
	for flagName, enabled := range map[string]bool{
		"--no-javascript": opts.NoJavascript,
		"--no-css":        opts.NoCSS,
		"--no-less":       opts.NoLess,
		"--no-js-bundle":  opts.NoJsBundle,
	} {
		if enabled {
			args = append(args, flagName)
		}
	}
	args = append(args, fmt.Sprintf("--jobs=%d", opts.Jobs))
	args = append(args, locales...)
	fmt.Fprintf(out, "Executing: %s %s\n", php, strings.Join(args, " "))
	cmd := exec.Command(php, args...)
	cmd.Dir = root
	cmd.Stdout = out
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
