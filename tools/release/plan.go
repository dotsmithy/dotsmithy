package main

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.kreikol.dev/dotsmithy/internal/version"
)

// Ramas y prefijos del flujo de trabajo.
const (
	mainRef      = "refs/remotes/origin/main"
	hotfixPrefix = "hotfix/"
)

// releasePaths es lo que decide cómo se publica. Un hotfix que sale solo no lo puede
// tocar: al poner el tag se ejecutaría su propia versión, con permiso para publicar y
// firmar. Esos cambios van por main.
var releasePaths = []string{".github", ".goreleaser.yaml", "tools/release", "internal/version"}

var (
	featRe     = regexp.MustCompile(`^feat(\(.+\))?!?:`)
	breakingRe = regexp.MustCompile(`^[a-z]+(\(.+\))?!:`)
	// footerRe es la otra forma de marcar un cambio incompatible, en el cuerpo.
	footerRe = regexp.MustCompile(`(?m)^BREAKING[ -]CHANGE: `)
)

// request es lo que se pide al lanzar la publicación.
type request struct {
	Version string
	PR      string
	// Main es el commit de main con el que se lanzó el workflow. Se usa ese y no la
	// punta de la rama, que puede avanzar mientras se espera la aprobación.
	Main string
}

// plan es una versión que se puede publicar, con lo que hay que saber para aprobarla.
type plan struct {
	Version  version.Version
	Source   string // de dónde sale: main, una rama padre o un hotfix
	SHA      string // commit exacto que se publica
	PR       int    // PR del hotfix que sale solo; 0 si no lo es
	Previous string // desde dónde se cuentan los cambios
	Commits  []commit
	Warnings []warning
}

// warning es algo que no impide publicar, pero que conviene mirar antes de aprobar.
type warning struct {
	Text  string
	Items []item
}

// buildPlan hace todas las comprobaciones. Si algo no cuadra devuelve un error, y no se
// llega ni a pedir la aprobación.
func buildPlan(req request, g gitRepo, gh github) (plan, error) {
	v, err := version.Parse(req.Version)
	if err != nil {
		return plan{}, err
	}
	tags, err := g.lines("tag", "--list", "v*")
	if err != nil {
		return plan{}, err
	}
	last, hasLast, err := checkNext(v, tags)
	if err != nil {
		return plan{}, err
	}

	p := plan{Version: v}
	switch {
	case req.PR != "":
		err = p.fromHotfix(req.PR, last, hasLast, g, gh)
	case v.Final() || v.Candidate():
		p.Source = "main"
		p.SHA, err = g.commitOf(req.Main)
		if err != nil {
			err = fmt.Errorf("no encuentro el commit de main «%s»", req.Main)
		}
	default:
		p.Source = v.Name + "/main"
		p.SHA, err = g.commitOf("refs/remotes/origin/" + p.Source)
		if err != nil {
			err = fmt.Errorf("«%s» es una beta de «%s», pero no existe la rama «%s»", v, v.Name, p.Source)
		}
	}
	if err != nil {
		return plan{}, err
	}

	if p.Previous, err = previousRef(g, v, p.SHA); err != nil {
		return plan{}, err
	}
	if p.Commits, err = g.commits(p.Previous, p.SHA); err != nil {
		return plan{}, err
	}
	if err := p.checkChanges(g); err != nil {
		return plan{}, err
	}
	if v.Final() {
		if err := p.checkBoard(gh); err != nil {
			return plan{}, err
		}
	}
	return p, nil
}

// checkNext comprueba que la versión no existe y que es una de las que tocan ahora.
// Devuelve la última versión final publicada, si hay alguna.
func checkNext(v version.Version, tags []string) (last version.Version, hasLast bool, err error) {
	if slices.Contains(tags, v.String()) {
		return last, false, fmt.Errorf("«%s» ya existe, y una versión publicada no se toca: saca otra", v)
	}
	vs := version.ParseTags(tags)
	last, hasLast = version.Highest(vs, version.Version.Final)
	if hasLast {
		next := version.Next(last)
		if !slices.Contains(next, v.Base()) {
			return last, true, fmt.Errorf("«%s» no puede ir después de «%s», la última publicada: ahora tocaría %s, %s o %s", v, last, next[0], next[1], next[2])
		}
	}
	if !v.Final() {
		same := func(t version.Version) bool { return t.Base() == v.Base() && t.Name == v.Name }
		if prev, ok := version.Highest(vs, same); ok && v.N < prev.N {
			return last, hasLast, fmt.Errorf("«%s» es anterior a «%s», que ya está publicada", v, prev)
		}
	}
	return last, hasLast, nil
}

