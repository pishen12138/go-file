//go:build mysql84integration

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
)

const targetTest = "TestOracleMySQL84M1"

type testEvent struct {
	Action string
	Test   string
}

func main() {
	command := exec.Command("go", "test", "-json", "-tags=mysql84integration", "./internal/liveproof", "-run", "^"+targetTest+"$", "-count=1")
	output, commandErr := command.CombinedOutput()
	_, _ = os.Stdout.Write(output)

	var ran, passed, skipped bool
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		var event testEvent
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Test != targetTest {
			continue
		}
		switch event.Action {
		case "run":
			ran = true
		case "pass":
			passed = true
		case "skip":
			skipped = true
		}
	}
	if scanner.Err() != nil {
		fail("could not parse the MySQL 8.4 proof result")
	}
	if commandErr != nil {
		fail("the MySQL 8.4 proof command failed")
	}
	// A formal evidence run must prove the live environment. Missing
	// prerequisites produce a useful developer Skip, but cannot count as proof.
	if skipped {
		fail("the MySQL 8.4 proof was skipped; formal evidence requires all live prerequisites")
	}
	if !ran || !passed {
		fail("the MySQL 8.4 proof did not produce a passing target test")
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
