package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.kreikol.dev/dotsmithy/internal/version"
)

// fakeGitHub responde sin red con lo que le pongan.
type fakeGitHub struct {
	pulls      []pullRequest
	milestones map[string][]item
}

func (f fakeGitHub) pull(n int) (pullRequest, error) {
	for _, p := range f.pulls {
		if p.Number == n {
			return p, nil
		}
	}
	return pullRequest{}, errors.New("no existe")
}

func (f fakeGitHub) openPulls() ([]pullRequest, error) {
	var open []pullRequest
	for _, p := range f.pulls {
		if p.State == "open" && p.Base == "main" {
			open = append(open, p)
		}
	}
	return open, nil
}

func (f fakeGitHub) openMilestoneItems(title string) ([]item, bool, error) {
	items, ok := f.milestones[title]
	return items, ok, nil
}

// repo es un repo de trabajo con su origin, los dos en un directorio temporal.
type repo struct {
	t *testing.T
	gitRepo
}

// newRepo deja un repo con la v1.0.0 publicada sobre main.
func newRepo(t *testing.T) repo {
	t.Helper()
	// Sin la configuración de quien pasa los tests (firma, ganchos, ignorados...).
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "test")
		t.Setenv("GIT_"+who+"_EMAIL", "test@example.com")
	}
	origin, work := t.TempDir(), t.TempDir()
	r := repo{t: t, gitRepo: gitRepo{dir: work}}
	r.git("init", "--quiet", "--bare", "--initial-branch=main", origin)
	r.git("init", "--quiet", "--initial-branch=main")
	r.git("remote", "add", "origin", origin)
	r.commit("feat: first (#1)", "a.txt")
	r.git("tag", "v1.0.0")
	r.push("main")
	return r
}

// git ejecuta un comando y corta el test si falla.
func (r repo) git(args ...string) string {
	r.t.Helper()
	out, err := r.run(args...)
	if err != nil {
		r.t.Fatal(err)
	}
	return out
}

// commit cambia un fichero y hace commit en la rama actual. Devuelve su SHA.
func (r repo) commit(msg, file string) string {
	r.t.Helper()
	path := filepath.Join(r.dir, file)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := f.WriteString(msg + "\n"); err != nil {
		r.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		r.t.Fatal(err)
	}
	r.git("add", "--", file)
	r.git("commit", "--quiet", "-m", msg)
	return r.git("rev-parse", "HEAD")
}

// push sube la rama actual a origin con ese nombre y actualiza las remotas.
func (r repo) push(branch string) {
	r.t.Helper()
	r.git("push", "--quiet", "--force", "origin", "HEAD:refs/heads/"+branch)
	r.git("fetch", "--quiet", "origin")
}

// hotfix sube la rama actual como lo hace un PR de un fork: solo queda su
// referencia, sin rama en origin.
func (r repo) hotfix(number int) pullRequest {
	r.t.Helper()
	r.git("push", "--quiet", "--force", "origin", "HEAD:refs/pull/"+strconv.Itoa(number)+"/head")
	return pullRequest{
		item: item{Number: number, Title: "fix: urgent"}, State: "open", Base: "main",
		Head: "hotfix/urgent", SHA: r.git("rev-parse", "HEAD"),
	}
}

// plan pide publicar una versión con el main que haya en origin.
func (r repo) plan(ver, pr string, gh github) (plan, error) {
	r.t.Helper()
	return buildPlan(request{Version: ver, PR: pr, Main: r.git("rev-parse", mainRef)}, r.gitRepo, gh)
}

// wantErr comprueba que se rechaza, y por el motivo esperado.
func wantErr(t *testing.T, err error, text string) {
	t.Helper()
	if err == nil {
		t.Fatalf("debería rechazarse por «%s», y pasa", text)
	}
	if !strings.Contains(err.Error(), text) {
		t.Fatalf("debería rechazarse por «%s», y sale: %v", text, err)
	}
}

func TestPlanFromMain(t *testing.T) {
	r := newRepo(t)
	sha := r.commit("feat(cli): add status (#2)", "b.txt")
	r.push("main")
	gh := fakeGitHub{milestones: map[string][]item{"v1.1": nil}}

	for _, ver := range []string{"v1.1.0", "v1.1.0-rc.1"} {
		p, err := r.plan(ver, "", gh)
		if err != nil {
			t.Fatalf("%s: %v", ver, err)
		}
		if p.SHA != sha || p.Source != "main" || p.Previous != "v1.0.0" || len(p.Commits) != 1 || len(p.Warnings) != 0 {
			t.Errorf("%s: sale %+v", ver, p)
		}
	}
	_, err := r.plan("v1.0.1", "", gh)
	wantErr(t, err, "trae funcionalidades nuevas")
}

