package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestMainRuntimeDependencyBoundary(t *testing.T) {
	command := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", ".")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("go list main runtime dependencies: %v\n%s", err, output)
	}
	forbidden := []string{
		"github.com/jinzhu/gorm",
		"go-file/common",
		"go-file/controller",
		"go-file/middleware",
		"go-file/model",
		"go-file/router",
	}
	for _, dependency := range strings.Fields(string(output)) {
		for _, legacy := range forbidden {
			if dependency == legacy || strings.HasPrefix(dependency, legacy+"/") {
				t.Errorf("main runtime dependency closure contains legacy package %q", dependency)
			}
		}
	}
}