// fromHotfix elige el commit de un hotfix que sale solo: el de la rama del PR, no la
// mezcla con main. Comprueba que sale de la última versión y que no trae nada más.
func (p *plan) fromHotfix(pr string, last version.Version, hasLast bool, g gitRepo, gh github) error {
	number, err := strconv.Atoi(strings.TrimPrefix(pr, "#"))
	if err != nil || number <= 0 {
		return fmt.Errorf("«%s» no es un número de PR", pr)
	}
	if !hasLast {
		return errors.New("todavía no hay ninguna versión publicada que arreglar")
	}
	if want := version.Next(last)[0]; p.Version != want {
		return fmt.Errorf("un hotfix que sale solo es siempre el siguiente parche: tendría que ser «%s», no «%s»", want, p.Version)
	}

	info, err := gh.pull(number)
	if err != nil {
		return err
	}
	switch {
	case info.State != "open":
		return fmt.Errorf("el PR #%d no está abierto", number)
	case info.Draft:
		return fmt.Errorf("el PR #%d está en Draft: aún no está listo para publicarse", number)
	case info.Base != "main":
		return fmt.Errorf("el PR #%d va a «%s», y un hotfix va a main", number, info.Base)
	case !strings.HasPrefix(info.Head, hotfixPrefix):
		return fmt.Errorf("el PR #%d sale de «%s», que no es una rama hotfix/<slug>", number, info.Head)
	}
	// Por la referencia del PR se llega también al commit de un fork.
	if _, err := g.run("fetch", "--quiet", "--no-tags", "origin", fmt.Sprintf("refs/pull/%d/head", number)); err != nil {
		return err
	}
	sha, err := g.commitOf("FETCH_HEAD")
	if err != nil {
		return err
	}
	if sha != info.SHA {
		return fmt.Errorf("el PR #%d ha cambiado mientras lo comprobaba: vuelve a lanzar la publicación", number)
	}
	p.PR, p.SHA, p.Source = number, sha, info.Head

	tag := last.String()
	if ok, err := g.isAncestor(tag, sha); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("el PR #%d no sale de «%s», la última versión publicada", number, tag)
	}
	// El punto en común con main tiene que ser el mismo que el de la versión que se
	// arregla. Si es posterior, la rama ha traído algo de main sin publicar.
	common, err := g.run("merge-base", sha, mainRef)
	if err != nil {
		return err
	}
	want, err := g.run("merge-base", tag, mainRef)
	if err != nil {
		return err
	}
	if common != want {
		return fmt.Errorf("el PR #%d trae cambios de main sin publicar: un hotfix que sale solo lleva únicamente el arreglo", number)
	}
	touched, err := g.lines(append([]string{"diff", "--name-only", "--no-renames", tag, sha, "--"}, releasePaths...)...)
	if err != nil {
		return err
	}
	if len(touched) > 0 {
		return fmt.Errorf("el PR #%d cambia cómo se publica (%s), y eso tiene que ir por main", number, strings.Join(touched, ", "))
	}
	return nil
}

// checkChanges mira si los cambios cuadran con el número de versión.
func (p *plan) checkChanges(g gitRepo) error {
	if len(p.Commits) == 0 {
		if p.Version.Final() {
			return fmt.Errorf("no hay ningún cambio desde «%s»: no hay nada que publicar", p.Previous)
		}
		p.warn(fmt.Sprintf("No hay ningún cambio desde %s.", p.Previous))
	}

	// Lo que trae la versión se cuenta desde la última final, no desde la candidata
	// anterior: un feat de la rc.1 sigue estando en la rc.2.
	since, err := previousRef(g, p.Version.Base(), p.SHA)
	if err != nil {
		return err
	}
	all, err := g.commits(since, p.SHA)
	if err != nil {
		return err
	}
	if p.Version.IsPatch() {
		if feats := subjects(all, commit.feature); len(feats) > 0 {
			return fmt.Errorf("«%s» es un parche, pero trae funcionalidades nuevas: %s", p.Version, strings.Join(feats, "; "))
		}
	}
	if major := p.Version.Minor == 0 && p.Version.Patch == 0; !major {
		if n := len(subjects(all, commit.breaking)); n > 0 {
			p.warn(fmt.Sprintf("Hay %d cambio(s) incompatible(s) y la versión no es mayor.", n))
		}
	}
	return nil
}

// checkBoard avisa de lo que queda pendiente en GitHub al sacar una versión final.
func (p *plan) checkBoard(gh github) error {
	// Los parches no llevan milestone.
	if !p.Version.IsPatch() {
		title := fmt.Sprintf("v%d.%d", p.Version.Major, p.Version.Minor)
		items, found, err := gh.openMilestoneItems(title)
		if err != nil {
			return err
		}
		if !found {
			p.warn(fmt.Sprintf("No existe el milestone %s.", title))
		} else if len(items) > 0 {
			p.warn(fmt.Sprintf("Queda trabajo abierto en el milestone %s:", title), items...)
		}
	}

	prs, err := gh.openPulls()
	if err != nil {
		return err
	}
	var hotfixes []item
	for _, pr := range prs {
		if strings.HasPrefix(pr.Head, hotfixPrefix) && pr.Number != p.PR {
			hotfixes = append(hotfixes, pr.item)
		}
	}
	if len(hotfixes) > 0 {
		p.warn("Hay hotfixes sin mergear. Si alguno ya se publicó, el fallo volvería en esta versión:", hotfixes...)
	}
	return nil
}

// warn añade un aviso.
func (p *plan) warn(text string, items ...item) {
	p.Warnings = append(p.Warnings, warning{Text: text, Items: items})
}

// feature dice si el commit añade una funcionalidad.
func (c commit) feature() bool { return featRe.MatchString(c.Subject) }

// breaking dice si el commit trae un cambio incompatible.
func (c commit) breaking() bool {
	return breakingRe.MatchString(c.Subject) || footerRe.MatchString(c.Body)
}

// subjects devuelve los títulos de los commits que cumplen la condición.
func subjects(cs []commit, keep func(commit) bool) []string {
	var out []string
	for _, c := range cs {
		if keep(c) {
			out = append(out, c.Subject)
		}
	}
	return out
}
