package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
)

type BundlerResult struct {
	Results []BundlerIssue `json:"results"`
}

type BundlerIssue struct {
	Gem      BundlerIssueGem      `json:"gem"`
	Advisory BundlerIssueAdvisory `json:"advisory"`
}

type BundlerIssueGem struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type BundlerIssueAdvisory struct {
	Cve             string   `json:"cve"`
	Title           string   `json:"title"`
	Criticality     string   `json:"criticality"`
	Url             string   `json:"url"`
	PatchedVersions []string `json:"patched_versions"`
}

// checkBundlerInstalled returns an error if bundle can't be found on the PATH.
func checkBundlerInstalled() error {
	if _, err := exec.LookPath("bundle"); err != nil {
		return fmt.Errorf("bundler is required to audit Ruby gems, but it could not be run: %w", err)
	}

	return nil
}

func bundlerAuditCheck() ([]BundlerIssue, error) {
	var result = BundlerResult{}

	out, err := command("Auditing gems...", []string{"bundle", "exec", "bundle-audit", "check", "--update", "--format=json"})

	var stderr []byte

	if err != nil {
		var exitErr *exec.ExitError

		if !errors.As(err, &exitErr) {
			return nil, fmt.Errorf("failed to run bundle: %w", err)
		}

		stderr = exitErr.Stderr

		// We're expecting an exit code of 1 if there are vulnerabilities, so we
		// can ignore that code and just return the results
		if exitErr.ExitCode() != 1 {
			return nil, fmt.Errorf("bundle-audit failed: %w\n%s", err, stderr)
		}
	}

	// The output from bundle-audit may contain some text before the JSON, so we
	// need to find the first '{' character and trim everything before it
	if i := bytes.IndexByte(out, '{'); i != -1 {
		out = out[i:]
	}

	// bundle-audit also exits with a code of 1 for some failures (e.g. if it
	// can't update its advisory database), in which case there's no JSON
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, fmt.Errorf("bundle-audit did not return valid results: %w\n%s%s", err, out, stderr)
	}

	return result.Results, nil
}
