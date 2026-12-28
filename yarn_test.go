package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stubExecutable makes a shell script with the given name the only executable on
// the PATH.
func stubExecutable(t *testing.T, name string, script string) {
	t.Helper()

	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatalf("write %s stub: %v", name, err)
	}

	t.Setenv("PATH", dir)
}

func TestYarnMissingReturnsError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	if err := checkYarnInstalled(); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("checkYarnInstalled() error = %v, want %v", err, exec.ErrNotFound)
	}

	if _, err := yarnAudit(); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("yarnAudit() error = %v, want %v", err, exec.ErrNotFound)
	}
}

func TestYarnAuditReturnsErrorWhenAuditFailsWithoutIssues(t *testing.T) {
	stubExecutable(t, "yarn", "echo 'no version set' >&2; exit 126")

	_, err := yarnAudit()

	if err == nil || !strings.Contains(err.Error(), "no version set") {
		t.Fatalf("yarnAudit() error = %v, want it to include stderr", err)
	}
}

func TestYarnAuditReturnsIssues(t *testing.T) {
	stubExecutable(t, "yarn", `echo '{"value":"lodash","children":{"ID":1,"Severity":"high"}}'; exit 1`)

	issues, err := yarnAudit()

	if err != nil {
		t.Fatalf("yarnAudit() returned error: %v", err)
	}

	if len(issues) != 1 || issues[0].PackageName != "lodash" {
		t.Fatalf("yarnAudit() = %+v, want one lodash issue", issues)
	}
}

func TestYarnAuditReturnsNoIssuesWhenClean(t *testing.T) {
	stubExecutable(t, "yarn", "exit 0")

	issues, err := yarnAudit()

	if err != nil || len(issues) != 0 {
		t.Fatalf("yarnAudit() = %+v, %v, want no issues and no error", issues, err)
	}
}