// El commit es el de cuando se lanzó, aunque main avance mientras tanto.
func TestPlanKeepsLaunchCommit(t *testing.T) {
	r := newRepo(t)
	launched := r.commit("fix: one (#2)", "b.txt")
	r.push("main")
	r.commit("feat: later (#3)", "c.txt")
	r.push("main")

	p, err := buildPlan(request{Version: "v1.0.1", Main: launched}, r.gitRepo, fakeGitHub{})
	if err != nil {
		t.Fatal(err)
	}
	if p.SHA != launched || len(p.Commits) != 1 {
		t.Errorf("sale %+v", p)
	}
}

// Un feat que ya iba en la rc.1 sigue impidiendo que la rc.2 sea de un parche.
func TestPlanPatchCandidateCountsFromLastFinal(t *testing.T) {
	r := newRepo(t)
	r.commit("feat: new (#2)", "b.txt")
	r.git("tag", "v1.0.1-rc.1")
	r.commit("fix: small (#3)", "b.txt")
	r.push("main")
	_, err := r.plan("v1.0.1-rc.2", "", fakeGitHub{})
	wantErr(t, err, "trae funcionalidades nuevas")
}

func TestPlanWithoutChanges(t *testing.T) {
	r := newRepo(t)
	_, err := r.plan("v1.0.1", "", fakeGitHub{})
	wantErr(t, err, "no hay ningún cambio")
}

func TestPlanWarnings(t *testing.T) {
	r := newRepo(t)
	r.commit("feat!: change the manifest (#2)", "b.txt")
	r.push("main")
	gh := fakeGitHub{
		milestones: map[string][]item{"v1.1": {{Number: 90, Title: "Guías"}}},
		pulls: []pullRequest{
			{item: item{Number: 7, Title: "fix: urgent"}, State: "open", Base: "main", Head: "hotfix/urgent"},
			{item: item{Number: 8, Title: "feat: other"}, State: "open", Base: "main", Head: "feat/other"},
		},
	}
	p, err := r.plan("v1.1.0", "", gh)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Warnings) != 3 {
		t.Fatalf("se esperaban 3 avisos (incompatible, milestone y hotfix) y salen %+v", p.Warnings)
	}
	if got := p.Warnings[2].Items; len(got) != 1 || got[0].Number != 7 {
		t.Errorf("solo debería avisar del hotfix #7, y sale %+v", got)
	}
	// Una mayor sí puede llevar cambios incompatibles, y el milestone que falta se dice.
	p, err = r.plan("v2.0.0", "", fakeGitHub{})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0].Text, "No existe el milestone v2.0") {
		t.Errorf("salen %+v", p.Warnings)
	}
	// En una candidata no se mira el tablero.
	p, err = r.plan("v1.1.0-rc.1", "", gh)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Warnings) != 1 {
		t.Errorf("salen %+v", p.Warnings)
	}
}

func TestPlanBeta(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "--quiet", "-c", "managed/main")
	sha := r.commit("feat(managed): copy files (#5)", "m.txt")
	r.push("managed/main")

	p, err := r.plan("v1.1.0-beta.managed.1", "", fakeGitHub{})
	if err != nil {
		t.Fatal(err)
	}
	if p.SHA != sha || p.Source != "managed/main" {
		t.Errorf("sale %+v", p)
	}
	_, err = r.plan("v1.1.0-beta.other.1", "", fakeGitHub{})
	wantErr(t, err, "no existe la rama «other/main»")
}

