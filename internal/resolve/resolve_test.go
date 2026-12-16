package resolve

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/etknorr/hop/internal/config"
	"github.com/etknorr/hop/internal/kinds"
	"github.com/etknorr/hop/internal/match"
	"github.com/etknorr/hop/internal/mru"
	"github.com/etknorr/hop/internal/rows"
	"github.com/etknorr/hop/internal/testfix"
)

var update = flag.Bool("update", false, "rewrite testdata/golden/resolve.tsv from zsh hop's _hop_resolve")

const (
	SP = "terraform/team-payments-svcs-prod"
	IP = "terraform/team-platform/tier-prod/us-east-1"
)

func testdata(p string) string { return filepath.Join(testfix.ModuleRoot(), "testdata", p) }

// fix is the match fixture: all is rendered in hop 0.2's per-row layout, which resolve.tsv was captured from,
// and fit in 0.3's fitted one, which the live comparison needs since fzf breaks score ties by row length.
type fix struct {
	root string
	cfg  *config.Config
	all  []string
	fit  []string
	fzf  *match.FZF
	vim  bool
}

var (
	fixOnce sync.Once
	fixVal  *fix
	fixErr  error
	fixDir  string
)

func TestMain(m *testing.M) {
	flag.Parse()
	done := testfix.Isolate()
	code := m.Run()
	if fixDir != "" {
		os.RemoveAll(fixDir)
	}
	done()
	os.Exit(code)
}

// matchFix builds the match fixture once per test binary, since every case reads the same rows.
func matchFix(t *testing.T) *fix {
	t.Helper()
	fixOnce.Do(func() {
		fzf, err := match.New(os.Stderr)
		if err != nil {
			fixErr = err
			return
		}
		d, err := os.MkdirTemp("", "hop-match-")
		if err != nil {
			fixErr = err
			return
		}
		fixDir = d
		root := filepath.Join(testfix.Resolved(d), "repo")
		if fixErr = testfix.BuildMatch(root); fixErr != nil {
			return
		}
		cfg, err := config.Load(testdata("match.toml"))
		if err != nil {
			fixErr = err
			return
		}
		var stderr bytes.Buffer
		var all []string
		rs := kinds.Generate(cfg, root, cfg.DefaultKinds(), &stderr)
		for _, r := range rs {
			all = append(all, rows.Render(r, root))
		}
		if stderr.Len() > 0 {
			fixErr = &os.PathError{Op: "generate", Path: root, Err: os.ErrInvalid}
			return
		}
		fixVal = &fix{root: root, cfg: cfg, all: all, fit: rows.List(rs, root, nil), fzf: fzf}
	})
	if fixErr != nil {
		t.Skip("match fixture unavailable: ", fixErr)
	}
	return fixVal
}

type kase struct{ q, cwd, action, jump, under string }

func (k kase) key() string {
	return strings.Join([]string{k.q, k.cwd, k.action, k.jump, k.under}, "\t")
}

func c(q string, rest ...string) kase {
	k := kase{q, ".", "cd", "auto", "-"}
	for i, v := range rest {
		switch i {
		case 0:
			k.cwd = v
		case 1:
			k.action = v
		case 2:
			k.jump = v
		case 3:
			k.under = v
		}
	}
	return k
}

