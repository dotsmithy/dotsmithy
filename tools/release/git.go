package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"

	"go.kreikol.dev/dotsmithy/internal/version"
)

// gitRepo lanza git sobre un repo local.
type gitRepo struct{ dir string }

// run ejecuta git y devuelve su salida sin el salto de línea final.
func (g gitRepo) run(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = g.dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// lines ejecuta git y parte la salida en líneas.
func (g gitRepo) lines(args ...string) ([]string, error) {
	out, err := g.run(args...)
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

// commitOf resuelve una referencia a su commit.
func (g gitRepo) commitOf(ref string) (string, error) {
	return g.run("rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
}

// isAncestor dice si a está en la historia de b.
func (g gitRepo) isAncestor(a, b string) (bool, error) {
	base, err := g.run("merge-base", "--all", a, b)
	if err != nil {
		return false, err
	}
	sha, err := g.commitOf(a)
	return base == sha, err
}

// commit es un cambio de la versión.
type commit struct{ SHA, Subject, Body string }

// commits lista los cambios entre dos referencias, del más antiguo al más nuevo.
func (g gitRepo) commits(from, to string) ([]commit, error) {
	out, err := g.run("log", "--reverse", "--format=%H%x1f%s%x1f%b%x1e", from+".."+to)
	if err != nil {
		return nil, err
	}
	var cs []commit
	for _, rec := range strings.Split(out, "\x1e") {
		f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\x1f", 3)
		if len(f) == 3 {
			cs = append(cs, commit{SHA: f[0], Subject: f[1], Body: f[2]})
		}
	}
	return cs, nil
}

// previousRef devuelve desde dónde se cuentan los cambios de una versión, mirando solo
// los tags que están en su historia:
//
//   - Una final cuenta desde la final anterior: se salta candidatas y betas, para que
//     salga todo lo que trae.
//   - Una candidata, desde la candidata o la final anterior. Una beta, desde la beta
//     anterior de su misma funcionalidad o la final anterior. Las de otras no cuentan.
//
// Si no hay ninguna, es el primer commit del repo.
func previousRef(g gitRepo, v version.Version, sha string) (string, error) {
	tags, err := g.lines("tag", "--list", "v*", "--merged", sha)
	if err != nil {
		return "", err
	}
	prev, ok := version.Highest(version.ParseTags(tags), func(t version.Version) bool {
		return version.Compare(t, v) < 0 && (t.Final() || t.Name == v.Name)
	})
	if ok {
		return prev.String(), nil
	}
	roots, err := g.lines("rev-list", "--max-parents=0", sha)
	if err != nil {
		return "", err
	}
	return roots[len(roots)-1], nil
}