func TestPlanHotfix(t *testing.T) {
	r := newRepo(t)
	r.commit("feat: unreleased (#2)", "b.txt")
	r.push("main")
	r.git("switch", "--quiet", "-c", "hotfix/urgent", "v1.0.0")
	sha := r.commit("fix: urgent", "a.txt")
	pr := r.hotfix(7)

	p, err := r.plan("v1.0.1", "7", fakeGitHub{pulls: []pullRequest{pr}})
	if err != nil {
		t.Fatal(err)
	}
	// Sale el commit de la rama, y el propio PR no cuenta como hotfix pendiente.
	if p.SHA != sha || p.PR != 7 || len(p.Commits) != 1 || len(p.Warnings) != 0 {
		t.Errorf("sale %+v", p)
	}

	// Un segundo hotfix sale del primero, que tampoco está en la historia de main.
	r.git("tag", "v1.0.1")
	r.commit("fix: urgent again", "a.txt")
	p, err = r.plan("v1.0.2", "9", fakeGitHub{pulls: []pullRequest{r.hotfix(9)}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Previous != "v1.0.1" || len(p.Commits) != 1 {
		t.Errorf("sale %+v", p)
	}
}

func TestPlanHotfixRejected(t *testing.T) {
	r := newRepo(t)
	r.commit("fix: unreleased (#2)", "b.txt")
	r.push("main")

	// check pide publicar con el PR retocado y mira el motivo del rechazo.
	check := func(pr pullRequest, change func(*pullRequest), ver, want string) {
		t.Helper()
		if change != nil {
			change(&pr)
		}
		_, err := r.plan(ver, strconv.Itoa(pr.Number), fakeGitHub{pulls: []pullRequest{pr}})
		wantErr(t, err, want)
	}

	r.git("switch", "--quiet", "-c", "hotfix/good", "v1.0.0")
	r.commit("fix: urgent", "a.txt")
	good := r.hotfix(7)
	check(good, nil, "v1.1.0", "siempre el siguiente parche")
	check(good, nil, "v1.0.1-rc.1", "siempre el siguiente parche")
	check(good, func(p *pullRequest) { p.State = "closed" }, "v1.0.1", "no está abierto")
	check(good, func(p *pullRequest) { p.Draft = true }, "v1.0.1", "Draft")
	check(good, func(p *pullRequest) { p.Base = "managed/main" }, "v1.0.1", "va a main")
	check(good, func(p *pullRequest) { p.Head = "feat/x" }, "v1.0.1", "hotfix/<slug>")
	check(good, func(p *pullRequest) { p.SHA = strings.Repeat("0", 40) }, "v1.0.1", "ha cambiado")
	_, err := r.plan("v1.0.1", "7; id", fakeGitHub{})
	wantErr(t, err, "no es un número de PR")

	r.git("switch", "--quiet", "-c", "hotfix/feature", "v1.0.0")
	r.commit("feat: sneaky", "a.txt")
	check(r.hotfix(8), nil, "v1.0.1", "trae funcionalidades nuevas")

	r.git("switch", "--quiet", "-c", "hotfix/from-main", "main")
	r.commit("fix: urgent", "a.txt")
	check(r.hotfix(9), nil, "v1.0.1", "trae cambios de main")

	r.git("switch", "--quiet", "-c", "hotfix/merged-main", "hotfix/good")
	r.git("merge", "--quiet", "--no-edit", "main")
	check(r.hotfix(10), nil, "v1.0.1", "trae cambios de main")

	for i, file := range []string{".github/workflows/release.yml", ".goreleaser.yaml", "tools/release/main.go", "internal/version/version.go"} {
		r.git("switch", "--quiet", "-c", "hotfix/paths-"+strconv.Itoa(i), "v1.0.0")
		r.commit("fix: urgent", file)
		check(r.hotfix(20+i), nil, "v1.0.1", "cambia cómo se publica")
	}

	// Cuando ya hay otro parche publicado, el PR que sale de la anterior no vale.
	r.git("switch", "--quiet", "main")
	r.git("tag", "v1.0.1")
	_, err = r.plan("v1.0.2", "7", fakeGitHub{pulls: []pullRequest{good}})
	wantErr(t, err, "no sale de «v1.0.1»")
}

// Con betas y candidatas mezcladas, cada una cuenta desde la suya, y la final desde la
// última final.
func TestPreviousRef(t *testing.T) {
	r := newRepo(t)
	first := r.git("rev-list", "--max-parents=0", "HEAD")
	tag := func(name string) { r.commit("fix: before "+name, "x.txt"); r.git("tag", name) }
	r.git("switch", "--quiet", "-c", "managed/main")
	tag("v1.1.0-beta.managed.1")
	r.git("switch", "--quiet", "main")
	tag("v1.1.0-rc.1")
	r.git("switch", "--quiet", "managed/main")
	r.git("merge", "--quiet", "--no-edit", "-s", "ours", "main")
	tag("v1.1.0-beta.managed.2")
	r.git("switch", "--quiet", "main")
	tag("v1.1.0-rc.2")
	// La final sale sobre el mismo commit que su última candidata.
	r.git("tag", "v1.1.0")

	for name, want := range map[string]string{
		"v1.0.0":                first,
		"v1.1.0-beta.managed.1": "v1.0.0",
		"v1.1.0-beta.managed.2": "v1.1.0-beta.managed.1",
		"v1.1.0-rc.1":           "v1.0.0",
		"v1.1.0-rc.2":           "v1.1.0-rc.1",
		"v1.1.0":                "v1.0.0",
	} {
		v, err := version.Parse(name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := previousRef(r.gitRepo, v, name)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s cuenta desde %s, se esperaba %s", name, got, want)
		}
	}
}

func TestCheckNext(t *testing.T) {
	tags := []string{"v1.0.0-rc.3", "v1.0.0", "v1.1.0-rc.1", "v1.1.0-rc.2", "v1.1.0-beta.managed.4"}
	for s, ok := range map[string]bool{
		"v1.0.1": true, "v1.1.0": true, "v2.0.0": true,
		"v1.1.0-rc.3": true, "v1.1.0-beta.managed.5": true, "v1.1.0-beta.other.1": true, "v2.0.0-rc.1": true,
		"v1.0.0": false, "v1.1.0-rc.1": false, // ya existen
		"v0.9.0": false, "v1.0.0-rc.4": false, // anteriores a la última
		"v1.0.2": false, "v1.2.0": false, "v1.1.1": false, "v3.0.0": false, "v1.2.0-rc.1": false, // se saltan números
		"v1.1.0-beta.managed.3": false, // anterior a la última beta
	} {
		v, err := version.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := checkNext(v, tags); (err == nil) != ok {
			t.Errorf("%s: se esperaba ok=%v y sale %v", s, ok, err)
		}
	}
}
