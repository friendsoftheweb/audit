package main

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestBundlerMissingReturnsError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	if err := checkBundlerInstalled(); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("checkBundlerInstalled() error = %v, want %v", err, exec.ErrNotFound)
	}

	if _, err := auditRubyGems(true); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("auditRubyGems() error = %v, want %v", err, exec.ErrNotFound)
	}
}

func TestBundlerAuditCheckReturnsErrorWhenAuditFails(t *testing.T) {
	tests := map[string]string{
		"bundle-audit not installed": "echo 'some reason' >&2; exit 127",
		"exit code 1 without JSON":   "echo 'some reason'; exit 1",
	}

	for name, script := range tests {
		t.Run(name, func(t *testing.T) {
			stubExecutable(t, "bundle", script)

			_, err := bundlerAuditCheck()

			if err == nil || !strings.Contains(err.Error(), "some reason") {
				t.Fatalf("bundlerAuditCheck() error = %v, want it to include the output", err)
			}
		})
	}
}

func TestBundlerAuditCheckReturnsIssues(t *testing.T) {
	stubExecutable(t, "bundle", `echo 'Updating ruby-advisory-db ...'; echo '{"results":[{"gem":{"name":"rack","version":"1.0.0"}}]}'; exit 1`)

	issues, err := bundlerAuditCheck()

	if err != nil {
		t.Fatalf("bundlerAuditCheck() returned error: %v", err)
	}

	if len(issues) != 1 || issues[0].Gem.Name != "rack" {
		t.Fatalf("bundlerAuditCheck() = %+v, want one rack issue", issues)
	}
}

func TestBundlerAuditCheckReturnsNoIssuesWhenClean(t *testing.T) {
	stubExecutable(t, "bundle", `echo '{"results":[]}'`)

	issues, err := bundlerAuditCheck()

	if err != nil || len(issues) != 0 {
		t.Fatalf("bundlerAuditCheck() = %+v, %v, want no issues and no error", issues, err)
	}
}
