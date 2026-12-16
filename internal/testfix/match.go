package testfix

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// matchFiles is tests/lib/fixture.zsh's match_fixture, the resolver's repo: every rule in lib/match.zsh has a case needing it.
func matchFiles() map[string]string {
	tf := "resource \"null_resource\" \"x\" {}\n"
	inc := "include {}\n"
	sp := "terraform/team-payments-svcs-prod/tier-prod/us-east-1"
	ss := "terraform/team-payments-svcs-staging/tier-staging/us-east-1"
	ip := "terraform/team-platform/tier-prod/us-east-1"
	f := map[string]string{
		"README.md": "# match fixture\n",
		"terraform/team-payments-svcs-prod/terragrunt_team.hcl":                                          "locals {}\n",
		"terraform/team-payments-svcs-staging/README.md":                                                 "# payments svcs staging\n",
		"terraform/team-platform/tier-dev/us-east-1/vpc/terragrunt.hcl":                                  inc,
		"terraform/team-support-prod/tier-prod/us-east-1/payouts/terragrunt.hcl":                         inc,
		"terraform/team-data/tier-prod/us-east-1/lake/terragrunt.hcl":                                    inc,
		"terraform/team-data-eng-prod/tier-prod/us-east-1/vpc/terragrunt.hcl":                            inc,
		"terraform/team-abuse-ops-restricted-prod/tier-prod/us-east-1/restricted-archive/terragrunt.hcl": inc,
		"terraform/team-l[a]b*#/tier-prod/us-east-1/widget/terragrunt.hcl":                               inc,
		"terraform/team-geo-core-prod/tier-prod/us-east-1/atlas-catalog/terragrunt.hcl":                  inc,
		"terraform/cross_team_iam/terragrunt.hcl":                                                        "locals {}\n",
		"terraform/cross_team_iam/roles/terragrunt.hcl":                                                  inc,
		"terraform/modules/aws/s3-bucket/main.tf":                                                        "variable \"x\" {}\n",
		"modules/apt/README.md":                  "# apt\n",
		"nomad/services/dispatcher/service.conf": "name = dispatcher\n",
		"sandbox/abg/README.md":                  "# abg\n",
		"sandbox/alpha-beta-gamma/README.md":     "# alpha beta gamma\n",
	}
	for _, u := range []string{"vpc", "eks", "audit-export-poller"} {
		f[sp+"/"+u+"/terragrunt.hcl"] = inc
		f[sp+"/"+u+"/main.tf"] = tf
	}
	for _, u := range []string{"vpc", "scanner"} {
		f[ss+"/"+u+"/terragrunt.hcl"] = inc
	}
	for _, u := range []string{"payroll", "payouts", "vpc", "dispatcher", "abuse", "lumen", "nomad"} {
		f[ip+"/"+u+"/terragrunt.hcl"] = inc
	}
	for _, u := range []string{"kube-prometheus-stack", "edge-router", "lumen", "jaeger", "jaeger-legacy"} {
		f["kubernetes/values/"+u+"/values.yaml"] = "image: " + u + "\n"
	}
	for _, u := range []string{"kube-prometheus-stack", "kibana", "kibana-dashboards"} {
		f["kubernetes/services/monitoring/"+u+".yaml"] = "kind: Application\n"
	}
	for _, u := range []string{"edge-router", "lumen"} {
		f["kubernetes/services/platform/"+u+".yaml"] = "kind: Application\n"
	}
	return f
}

// BuildMatch creates the match fixture repo at dir and commits it, as match_fixture does.
func BuildMatch(dir string) error {
	for p, c := range matchFiles() {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			return err
		}
	}
	git := func(args ...string) error {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "user.email=hop@example.invalid", "-c", "user.name=hop"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_TEMPLATE_DIR=")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return nil
	}
	if err := git("init", "-q", "-b", "main"); err != nil {
		return err
	}
	if err := git("add", "-A"); err != nil {
		return err
	}
	return git("commit", "-q", "-m", "match fixture")
}

// Resolved is dir with every symlink resolved, because git reports the physical root.
func Resolved(dir string) string {
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		return r
	}
	return dir
}
