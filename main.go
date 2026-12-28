package main

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/fatih/color"
)

var MIN_NODE_VERSION = "v26.15.1"
var MIN_RUBY_VERSION = "v3.3.0"

func main() {
	var upgradeAll = false
	var ignoreVersion = false
	var pull = false

	args := os.Args

	if len(args) > 1 {
		for _, arg := range args[1:] {
			if arg == "--upgrade-all" || arg == "-a" {
				upgradeAll = true
			} else if arg == "--ignore-version" || arg == "-i" {
				ignoreVersion = true
			} else if arg == "--pull" || arg == "-p" {
				pull = true
			} else if arg == "--help" || arg == "-h" {
				printUsage()

				os.Exit(0)
			} else {
				fmt.Printf(color.RedString("Unknown argument: %s\n"), arg)

				os.Exit(1)
			}
		}
	}

	currentDate := time.Now().Format("2006-01-02")
	auditBranchName := fmt.Sprintf("audit-%s", currentDate)

	currentBranch, err := gitCurrentBranch()

	if err != nil {
		fmt.Print(color.RedString(err.Error()))

		os.Exit(1)
	}

	if !(currentBranch == "main" || currentBranch == "master" || currentBranch == auditBranchName) {
		fmt.Println(color.RedString("Please switch to the main branch and try again."))

		os.Exit(1)
	}

	// Make sure the audit branch is created from an up-to-date main branch
	if currentBranch == "main" || currentBranch == "master" {
		if upstream := gitUpstreamBranch(); upstream != "" {
			if err := gitFetch(); err != nil {
				fmt.Println(color.RedString("Failed to fetch from remote: %s", err))

				os.Exit(1)
			}

			behind, err := gitCommitsBehind(upstream)

			if err != nil {
				fmt.Println(color.RedString(err.Error()))

				os.Exit(1)
			}

			if behind > 0 {
				if !pull {
					fmt.Println(color.RedString("Branch %s is %d commit(s) behind %s. Please pull (or use --pull) and try again.", currentBranch, behind, upstream))

					os.Exit(1)
				}

				fmt.Printf("Branch %s is %d commit(s) behind %s. Pulling...\n", currentBranch, behind, upstream)

				if err := gitPull(); err != nil {
					fmt.Println(color.RedString("Failed to pull from remote: %s", err))

					os.Exit(1)
				}
			}
		}
	}

	modifiedFiles := gitStatus()

	// Make sure the user is aware of any modified files before proceeding
	if len(modifiedFiles) > 0 {
		fmt.Println("You have modified files:")

		for _, file := range modifiedFiles {
			fmt.Printf("- %s\n", file)
		}

		fmt.Println()

		if !confirm("Are you sure you want to continue?", false) {
			fmt.Println("Aborting...")

			return
		}
	}

	nodeProject := fileExists("package.json")
	rubyProject := fileExists("Gemfile")

	if nodeProject {
		if err := checkYarnInstalled(); err != nil {
			fmt.Println(color.RedString("%s", err))

			os.Exit(1)
		}

		err := checkNodeVersion(MIN_NODE_VERSION)

		if err != nil {
			if ignoreVersion {
				fmt.Print(color.YellowString(err.Error()))
			} else {
				fmt.Print(color.RedString(err.Error()))

				os.Exit(1)
			}
		}
	}

	if rubyProject {
		if err := checkBundlerInstalled(); err != nil {
			fmt.Println(color.RedString("%s", err))

			os.Exit(1)
		}

		err := checkRubyVersion(MIN_RUBY_VERSION)

		if err != nil {
			if ignoreVersion {
				fmt.Print(color.YellowString(err.Error()))
			} else {
				fmt.Print(color.RedString(err.Error()))

				os.Exit(1)
			}
		}
	}

	if gitBranchExists(auditBranchName) {
		fmt.Printf("\nBranch %s already exists. Checking it out...\n", auditBranchName)

		err := exec.Command("git", "checkout", auditBranchName).Run()

		if err != nil {
			fmt.Print(color.RedString(err.Error()))

			os.Exit(1)
		}
	} else {
		fmt.Printf("\nCreating and checking out branch %s...\n", auditBranchName)

		gitCreateBranch(auditBranchName)
	}

	var nodeResults []UpgradeResult
	var rubyResults []UpgradeResult

	if nodeProject {
		nodeResults, _ = auditNodePackages(upgradeAll)
	}

	if rubyProject {
		rubyResults, err = auditRubyGems(upgradeAll)

		if err != nil {
			fmt.Println(color.RedString("%s", err))

			os.Exit(1)
		}
	}

	if len(nodeResults) > 0 {
		fmt.Println("\nRemaining Node CVEs:")

		printResultsTable(nodeResults)
	}

	if len(rubyResults) > 0 {
		fmt.Println("\nRemaining Ruby CVEs:")

		printResultsTable(rubyResults)
	}

	modifiedFiles = gitStatus()

	nodeLockFileModified := slices.Contains(modifiedFiles, "yarn.lock")
	nodePackageFileModified := slices.Contains(modifiedFiles, "package.json")

	rubyLockFileModified := slices.Contains(modifiedFiles, "Gemfile.lock")

	if !(nodeLockFileModified || rubyLockFileModified) {
		fmt.Println("\nNo changes to commit")
	} else {
		fmt.Println()

		if confirm("Commit and push changes?", true) {
			if nodeLockFileModified {
				gitAdd([]string{"yarn.lock"})
			}

			if nodePackageFileModified {
				gitAdd([]string{"package.json"})
			}

			if rubyLockFileModified {
				gitAdd([]string{"Gemfile.lock"})
			}

			gitCommit("Upgrade packages with CVEs")

			gitPush(auditBranchName)

			offerToCreatePullRequest(auditBranchName)
		}
	}

	cleanUpOldAuditBranches(auditBranchName)
}

