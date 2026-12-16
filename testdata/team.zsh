# A full team config for a generic infra monorepo: every preset, the terragrunt preset re-declared with trims, and custom kinds.
hop_preset terragrunt terraform-modules helm serverless puppet backstage dir file

hop_kind tg --default \
	--marker 'terragrunt.hcl' \
	--under 'terraform' \
	--layout 'scope,env,region,name...' \
	--layout 'scope,name...' \
	--trim 'scope:team-,env:tier-' \
	--preview 'main.tf,*.tf,terragrunt.hcl,README.md' \
	--preview-skip 'provider_*.tf,variables_defaults.tf,versions_override.tf' \
	--desc 'terragrunt units'

hop_kind nomad --default \
	--dirs 'nomad/services' \
	--scope-literal '-' \
	--preview 'service.conf,conf/base.conf,conf/name104.conf,playbook/*.md,dashboards/*' \
	--desc 'nomad services'

hop_kind conf \
	--files 'nomad/services/*/conf/*/*.conf' \
	--under 'nomad/services' \
	--strip-ext \
	--layout 'scope,-,name,env' \
	--desc 'per-role conf files'

hop_kind rules \
	--files 'kubernetes/charts/svc-policy/*/*/rules.yaml' \
	--under 'kubernetes/charts/svc-policy' \
	--layout 'scope,env,-' \
	--name-template '{scope}/{env}' \
	--desc 'prometheus rules'
