package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"go-file/internal/buildinfo"
)

const requiredGoVersion = "go1.26.12"

type buildOptions struct {
	artifact string
	version  string
	revision string
	output   string
	goos     string
	goarch   string
	goamd64  string
	cgo      string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	options, err := parseBuildOptions(arguments)
	if err != nil {
		return err
	}
	if runtime.Version() != requiredGoVersion {
		return fmt.Errorf("build requires %s, got %s", requiredGoVersion, runtime.Version())
	}
	if err := validateBuildOptions(options, runtime.GOOS); err != nil {
		return err
	}
	if err := verifyGoCommandVersion(); err != nil {
		return err
	}
	if err := verifyRevision(options.revision); err != nil {
		return err
	}
	if err := verifyModules(options); err != nil {
		return err
	}

	if parent := filepath.Dir(options.output); parent != "." {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}

	command := exec.Command("go", buildArguments(options)...)
	command.Env = buildEnvironment(os.Environ(), options.goos, options.goarch, options.goamd64, options.cgo)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("go build: %w", err)
	}
	return nil
}

func parseBuildOptions(arguments []string) (buildOptions, error) {
	var options buildOptions
	flags := flag.NewFlagSet("buildartifact", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.artifact, "artifact", "", "formal artifact to build (go-file or backupartifact)")
	flags.StringVar(&options.version, "version", "", "v-prefixed semantic version to embed")
	flags.StringVar(&options.revision, "revision", "", "full lowercase source commit to embed")
	flags.StringVar(&options.output, "output", "", "artifact output path")
	flags.StringVar(&options.goos, "goos", "", "target GOOS")
	flags.StringVar(&options.goarch, "goarch", "", "target GOARCH")
	flags.StringVar(&options.goamd64, "goamd64", "", "target GOAMD64 level")
	flags.StringVar(&options.cgo, "cgo", "", "target CGO_ENABLED value (0 or 1)")
	if err := flags.Parse(arguments); err != nil {
		return buildOptions{}, fmt.Errorf("parse build arguments: %w", err)
	}
	if flags.NArg() != 0 {
		return buildOptions{}, errors.New("build does not accept positional arguments")
	}
	return options, nil
}

func validateBuildOptions(options buildOptions, hostGOOS string) error {
	if hostGOOS != "linux" {
		return fmt.Errorf("formal builds require a Linux builder, got runtime.GOOS=%s", hostGOOS)
	}
	if err := buildinfo.ValidateValues(options.version, options.revision); err != nil {
		return fmt.Errorf("invalid build metadata: %w", err)
	}
	if _, err := artifactPackage(options.artifact); err != nil {
		return err
	}
	if strings.TrimSpace(options.output) == "" {
		return errors.New("build output path is required")
	}
	if options.goos != "linux" {
		return fmt.Errorf("formal builds require goos=linux, got %q", options.goos)
	}
	if options.goarch != "amd64" {
		return fmt.Errorf("formal builds require goarch=amd64, got %q", options.goarch)
	}
	if options.goamd64 != "v1" {
		return fmt.Errorf("formal builds require goamd64=v1, got %q", options.goamd64)
	}
	if options.cgo != "1" {
		return fmt.Errorf("formal builds require cgo=1, got %q", options.cgo)
	}
	return nil
}

func verifyGoCommandVersion() error {
	command := exec.Command("go", "env", "GOVERSION")
	command.Env = buildEnvironment(os.Environ(), runtime.GOOS, runtime.GOARCH, "", "1")
	output, err := command.Output()
	if err != nil {
		return errors.New("cannot verify the artifact Go command version")
	}
	version := strings.TrimSpace(string(output))
	if version != requiredGoVersion {
		return fmt.Errorf("artifact Go command requires %s, got %s", requiredGoVersion, version)
	}
	return nil
}

