//go:build mage

// Mage build targets for Wapty.
package main

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
	"github.com/magefile/mage/target"
)

const (
	binDir = "bin"
	uiDir  = "ui/web-client"
	e2eDir = "e2e"

	sqlcPkg         = "github.com/sqlc-dev/sqlc/cmd/sqlc@latest"
	golangciLintPkg = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"
)

// Default is the target executed when `go tool mage` is run without arguments.
var Default = Build

// Aliases maps shorthand target names to their underlying Mage targets.
var Aliases = map[string]any{
	"test": Test.All,
}

// Test groups the Go, Web UI, and browser E2E test suites.
type Test mg.Namespace

// Generate regenerates sqlc Go code from SQL schemas and queries.
func Generate() error {
	return runTool("SQLC", "sqlc", sqlcPkg, "generate")
}

// UI installs Web UI dependencies if needed and builds the embedded Web UI bundle.
func UI() error {
	mg.Deps(uiDeps)
	return sh.RunV("npm", "--prefix", uiDir, "run", "build")
}

// Build builds the Web UI bundle if needed and compiles the wapty binary into ./bin/wapty.
func Build() error {
	mg.Deps(ensureUI)
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		return err
	}
	return sh.RunV(mg.GoCmd(), "build", "-o", binDir+string(os.PathSeparator), "./cmd/wapty")
}

// Install builds the Web UI bundle if needed and installs wapty into GOBIN / GOPATH/bin.
func Install() error {
	mg.Deps(ensureUI)
	return sh.RunV(mg.GoCmd(), "install", "./cmd/wapty")
}

// Lint runs golangci-lint across the repository.
func Lint() error {
	mg.Deps(ensureUI)
	return runTool("GOLANGCI_LINT", "golangci-lint", golangciLintPkg, "run")
}

// Go runs Go unit and integration tests with -race followed by go vet.
func (Test) Go() error {
	mg.Deps(ensureUI)
	if err := sh.RunV(mg.GoCmd(), "test", "-count=1", "-race", "./..."); err != nil {
		return err
	}
	return sh.RunV(mg.GoCmd(), "vet", "./...")
}

// UI installs Web UI dependencies if needed and runs the Lit component and accessibility tests.
func (Test) UI() error {
	mg.Deps(uiDeps)
	return sh.RunV("npm", "--prefix", uiDir, "test")
}

// E2e builds the Web UI if needed, installs Playwright E2E dependencies and Chrome if needed, and runs the E2E suite.
func (Test) E2e() error {
	mg.SerialDeps(ensureUI, e2eDeps)
	return sh.RunV("npm", "--prefix", e2eDir, "test")
}

// All runs the Go, Web UI, and Playwright E2E test suites in order.
func (Test) All() {
	mg.SerialDeps(Test.Go, Test.UI, Test.E2e)
}

func ensureUI() error {
	mg.Deps(uiDeps)
	stale, err := target.Dir(
		filepath.Join(uiDir, "dist", "index.html"),
		filepath.Join(uiDir, "src"),
		filepath.Join(uiDir, "index.html"),
		filepath.Join(uiDir, "package.json"),
		filepath.Join(uiDir, "package-lock.json"),
		filepath.Join(uiDir, "rollup.config.js"),
		filepath.Join(uiDir, "tsconfig.json"),
	)
	if err != nil {
		return err
	}
	if !stale {
		return nil
	}
	return UI()
}

func uiDeps() error {
	_, err := npmCI(uiDir)
	return err
}

func e2eDeps() error {
	installed, err := npmCI(e2eDir)
	if err != nil {
		return err
	}
	if installed || !hasSystemChrome() {
		return sh.RunV("npx", "--prefix", e2eDir, "playwright", "install", "chrome")
	}
	return nil
}

func npmCI(dir string) (bool, error) {
	marker := filepath.Join(dir, "node_modules", ".package-lock.json")
	changed, err := target.Path(
		marker,
		filepath.Join(dir, "package.json"),
		filepath.Join(dir, "package-lock.json"),
	)
	if err != nil {
		return false, err
	}
	if !changed {
		return false, nil
	}
	if err := sh.RunV("npm", "--prefix", dir, "ci"); err != nil {
		return false, err
	}
	return true, nil
}

func hasSystemChrome() bool {
	candidates := []string{
		"google-chrome-stable",
		"google-chrome",
		"/opt/google/chrome/chrome",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	}
	for _, bin := range candidates {
		if _, err := exec.LookPath(bin); err == nil {
			return true
		}
	}
	return false
}

func runTool(envVar, binName, goRunPkg string, args ...string) error {
	if bin := resolveTool(envVar, binName); bin != "" {
		return sh.RunV(bin, args...)
	}
	goArgs := append([]string{"run", goRunPkg}, args...)
	return sh.RunV(mg.GoCmd(), goArgs...)
}

func resolveTool(envVar, binName string) string {
	if v := os.Getenv(envVar); v != "" {
		return v
	}
	if p, err := exec.LookPath(binName); err == nil {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidate := filepath.Join(home, "go", "bin", binName)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}
