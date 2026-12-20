package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRootCommandExposesAllSubcommands(t *testing.T) {
	root := NewRootCommand()
	if root.Use != "hit-it-cli" {
		t.Fatalf("root Use=%q", root.Use)
	}
	names := make(map[string]bool)
	for _, cmd := range root.Commands() {
		names[cmd.Name()] = true
	}
	required := []string{
		"save-limit-pool", "prepare-candidates", "compare-reports", "fetch-limit-up",
		"fetch-limit-up-history", "fetch-stock-metrics", "fetch-stock-structure",
		"fetch-sector-boards", "fetch-sector-leaders", "fetch-news",
		"fetch-capital-flow", "fetch-quote",
	}
	for _, name := range required {
		if !names[name] {
			t.Errorf("missing command %s", name)
		}
	}
}

func TestCompareReportsRequiresAtLeastTwoReports(t *testing.T) {
	root := NewRootCommand()
	root.SetArgs([]string{"compare-reports", "--date", "2026-12-18"})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "至少需要传入两个日期") {
		t.Fatalf("expected at least-two-reports error, got %v", err)
	}
}

func TestCompareReportsRejectsMoreThanFivePreviousDays(t *testing.T) {
	root := NewRootCommand()
	args := []string{"compare-reports"}
	for _, date := range []string{"2026-12-10", "2026-12-11", "2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17", "2026-12-18"} {
		args = append(args, "--date", date)
	}
	root.SetArgs(args)
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "向前 5 个交易日") {
		t.Fatalf("expected lookback-limit error, got %v", err)
	}
}

func TestSkillReferenceFilesAreLinkedAndPortable(t *testing.T) {
	skillPath := filepath.Join("..", "..", "..", "limit-report", "SKILL.md")
	raw, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatal(err)
	}
	skill := string(raw)
	absolutePattern := regexp.MustCompile(`(?:[A-Za-z]:\\|/(?:Users|home)/|file://)`)
	if absolutePattern.MatchString(skill) {
		t.Fatal("SKILL.md contains absolute path")
	}
	referenceDir := filepath.Join("..", "..", "..", "limit-report", "references")
	entries, err := os.ReadDir(referenceDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		needle := "references/" + entry.Name()
		if !strings.Contains(skill, needle) {
			t.Errorf("SKILL.md does not link %s", needle)
		}
		body, err := os.ReadFile(filepath.Join(referenceDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if absolutePattern.MatchString(string(body)) {
			t.Errorf("%s contains absolute path", entry.Name())
		}
	}
}