func verifyModules(options buildOptions) error {
	command := exec.Command("go", "mod", "verify")
	command.Env = buildEnvironment(os.Environ(), options.goos, options.goarch, options.goamd64, options.cgo)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("module verification failed: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

func buildArguments(options buildOptions) []string {
	packageName, _ := artifactPackage(options.artifact)
	linkerFlags := []string{
		"-s",
		"-w",
		"-X=go-file/internal/buildinfo.Version=" + options.version,
		"-X=go-file/internal/buildinfo.Revision=" + options.revision,
	}
	arguments := []string{
		"build",
		"-buildvcs=false",
		"-mod=readonly",
		"-trimpath",
	}
	if options.goos == "linux" {
		arguments = append(arguments, "-buildmode=pie")
	}
	return append(arguments, "-ldflags="+strings.Join(linkerFlags, " "), "-o", options.output, packageName)
}

func artifactPackage(artifact string) (string, error) {
	switch artifact {
	case "go-file":
		return ".", nil
	case "backupartifact":
		return "./cmd/backupartifact", nil
	default:
		return "", fmt.Errorf("unknown formal artifact %q", artifact)
	}
}

func verifyRevision(expected string) error {
	workingDirectory, err := filepath.Abs(".")
	if err != nil {
		return errors.New("cannot resolve the build working directory")
	}
	gitEnvironment := cleanGitEnvironment(os.Environ())
	checkout := gitCommand(gitEnvironment, "rev-parse", "--is-inside-work-tree")
	output, err := checkout.Output()
	if err != nil || strings.TrimSpace(string(output)) != "true" {
		return errors.New("cannot bind revision to the current Git checkout")
	}
	root := gitCommand(gitEnvironment, "rev-parse", "--show-toplevel")
	output, err = root.Output()
	if err != nil {
		return errors.New("cannot resolve the Git checkout root")
	}
	checkoutRoot, err := filepath.Abs(strings.TrimSpace(string(output)))
	if err != nil || !samePath(workingDirectory, checkoutRoot) {
		return errors.New("build must run from the Git checkout root")
	}
	command := gitCommand(gitEnvironment, "rev-parse", "--verify", "HEAD")
	output, err = command.Output()
	if err != nil {
		return errors.New("cannot bind revision to the current Git checkout")
	}
	actual := strings.TrimSpace(string(output))
	if actual != expected {
		return fmt.Errorf("revision %s does not match checkout HEAD %s", expected, actual)
	}
	status := gitCommand(gitEnvironment, "status", "--porcelain", "--untracked-files=all")
	output, err = status.Output()
	if err != nil {
		return errors.New("cannot verify that the Git checkout is clean")
	}
	if len(output) != 0 {
		return errors.New("cannot bind revision to a dirty Git checkout")
	}
	ignored := gitCommand(gitEnvironment, "ls-files", "--others", "--ignored", "--exclude-standard", "-z")
	output, err = ignored.Output()
	if err != nil {
		return errors.New("cannot inspect ignored checkout inputs")
	}
	if len(output) != 0 {
		return errors.New("cannot bind revision to a checkout containing ignored files")
	}
	return nil
}

func buildEnvironment(current []string, goos, goarch, goamd64, cgo string) []string {
	environment := removeEnvironment(current,
		"AR", "CC", "CGO_CFLAGS", "CGO_CPPFLAGS", "CGO_CXXFLAGS", "CGO_FFLAGS", "CGO_LDFLAGS", "CXX", "FC", "GCCGO", "GO111MODULE", "GOAMD64", "GOARM", "GOARM64", "GOENV", "GOEXPERIMENT", "GOFIPS140", "GOFLAGS", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOROOT", "GOWASM", "GOWORK", "PKG_CONFIG",
	)
	if goarch == "amd64" && goamd64 == "" {
		goamd64 = "v1"
	}
	goarm64 := ""
	if goarch == "arm64" {
		goarm64 = "v8.0"
	}
	for name, value := range map[string]string{
		"GOOS":         goos,
		"GOARCH":       goarch,
		"GOAMD64":      goamd64,
		"GOARM64":      goarm64,
		"CGO_ENABLED":  cgo,
		"GO111MODULE":  "on",
		"GOENV":        "off",
		"GOEXPERIMENT": "",
		"GOFIPS140":    "off",
		"GOFLAGS":      "",
		"GONOPROXY":    "",
		"GONOSUMDB":    "",
		"GOPRIVATE":    "",
		"GOPROXY":      "https://proxy.golang.org",
		"GOSUMDB":      "sum.golang.org",
		"GOTOOLCHAIN":  "local",
		"GOWORK":       "off",
	} {
		environment = setEnvironment(environment, name, value)
	}
	return environment
}

func cleanGitEnvironment(current []string) []string {
	clean := make([]string, 0, len(current))
	for _, entry := range current {
		name, _, found := strings.Cut(entry, "=")
		if found && strings.HasPrefix(strings.ToUpper(name), "GIT_") {
			continue
		}
		clean = append(clean, entry)
	}
	return clean
}

func gitCommand(environment []string, arguments ...string) *exec.Cmd {
	command := exec.Command("git", arguments...)
	command.Env = environment
	return command
}

func samePath(left, right string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

func removeEnvironment(environment []string, names ...string) []string {
	removed := make(map[string]struct{}, len(names))
	for _, name := range names {
		removed[strings.ToUpper(name)] = struct{}{}
	}
	filtered := make([]string, 0, len(environment))
	for _, entry := range environment {
		name, _, found := strings.Cut(entry, "=")
		if found {
			if _, remove := removed[strings.ToUpper(name)]; remove {
				continue
			}
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

func setEnvironment(environment []string, name, value string) []string {
	prefix := strings.ToUpper(name) + "="
	filtered := environment[:0]
	for _, entry := range environment {
		if !strings.HasPrefix(strings.ToUpper(entry), prefix) {
			filtered = append(filtered, entry)
		}
	}
	return append(filtered, name+"="+value)
}
