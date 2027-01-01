package reviewsettings

import (
	"fmt"
	"strings"

	"github.com/popoffvg/reviewrules/internal/review"
	"github.com/popoffvg/reviewrules/internal/ruleset"
)

// RepoSettings is the repo's .reviewrules/settings.toml: the review policy the team commits.
// The toml, description, and default-text tags of a field make its ConfigKey row.
type RepoSettings struct {
	RuleFolders      []string             `toml:"rule_folders"       description:"more rule folder names, searched like .reviewrules in every directory; .reviewrules wins, then list order"`
	FailOn           review.FailCondition `toml:"fail_on"            description:"expr-lang expression that holds for a rule FAIL or a confirmed bug that fails the run, for example critical or (medium and likely); it reads low, medium, high, critical (each also holds for the levels above it), likely, rule, and bug"`
	FailOnUnanswered bool                 `toml:"fail_on_unanswered" description:"fail the run when a rule that fail_on selects, or the hypothesis generator, gives no answer"`
	Correctness      bool                 `toml:"correctness"        description:"run the hypothesis generator and one checker fork per hypothesis"`
	MaxDiffBytes     int                  `toml:"max_diff_bytes"     description:"refuse a diff larger than this"`
	RuleSets         ruleset.RuleSetList  `toml:"rule_sets"          description:"shared rule sets [[rule_sets]] with name, url, ref; each adds the rules of its root .reviewrules/ as <name>/<rule id>"`
}

// DefaultRepoSettings is what a run uses with no repo settings file.
func DefaultRepoSettings() RepoSettings {
	return RepoSettings{
		FailOn:       review.DefaultFailCondition,
		Correctness:  true,
		MaxDiffBytes: 300_000,
	}
}

func (s RepoSettings) validate(path string) error {
	_, err := s.FailOn.Compile()
	if err != nil {
		return fmt.Errorf("repo settings invalid fail_on in %s: %w", path, err)
	}
	for _, name := range s.RuleFolders {
		if name == "" || name == "." || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
			return fmt.Errorf("repo settings bad rule folder name %q in %s: it MUST be one folder name", name, path)
		}
	}
	return nil
}
