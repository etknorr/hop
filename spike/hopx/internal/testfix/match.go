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
	sp := "terraform/name012/name169/us-east-1"
	ss := "terraform/name007/name109/us-east-1"
	ip := "terraform/name042/name169/us-east-1"
	f := map[string]string{
		"README.md": "# match fixture\n",
		"terraform/name012/name032.hcl":                                  "locals {}\n",
		"terraform/name007/README.md":                                                "# security tooling staging\n",
		"terraform/name042/name203/us-east-1/vpc/terragrunt.hcl":                               inc,
		"terraform/name035/name169/us-east-1/secrets/terragrunt.hcl":                         inc,
		"terraform/name135/name169/us-east-1/lake/terragrunt.hcl":                                       inc,
		"terraform/name021/name169/us-east-1/vpc/terragrunt.hcl":                          inc,
		"terraform/name001/name169/us-east-1/name049/terragrunt.hcl": inc,
		"terraform/team-l[a]b*#/name169/us-east-1/widget/terragrunt.hcl":                                  inc,
		"terraform/name025/name169/us-east-1/name064/terragrunt.hcl":              inc,
		"terraform/name054/terragrunt.hcl":                                                       "locals {}\n",
		"terraform/name054/roles/terragrunt.hcl":                                                 inc,
		"terraform/modules/aws/name120/main.tf":                                                         "variable \"x\" {}\n",
		"modules/apt/README.md":                   "# apt\n",
		"name262/services/name116/service.conf": "name = name116\n",
		"sandbox/abg/README.md":                   "# abg\n",
		"sandbox/alpha-beta-gamma/README.md":      "# alpha beta gamma\n",
	}
	for _, u := range []string{"vpc", "eks", "name010"} {
		f[sp+"/"+u+"/terragrunt.hcl"] = inc
		f[sp+"/"+u+"/main.tf"] = tf
	}
	for _, u := range []string{"vpc", "name249"} {
		f[ss+"/"+u+"/terragrunt.hcl"] = inc
	}
	for _, u := range []string{"secor", "secrets", "vpc", "name116", "trust", "active", "name262"} {
		f[ip+"/"+u+"/terragrunt.hcl"] = inc
	}
	for _, u := range []string{"kube-prometheus-stack", "external-dns", "active", "thanos", "name095"} {
		f["kubernetes/values/"+u+"/values.yaml"] = "image: " + u + "\n"
	}
	for _, u := range []string{"kube-prometheus-stack", "grafana", "grafana-dashboards"} {
		f["kubernetes/services/monitoring/"+u+".yaml"] = "kind: Application\n"
	}
	for _, u := range []string{"external-dns", "active"} {
		f["kubernetes/services/infrastructure/"+u+".yaml"] = "kind: Application\n"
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
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "user.email=hopx@example.invalid", "-c", "user.name=hopx"}, args...)...)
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