// offerToCreatePullRequest offers to open a pull request for the audit branch
// if the GitHub CLI is installed and the branch doesn't already have one.
func offerToCreatePullRequest(auditBranchName string) {
	if !ghInstalled() {
		return
	}

	if url := ghOpenPullRequestUrl(auditBranchName); url != "" {
		fmt.Printf("\n\nPull request already open: %s\n", url)

		return
	}

	fmt.Print("\n\n")

	if !confirm("Create a pull request?", true) {
		return
	}

	url, err := ghCreatePullRequest(auditBranchName)

	if err != nil {
		fmt.Println(color.RedString("Failed to create pull request: %s", err))

		return
	}

	fmt.Printf("Pull request created: %s\n", url)
}

// cleanUpOldAuditBranches offers to delete any local audit branches other than
// the current one.
func cleanUpOldAuditBranches(currentAuditBranchName string) {
	var oldBranches []string

	for _, branch := range gitListBranches("audit-*") {
		if branch != currentAuditBranchName {
			oldBranches = append(oldBranches, branch)
		}
	}

	if len(oldBranches) == 0 {
		return
	}

	fmt.Println("\n\nYou have other local audit branches:")

	for _, branch := range oldBranches {
		fmt.Printf("- %s\n", branch)
	}

	fmt.Println()

	if !confirm("Delete these branches?", true) {
		return
	}

	for _, branch := range oldBranches {
		if err := gitDeleteBranch(branch); err != nil {
			fmt.Println(color.RedString("Failed to delete %s: %s", branch, err))
		} else {
			fmt.Printf("Deleted %s\n", branch)
		}
	}
}

func printUsage() {
	fmt.Println("Usage: audit [options]")
	fmt.Println()
	fmt.Println("Checks Node and Ruby dependencies for known CVEs, upgrades vulnerable")
	fmt.Println("packages, and commits the changes to a new audit branch.")
	fmt.Println()
	fmt.Println("Options:")
	fmt.Println("  -a, --upgrade-all    Upgrade all packages with CVEs without prompting for selection")
	fmt.Println("  -i, --ignore-version Warn instead of exiting if the Node or Ruby version is below the minimum")
	fmt.Println("  -p, --pull           Pull from the remote if the main branch is behind it")
	fmt.Println("  -h, --help           Show this help message")
}

var severityColors = map[string]lipgloss.Color{
	"critical": lipgloss.Color("196"), // red
	"high":     lipgloss.Color("208"), // orange
	"moderate": lipgloss.Color("220"), // yellow
	"medium":   lipgloss.Color("220"), // yellow
	"low":      lipgloss.Color("39"),  // blue
}

func printResultsTable(results []UpgradeResult) {
	if len(results) == 0 {
		return
	}

	showPatchedVersions := len(results[0].PatchedVersions) > 0

	var headers []string

	if showPatchedVersions {
		headers = []string{"Package", "Severity", "Patched", "Installed", "URL"}
	} else {
		headers = []string{"Package", "Severity", "Vulnerable", "Installed", "URL"}
	}

	rows := make([][]string, len(results))

	for i, result := range results {
		if showPatchedVersions {
			rows[i] = []string{result.PackageName, result.Severity, strings.Join(result.PatchedVersions, ", "), strings.Join(result.Versions, ", "), result.Url}
		} else {
			rows[i] = []string{result.PackageName, result.Severity, strings.Join(result.VulnerableVersions, ", "), strings.Join(result.Versions, ", "), result.Url}
		}
	}

	purple := lipgloss.Color("99")
	gray := lipgloss.Color("245")

	cellStyle := lipgloss.NewStyle().Padding(0, 1)
	headerStyle := cellStyle.Foreground(purple).Bold(true)

	t := table.New().
		Headers(headers...).
		Rows(rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == -1 {
				return headerStyle
			}

			if col == 1 {
				if severityColor, ok := severityColors[strings.ToLower(rows[row][col])]; ok {
					return cellStyle.Foreground(severityColor).Bold(true)
				}
			}

			return cellStyle.Foreground(gray)
		})

	fmt.Println(t)
}
