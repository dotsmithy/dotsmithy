package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// rcName es el sufijo de las candidatas, reservado a main.
const rcName = "rc"

// versionRe admite solo las formas que publicamos: vX.Y.Z y vX.Y.Z-<nombre>.N. Es más
// estricto que semver a propósito, para que una errata no llegue a ser un tag.
var versionRe = regexp.MustCompile(`^v(0|[1-9]\d{0,5})\.(0|[1-9]\d{0,5})\.(0|[1-9]\d{0,5})(?:-([a-z][a-z0-9]*(?:-[a-z0-9]+)*)\.([1-9]\d{0,5}))?$`)

// version es un tag ya interpretado. Name y N van vacíos en una versión final.
type version struct {
	Major, Minor, Patch int
	// Name es el sufijo: «rc» en una candidata, el nombre de la funcionalidad en una beta.
	Name string
	N    int
}

// parseVersion interpreta un tag, o explica qué formas valen.
func parseVersion(s string) (version, error) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return version{}, fmt.Errorf("«%s» no es una versión válida: usa vX.Y.Z, vX.Y.Z-rc.N o vX.Y.Z-<feature>.N", s)
	}
	// La expresión regular ya garantiza que son números y que caben.
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	v := version{Major: num(m[1]), Minor: num(m[2]), Patch: num(m[3]), Name: m[4], N: num(m[5])}
	if v.Name == "feat" || v.Name == "hotfix" {
		return version{}, fmt.Errorf("«%s» no vale como nombre de funcionalidad: es un prefijo de rama reservado", v.Name)
	}
	return v, nil
}

// String devuelve el tag tal cual se publica.
func (v version) String() string {
	s := fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Name != "" {
		s += fmt.Sprintf("-%s.%d", v.Name, v.N)
	}
	return s
}

// final dice si es una versión final (sin sufijo).
func (v version) final() bool { return v.Name == "" }

// candidate dice si es una candidata (-rc.N).
func (v version) candidate() bool { return v.Name == rcName }

// patch dice si es un parche, o una candidata o beta de un parche.
func (v version) patch() bool { return v.Patch > 0 }

// base devuelve la versión final a la que apunta: v1.1.0-rc.1 -> v1.1.0.
func (v version) base() version {
	return version{Major: v.Major, Minor: v.Minor, Patch: v.Patch}
}

// compare ordena versiones como semver: una con sufijo va antes que su final.
func compare(a, b version) int {
	if c := cmp.Or(cmp.Compare(a.Major, b.Major), cmp.Compare(a.Minor, b.Minor), cmp.Compare(a.Patch, b.Patch)); c != 0 {
		return c
	}
	switch {
	case a.final() && b.final():
		return 0
	case a.final():
		return 1
	case b.final():
		return -1
	}
	return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.N, b.N))
}

// nextVersions devuelve las tres versiones finales que pueden seguir a otra: el
// parche, la menor y la mayor.
func nextVersions(last version) []version {
	return []version{
		{Major: last.Major, Minor: last.Minor, Patch: last.Patch + 1},
		{Major: last.Major, Minor: last.Minor + 1},
		{Major: last.Major + 1},
	}
}

// parseTags se queda con los tags que son versiones nuestras e ignora los demás.
func parseTags(tags []string) []version {
	var out []version
	for _, t := range tags {
		if v, err := parseVersion(t); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// highest devuelve la mayor de las versiones que cumplen la condición.
func highest(vs []version, keep func(version) bool) (version, bool) {
	kept := slices.DeleteFunc(slices.Clone(vs), func(v version) bool { return !keep(v) })
	if len(kept) == 0 {
		return version{}, false
	}
	return slices.MaxFunc(kept, compare), true
}