func nonsense(t *testing.T) []string {
	b, err := os.ReadFile(filepath.Join(testfix.RefHome(testfix.RefLayout), "tests", "fixtures", "nonsense.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return match.Lines(string(b))
}

// cases is suite_match.zsh's MT_CASES table, in its order.
func cases(t *testing.T) []kase {
	var ks []kase
	for _, q := range []string{
		"terraform/team-payments-svcs-prod", "Terraform/TEAM-Payments-Svcs-Prod",
		"terraform/team-payments-svcs-prod/tier-prod/us-east-1/vpc", "kubernetes/services/monitoring/kibana.yaml",
		"./sandbox/abg", "terraform/nope/x", "team-payments-svcs-prod/tier-prod", "yments-svcs-prod/tier-pr",
		"payments-svcs-prod", "Payments-Svcs-Prod", "payments_svcs_prod", "team pay prod", "terraform/services-payments", "terraform/servics-payments",
		"paymnts-svcs-prod", "paymetns-svcs-prod", "dispatcxer", "dsipatcher", "dispatchr", "dispatcher-prod", "edgerouter", "paymentssvcsprod", "kps", "kpstack", "kubeprom",
		"vpc", "Vpc", "TG vpc", "tg", "nomad", "helm", "kub", "kubernetes", "values", "eks payments", "vpc payments !staging", "^vpc",
		"team pay prd", "stg", "prod_vpc", "abuse prod", "payments vpc", "platform dev", "data prod", "lumen platform", "monitoring/kibana", "abg", "zzqx", "zzzz", "vpc zzqx", "jaeger",
		"kps zzqx", "dispatcxer kps zzqx", "dispatcher dev",
		"'payments-svcs-prod", "paymnts-svcs-prod$", "^terraform/team-paymnts", "paytenms-svcs-prod",
	} {
		ks = append(ks, c(q))
	}
	for _, q := range nonsense(t) {
		ks = append(ks, c(q))
	}
	return append(ks,
		c("../abg", "sandbox/alpha-beta-gamma"),
		c("..", "sandbox/alpha-beta-gamma"),
		c("../", "sandbox/alpha-beta-gamma"),
		c(".", "terraform"),
		c("./", "terraform"),
		c("/nomad", "terraform"),
		c("modules/", "terraform"),
		c("nomad/services", "terraform"),
		c("monitoring/kibana", ".", "open"),
		c("payments-svcs-prod", ".", "cd", "unique"),
		c("eks payments", ".", "cd", "unique"),
		c("eks payments", ".", "cd", "never"),
		c("terraform/team-payments-svcs-prod", ".", "cd", "never"),
		c("vpc", "terraform/team-platform", "cd", "auto", "c"),
		c("platform", "terraform/team-platform/tier-prod", "cd", "auto", "c"),
		c("platform", "terraform/team-platform/tier-prod"),
		c("team-l[a]b*#/tier-prod"),
		c("tier-prod", "terraform/team-l[a]b*#", "cd", "auto", "c"),
	)
}

type out struct {
	res     Result
	t0      bool
	report  string
	visible []string
}

// run is hx_runner's body for one case, in Go.
func (f *fix) run(k kase, all []string) out {
	pwd := filepath.Join(f.root, k.cwd)
	rs, under := all, ""
	if k.under == "c" {
		under = testfix.Resolved(pwd)
		rs = FilterUnder(all, under)
	}
	if k.jump != "never" && len(strings.Fields(k.q)) == 1 {
		if t, ok := Literal(k.q, f.root, pwd); ok {
			return out{res: Result{Verdict: "jump", Tier: "T0", Rule: "path", Target: t, N: 1, M: 1}, t0: true, visible: rs}
		}
	}
	r := &Resolver{Match: f.fzf, Root: f.root, Action: k.action, Jump: k.jump, Under: under, Kinds: f.cfg.AllKinds(), Vim: f.vim}
	res := r.Resolve(k.q, rs)
	o := out{res: res, visible: rs}
	if res.Verdict != "jump" {
		var b bytes.Buffer
		Report(&b, res, k.q, k.jump, "")
		o.report = strings.ReplaceAll(strings.TrimRight(b.String(), "\n"), "\n", `\n`)
	}
	return o
}

// line is hx_runner's TSV line for a case.
func (o out) line(k kase) string {
	r := o.res
	f := []string{k.key(), r.Verdict, r.Tier, r.Rule, r.Target.Dir, r.Target.Preview, r.Target.Rel,
		strconv.Itoa(r.N), strconv.Itoa(r.M), strconv.Itoa(r.Inj)}
	if o.t0 {
		return strings.Join(append(f, "", "", "", ""), "\t")
	}
	return strings.Join(append(f, strings.Join(relsOf(r.Rows), ","), r.Query, r.Note, o.report), "\t")
}

func (f *fix) zshTable(t *testing.T, ks []kase, zsh func(cfg, script string, env []string, args ...string) (string, error)) map[string]string {
	t.Helper()
	cf := filepath.Join(t.TempDir(), "cases")
	var b strings.Builder
	for _, k := range ks {
		b.WriteString(k.key() + "\n")
	}
	os.WriteFile(cf, []byte(b.String()), 0o644)
	env := noVim
	if f.vim {
		env = []string{"HOP_VIM=1"}
	}
	got, err := zsh(testdata("match.zsh"), `source "$1" && hx_runner "$2" "$3"`, env, testdata("resolve_runner.zsh"), f.root, cf)
	if err != nil {
		t.Fatal(err)
	}
	return byKey(got)
}

// noVim is how the goldens were captured; only the T4 hint reads HOP_VIM, and TestLiveZsh runs both ways.
var noVim = []string{"HOP_VIM=0"}

// byKey indexes a table by its case. resolve.tsv is captured from hop 0.2.0 under HOP_VIM=0.
// - An older capture's T4 hint named the modal layer's esc, so that one hint is read as HOP_VIM=0 words it.
func byKey(text string) map[string]string {
	text = strings.ReplaceAll(text, " (esc clears)\t", " (ctrl-u clears)\t")
	m := map[string]string{}
	for _, l := range match.Lines(text) {
		f := strings.SplitN(l, "\t", 6)
		if len(f) >= 5 {
			m[strings.Join(f[:5], "\t")] = l
		}
	}
	return m
}

func (f *fix) goTable(ks []kase, all []string) map[string]string {
	m := map[string]string{}
	for _, k := range ks {
		m[k.key()] = f.run(k, all).line(k)
	}
	return m
}

func compareTables(t *testing.T, ks []kase, want, got map[string]string, src string) {
	t.Helper()
	bad := 0
	for _, k := range ks {
		w, g := want[k.key()], got[k.key()]
		if w == "" {
			t.Errorf("%s has no line for %q", src, k.key())
			continue
		}
		if w != g {
			bad++
			t.Errorf("case %q differs from %s\n  want %s\n  got  %s", k.key(), src, w, g)
		}
	}
	if bad > 0 {
		t.Logf("%d of %d cases differ", bad, len(ks))
	}
}

// TestGoldenTable compares every case's whole line with the golden captured from zsh hop's resolver.
func TestGoldenTable(t *testing.T) {
	f := matchFix(t)
	ks := cases(t)
	golden := testdata("golden/resolve.tsv")
	if *update {
		if !testfix.HaveZsh() {
			t.Fatal("-update needs zsh and hop.zsh")
		}
		z := f.zshTable(t, ks, testfix.ZshGolden)
		var b strings.Builder
		for _, k := range ks {
			b.WriteString(strings.ReplaceAll(z[k.key()], f.root, "@ROOT@") + "\n")
		}
		if err := os.WriteFile(golden, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	text, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	compareTables(t, ks, byKey(strings.ReplaceAll(string(text), "@ROOT@", f.root)), f.goTable(ks, f.all), golden)
}

// TestLiveZsh reruns the table through zsh hop, so a golden gone stale against hop cannot hide a regression.
func TestLiveZsh(t *testing.T) {
	if !testfix.HaveZsh() {
		t.Skipf("zsh or hop %s not available", testfix.RefLayout)
	}
	ks := cases(t)
	for _, vim := range []bool{false, true} {
		f := *matchFix(t)
		f.vim = vim
		compareTables(t, ks, f.zshTable(t, ks, testfix.Zsh), f.goTable(ks, f.fit), fmt.Sprintf("live zsh, HOP_VIM=%v", vim))
	}
}

func (f *fix) get(t *testing.T, k kase) out {
	t.Helper()
	return f.run(k, f.all)
}

// TestSuiteMatch is suite_match.zsh's mt_jump and mt_pick assertions, case by case.
func TestSuiteMatch(t *testing.T) {
	f := matchFix(t)
	type exp struct {
		k                kase
		want, rel, first string
		n                int
		query, note      string
	}
	jump := func(want, rel string, k kase) exp { return exp{k: k, want: want, rel: rel, n: -1} }
	pick := func(tier string, n int, first string, k kase) exp {
		return exp{k: k, want: "pick " + tier, first: first, n: n}
	}
	withQ := func(e exp, q string) exp { e.query = q; return e }
	withNote := func(e exp, n string) exp { e.note = n; return e }
	tbl := []exp{
		jump("jump T0 path", SP+"/", c("terraform/team-payments-svcs-prod")),
		jump("jump T0 path", SP+"/", c("Terraform/TEAM-Payments-Svcs-Prod")),
		jump("jump T0 path", SP+"/tier-prod/us-east-1/vpc/", c(SP+"/tier-prod/us-east-1/vpc")),
		jump("jump T0 path", "kubernetes/services/monitoring/kibana.yaml", c("kubernetes/services/monitoring/kibana.yaml")),
		jump("jump T0 path", "sandbox/abg/", c("./sandbox/abg")),
		jump("jump T0 path", "sandbox/abg/", c("../abg", "sandbox/alpha-beta-gamma")),
		jump("jump T0 path", "sandbox/", c("..", "sandbox/alpha-beta-gamma")),
		jump("jump T0 path", "sandbox/", c("../", "sandbox/alpha-beta-gamma")),
		jump("jump T0 path", "terraform/", c(".", "terraform")),
		jump("jump T0 path", "terraform/", c("./", "terraform")),
		jump("jump T0 path", "nomad/", c("/nomad", "terraform")),
		jump("jump T0 path", "terraform/modules/", c("modules/", "terraform")),
		jump("jump T0 path", "nomad/services/", c("nomad/services", "terraform")),

		jump("jump T1 dir", SP+"/tier-prod/", c("team-payments-svcs-prod/tier-prod")),
		pick("T1", -1, SP+"/tier-prod/", c("yments-svcs-prod/tier-pr")),
		withNote(jump("jump T1 dir", SP+"/", c("payments-svcs-prod")), "hop: payments-svcs-prod -> "+SP+"/ (all 3 matches are under it)"),
		jump("jump T1 dir", SP+"/", c("Payments-Svcs-Prod")),
		jump("jump T2a dir", SP+"/", c("payments_svcs_prod")),
		pick("T1", 7, SP+"/", c("team pay prod")),
		withNote(withQ(pick("T2", 7, SP+"/", c("terraform/services-payments")), "terraform services | svcs payments"), "no exact match for: terraform/services-payments (showing: terraform services | svcs payments)"),
		withQ(pick("T2", 7, SP+"/", c("terraform/servics-payments")), "terraform services | svcs payments"),
		withQ(pick("T2", 4, SP+"/", c("paymnts-svcs-prod")), "payments svcs prod"),
		withQ(pick("T2", 4, SP+"/", c("paymetns-svcs-prod")), "payments svcs prod"),
		pick("T2", 4, SP+"/", c("paytenms-svcs-prod")),
		withQ(pick("T2", 2, "", c("dispatcxer")), "dispatcher"),
		withQ(pick("T2", 2, "", c("dsipatcher")), "dispatcher"),
		withQ(pick("T2", 2, "", c("dispatchr")), "dispatcher"),
		withNote(withQ(jump("jump T2a single", IP+"/dispatcher/", c("dispatcher-prod")), "dispatcher prod"), "hop: dispatcher-prod -> "+IP+"/dispatcher/ (read as: dispatcher prod)"),
		withNote(pick("T2a", 3, "", c("prod_vpc")), "no exact match for: prod_vpc (read as: prod vpc)"),
		withQ(pick("T2", 2, "kubernetes/values/edge-router/", c("edgerouter")), "edge router"),
		withQ(pick("T2", 4, SP+"/", c("paymentssvcsprod")), "payments svcs prod"),
		withQ(pick("T2", 7, SP+"/", c("team pay prd")), "team pay prod"),
		withQ(pick("T2", -1, "", c("stg")), "staging"),
		pick("T3", 2, "kubernetes/values/kube-prometheus-stack/", c("kps")),
		pick("T3", 2, "kubernetes/values/kube-prometheus-stack/", c("kpstack")),
		pick("T3", 2, "kubernetes/values/kube-prometheus-stack/", c("kubeprom")),
		pick("T1", 5, "", c("vpc")),
		pick("T1", 5, "", c("Vpc")),
		pick("T1", 5, "", c("TG vpc")),
		pick("T1", -1, "", c("tg")),
		pick("T1", -1, "", c("nomad")),
		pick("T1", -1, "", c("helm")),
		pick("T1", -1, "", c("kub")),
		jump("jump T1 dir", "kubernetes/", c("kubernetes")),
		jump("jump T1 dir", "kubernetes/values/", c("values")),
		jump("jump T1 single", SP+"/tier-prod/us-east-1/eks/", c("eks payments")),
		jump("jump T1 single", SP+"/tier-prod/us-east-1/vpc/", c("vpc payments !staging")),
		pick("T1", 5, "", c("^vpc")),
		pick("T1", 3, "", c("'payments-svcs-prod")),
		jump("jump T1 display", "terraform/team-platform/tier-dev/us-east-1/vpc/", c("platform dev")),
		pick("T1", 2, "", c("payments vpc")),
		pick("T1", 3, "", c("abuse prod")),
		pick("T1", -1, "", c("data prod")),
		pick("T1", 2, "", c("lumen platform")),
		jump("jump T1 onedir", "kubernetes/services/monitoring/", c("monitoring/kibana")),
		pick("T1", 2, "", c("monitoring/kibana", ".", "open")),
		jump("jump T1 single", "sandbox/abg/", c("abg")),
		withNote(pick("relaxed", 5, "", c("vpc zzqx")), "ignored: zzqx"),
		withNote(withQ(pick("relaxed", 2, "kubernetes/values/kube-prometheus-stack/", c("kps zzqx")), "kube-prometheus-stack"), "ignored: zzqx"),
		withNote(withQ(pick("relaxed", 4, "", c("dispatcxer kps zzqx")), "dispatcher | kube-prometheus-stack"), "ignored: zzqx, and one of: dispatcxer, kps"),
		withNote(pick("relaxed", 3, "terraform/team-platform/tier-dev/us-east-1/vpc/", c("dispatcher dev")), "ignored: one of: dispatcher, dev"),
		pick("T1", -1, SP+"/", c("payments-svcs-prod", ".", "cd", "unique")),
		jump("jump T1 single", SP+"/tier-prod/us-east-1/eks/", c("eks payments", ".", "cd", "unique")),
		pick("T1", 1, "", c("eks payments", ".", "cd", "never")),
		pick("T1", 2, "", c("vpc", "terraform/team-platform", "cd", "auto", "c")),
		pick("T1", 8, IP+"/", c("platform", "terraform/team-platform/tier-prod", "cd", "auto", "c")),
		jump("jump T1 dir", "terraform/team-l[a]b*#/tier-prod/", c("team-l[a]b*#/tier-prod")),
		jump("jump T1 dir", "terraform/team-l[a]b*#/tier-prod/", c("tier-prod", "terraform/team-l[a]b*#", "cd", "auto", "c")),
	}
	for _, e := range tbl {
		t.Run(e.k.key(), func(t *testing.T) {
			o := f.get(t, e.k)
			r := o.res
			if strings.HasPrefix(e.want, "jump") {
				if got := r.Verdict + " " + r.Tier + " " + r.Rule; got != e.want {
					t.Fatalf("verdict %q, want %q (note %q)", got, e.want, r.Note)
				}
				if r.Target.Rel != e.rel {
					t.Errorf("jumped to %q, want %q", r.Target.Rel, e.rel)
				}
			} else {
				if got := r.Verdict + " " + r.Tier; got != e.want {
					t.Fatalf("verdict %q, want %q (query %q)", got, e.want, r.Query)
				}
				if e.n >= 0 && r.N != e.n {
					t.Errorf("n %d, want %d", r.N, e.n)
				}
				if e.first != "" && (len(r.Rows) == 0 || RelOf(r.Rows[0]) != e.first) {
					t.Errorf("first row %v, want %q", relsOf(r.Rows[:min(1, len(r.Rows))]), e.first)
				}
				f.checkParity(t, o)
			}
			if e.query != "" && r.Query != e.query {
				t.Errorf("query %q, want %q", r.Query, e.query)
			}
			if e.note != "" && r.Note != e.note {
				t.Errorf("note %q, want %q", r.Note, e.note)
			}
		})
	}
}

// checkParity is suite_match's parity column: a pick's matches are exactly fzf's own rows for the picker query.
func (f *fix) checkParity(t *testing.T, o out) {
	t.Helper()
	m := slices.Clone(o.res.Rows[o.res.Inj:])
	want, err := f.fzf.Filter(o.res.Query, o.visible)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(m)
	slices.Sort(want)
	if !slices.Equal(m, want) {
		t.Errorf("candidates are not fzf's rows for %q:\n got %v\nwant %v", o.res.Query, relsOf(m), relsOf(want))
	}
}

func TestSuiteMatchDetails(t *testing.T) {
	f := matchFix(t)
	t.Run("T0 spells the target the way the disk does", func(t *testing.T) {
		r := f.get(t, c("Terraform/TEAM-Payments-Svcs-Prod")).res
		if r.Target.Dir != f.root+"/"+SP {
			t.Errorf("dir %q", r.Target.Dir)
		}
	})
	t.Run("T0 on a file cds to its parent and previews the file", func(t *testing.T) {
		r := f.get(t, c("kubernetes/services/monitoring/kibana.yaml")).res
		if r.Target.Dir != f.root+"/kubernetes/services/monitoring" || r.Target.Preview != f.root+"/kubernetes/services/monitoring/kibana.yaml" {
			t.Errorf("target %+v", r.Target)
		}
	})
	t.Run("T0 tries pwd before the root", func(t *testing.T) {
		if r := f.get(t, c("modules/", "terraform")).res; r.Target.Dir != f.root+"/terraform/modules" {
			t.Errorf("dir %q", r.Target.Dir)
		}
	})
	t.Run("a missing path falls through to the matcher", func(t *testing.T) {
		if r := f.get(t, c("terraform/nope/x")).res; r.Tier == "T0" || r.Verdict != "none" {
			t.Errorf("%s %s", r.Verdict, r.Tier)
		}
	})
	t.Run("a path under never opens the picker", func(t *testing.T) {
		if r := f.get(t, c("terraform/team-payments-svcs-prod", ".", "cd", "never")).res; r.Verdict != "pick" {
			t.Errorf("verdict %s", r.Verdict)
		}
	})
	t.Run("a rewritten jump says what it read", func(t *testing.T) {
		if r := f.get(t, c("payments_svcs_prod")).res; !strings.Contains(r.Note, "(read as: payments svcs prod)") {
			t.Errorf("note %q", r.Note)
		}
	})
	t.Run("team pay prod injects the team dir, then its own units", func(t *testing.T) {
		r := f.get(t, c("team pay prod")).res
		if r.Inj != 1 {
			t.Fatalf("inj %d", r.Inj)
		}
		for _, rel := range relsOf(r.Rows[1:4]) {
			if !strings.HasPrefix(rel, SP+"/") {
				t.Errorf("rows 2-4 must be under the team dir: %v", relsOf(r.Rows[:4]))
			}
		}
	})
	t.Run("row 2 of the T2 rewrite is the staging team dir", func(t *testing.T) {
		r := f.get(t, c("terraform/services-payments")).res
		if got := RelOf(r.Rows[1]); got != "terraform/team-payments-svcs-staging/" {
			t.Errorf("row 2 %q", got)
		}
	})
	t.Run("an operator query synthesises nothing", func(t *testing.T) {
		for _, q := range []string{"^vpc", "'payments-svcs-prod"} {
			if r := f.get(t, c(q)).res; r.Inj != 0 {
				t.Errorf("%s: inj %d", q, r.Inj)
			}
		}
		for _, q := range []string{"paymnts-svcs-prod$", "^terraform/team-paymnts"} {
			if r := f.get(t, c(q)).res; r.Verdict+" "+r.Tier != "none T4" {
				t.Errorf("%s: %s %s", q, r.Verdict, r.Tier)
			}
		}
	})
	t.Run("nothing close", func(t *testing.T) {
		for _, q := range []string{"zzqx", "zzzz"} {
			r := f.get(t, c(q)).res
			if r.Verdict+" "+r.Tier != "none T4" || r.Note != "nothing close to: "+q+" (ctrl-u clears)" {
				t.Errorf("%s: %s %s %q", q, r.Verdict, r.Tier, r.Note)
			}
			vf := *f
			vf.vim = true
			if r := vf.get(t, c(q)).res; r.Note != "nothing close to: "+q+" (esc twice clears)" {
				t.Errorf("%s under the modal layer: %q", q, r.Note)
			}
		}
	})
	t.Run("an ancestor holding one word alone is never injected", func(t *testing.T) {
		if r := f.get(t, c("dispatcher dev")).res; r.Inj != 0 {
			t.Errorf("inj %d", r.Inj)
		}
	})
	t.Run("-c keeps every candidate and ancestor inside pwd", func(t *testing.T) {
		for _, k := range []kase{c("vpc", "terraform/team-platform", "cd", "auto", "c"), c("platform", "terraform/team-platform/tier-prod", "cd", "auto", "c")} {
			r := f.get(t, k).res
			if len(r.Rows) == 0 {
				t.Fatalf("%s: no candidates", k.q)
			}
			for _, rel := range relsOf(r.Rows) {
				if !strings.HasPrefix(rel, k.cwd+"/") {
					t.Errorf("%s: %s escaped %s", k.q, rel, k.cwd)
				}
			}
		}
		r := f.get(t, c("platform", "terraform/team-platform/tier-prod")).res
		if !slices.Contains(relsOf(r.Rows), "terraform/team-platform/") {
			t.Errorf("control: without -c the team dir above pwd is offered: %v", relsOf(r.Rows))
		}
	})
	t.Run("the env dir under a -c dir named with [ ] * # is the injected ancestor", func(t *testing.T) {
		if r := f.get(t, c("tier-prod", "terraform/team-l[a]b*#", "cd", "auto", "c")).res; r.Inj != 1 {
			t.Errorf("inj %d", r.Inj)
		}
	})
	t.Run("no nonsense word jumps, and none occurs in the fixture", func(t *testing.T) {
		text := strings.ToLower(strings.Join(f.all, "\n"))
		words := nonsense(t)
		if len(words) != 50 {
			t.Fatalf("nonsense.txt holds %d words", len(words))
		}
		for _, w := range words {
			if r := f.get(t, c(w)).res; r.Verdict != "pick" && r.Verdict != "none" {
				t.Errorf("%s: %s", w, r.Verdict)
			}
			if strings.Contains(text, w) {
				t.Errorf("%s occurs in the fixture", w)
			}
		}
	})
	t.Run("an injected dir previews its README, and a dir with none previews itself", func(t *testing.T) {
		r := f.get(t, c("terraform/services-payments")).res
		var got []string
		for _, row := range r.Rows[:r.Inj] {
			ft := Fields(row)
			got = append(got, ft.Rel+" "+strings.TrimPrefix(ft.Preview, f.root+"/"))
		}
		for _, w := range []string{"terraform/team-payments-svcs-staging/ terraform/team-payments-svcs-staging/README.md", SP + "/ " + SP} {
			if !slices.Contains(got, w) {
				t.Errorf("missing %q in %v", w, got)
			}
		}
	})
	t.Run("the picker input is the candidates in colour, then every other row", func(t *testing.T) {
		r := f.get(t, c("vpc")).res
		in := r.Input(f.all)
		if len(in) != len(f.all) {
			t.Fatalf("%d input rows for %d rows", len(in), len(f.all))
		}
		for i, row := range r.Rows {
			if rows.StripANSI(in[i]) != row || in[i] == row {
				t.Errorf("row %d is not the coloured form of candidate %q", i, RelOf(row))
			}
		}
		if slices.Contains(in[len(r.Rows):], in[0]) {
			t.Error("a candidate is repeated in the rest")
		}
	})
	t.Run("an injected row keeps its colour", func(t *testing.T) {
		r := f.get(t, c("team pay prod")).res
		if !strings.Contains(r.Rows[0], rows.CDim+SP+"/"+rows.Off) {
			t.Errorf("row 1 %q", r.Rows[0])
		}
	})
}

// TestKindWordGuard is suite_match's MT_KIND: a kind word never J2-jumps, even when every match sits under one dir.
func TestKindWordGuard(t *testing.T) {
	f := matchFix(t)
	var stderr bytes.Buffer
	var rs []string
	for _, r := range kinds.Generate(f.cfg, f.root, []string{"dir", "nomad"}, &stderr) {
		rs = append(rs, rows.Render(r, f.root))
	}
	res := (&Resolver{Match: f.fzf, Root: f.root, Action: "cd", Jump: "auto", Kinds: f.cfg.AllKinds()}).Resolve("nomad", rs)
	if got := res.Verdict + " " + strings.Join(relsOf(res.Rows), ","); got != "pick nomad/,nomad/services/dispatcher/" {
		t.Errorf("got %q", got)
	}
	res = (&Resolver{Match: f.fzf, Root: f.root, Action: "cd", Jump: "auto"}).Resolve("nomad", rs)
	if res.Verdict != "jump" || res.Rule != "dir" {
		t.Errorf("control: with no kind words, nomad is a J2 jump; got %s %s", res.Verdict, res.Rule)
	}
}

// TestMRU is suite_match's MT_MRU: history decides same-name ties, never turns a pick into a jump, and never beats an exact name.
func TestMRU(t *testing.T) {
	f := matchFix(t)
	ranked := mru.Rank(f.all, []string{f.root + "/" + IP + "/vpc", f.root + "/kubernetes/values/jaeger-legacy"})
	r := &Resolver{Match: f.fzf, Root: f.root, Action: "cd", Jump: "auto", Kinds: f.cfg.AllKinds()}
	for q, want := range map[string]string{"vpc": IP + "/vpc/", "jaeger": "kubernetes/values/jaeger/"} {
		res := r.Resolve(q, ranked)
		if res.Verdict != "pick" || RelOf(res.Rows[0]) != want {
			t.Errorf("%s: %s first %q, want pick %q", q, res.Verdict, RelOf(res.Rows[0]), want)
		}
	}
}

func TestEmptyQuery(t *testing.T) {
	f := matchFix(t)
	r := &Resolver{Match: f.fzf, Root: f.root, Action: "cd", Jump: "auto"}
	if res := r.Resolve("  \t", f.all); res.Verdict != "empty" || res.N != len(f.all) || res.Query != "" {
		t.Errorf("%+v", res)
	}
	one := f.all[:1]
	if res := r.Resolve("", one); res.Target != Fields(one[0]) {
		t.Errorf("one row: target %+v", res.Target)
	}
}

func TestApproxMax(t *testing.T) {
	big := make([]string, ApproxMax+1)
	for i := range big {
		big[i] = rows.Render(rows.New("dir", "-", "-", "-", "n"+strconv.Itoa(i), "/r/d"+strconv.Itoa(i), "", false), "/r")
	}
	f := matchFix(t)
	res := (&Resolver{Match: f.fzf, Root: "/r", Action: "cd", Jump: "auto"}).Resolve("paymnts", big)
	if res.Tier != "T4" || res.Note != "typo matching skipped above 6000 rows" {
		t.Errorf("%s %q", res.Tier, res.Note)
	}
}
