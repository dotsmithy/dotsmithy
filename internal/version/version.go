// Paquete version: qué versiones de dots existen y cómo se ordenan.
//
// Lo comparten quien las publica (tools/release) y quien las instala («dots
// self update»), para que los dos entiendan lo mismo. Los dots ya instalados llevan
// dentro estas reglas: una versión con un formato que no conozcan, para ellos no existe.
package version

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	// rcName es el sufijo de las candidatas, reservado a main.
	rcName = "rc"
	// betaPrefix va delante del nombre de la funcionalidad en las betas. En semver
	// «beta» va antes que «rc», así que una beta queda siempre por debajo de las
	// candidatas de su versión, se llame como se llame la funcionalidad.
	betaPrefix = "beta."
)

// reservedNames no valen como nombre de funcionalidad: feat y hotfix son prefijos de
// rama, y rc y beta darían versiones que se confunden con otras (v1.2.0-beta.rc.1).
var reservedNames = []string{"feat", "hotfix", rcName, "beta"}

// versionRe admite solo las formas que publicamos: vX.Y.Z, vX.Y.Z-rc.N y
// vX.Y.Z-beta.<feature>.N. Es más estricto que semver a propósito, para que una errata
// no llegue a ser un tag.
var versionRe = regexp.MustCompile(`^v(0|[1-9]\d{0,5})\.(0|[1-9]\d{0,5})\.(0|[1-9]\d{0,5})(?:-(rc|beta\.[a-z][a-z0-9]*(?:-[a-z0-9]+)*)\.([1-9]\d{0,5}))?$`)

// Version es un tag ya interpretado. Name y N van vacíos en una versión final.
type Version struct {
	Major, Minor, Patch int
	// Name es «rc» en una candidata y el nombre de la funcionalidad en una beta, sin el
	// «beta.» de delante: es también el de su rama padre.
	Name string
	N    int
}

// Parse interpreta un tag, o explica qué formas valen.
func Parse(s string) (Version, error) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("«%s» no es una versión válida: usa vX.Y.Z, vX.Y.Z-rc.N o vX.Y.Z-beta.<feature>.N", s)
	}
	// La expresión regular ya garantiza que son números y que caben.
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	name, beta := strings.CutPrefix(m[4], betaPrefix)
	if beta && slices.Contains(reservedNames, name) {
		return Version{}, fmt.Errorf("«%s» no vale como nombre de funcionalidad: está reservado", name)
	}
	return Version{Major: num(m[1]), Minor: num(m[2]), Patch: num(m[3]), Name: name, N: num(m[5])}, nil
}

// String devuelve el tag tal cual se publica.
func (v Version) String() string {
	s := fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
	switch {
	case v.Final():
		return s
	case v.Candidate():
		return fmt.Sprintf("%s-%s.%d", s, rcName, v.N)
	default:
		return fmt.Sprintf("%s-%s%s.%d", s, betaPrefix, v.Name, v.N)
	}
}

// Final dice si es una versión final (sin sufijo).
func (v Version) Final() bool { return v.Name == "" }

// Candidate dice si es una candidata (-rc.N).
func (v Version) Candidate() bool { return v.Name == rcName }

// IsPatch dice si es un parche, o una candidata o beta de un parche.
func (v Version) IsPatch() bool { return v.Patch > 0 }

// Base devuelve la versión final a la que apunta: v1.1.0-rc.1 -> v1.1.0.
func (v Version) Base() Version {
	return Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch}
}

// Compare ordena versiones como semver: primero las betas, luego las candidatas y al
// final la versión final.
func Compare(a, b Version) int {
	if c := cmp.Or(cmp.Compare(a.Major, b.Major), cmp.Compare(a.Minor, b.Minor), cmp.Compare(a.Patch, b.Patch)); c != 0 {
		return c
	}
	switch {
	case a.Final() && b.Final():
		return 0
	case a.Final():
		return 1
	case b.Final():
		return -1
	case a.Candidate() && !b.Candidate():
		return 1
	case b.Candidate() && !a.Candidate():
		return -1
	}
	return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.N, b.N))
}

// Next devuelve las tres versiones finales que pueden seguir a otra: el parche, la
// menor y la mayor.
func Next(last Version) []Version {
	return []Version{
		{Major: last.Major, Minor: last.Minor, Patch: last.Patch + 1},
		{Major: last.Major, Minor: last.Minor + 1},
		{Major: last.Major + 1},
	}
}

// ParseTags se queda con los tags que son versiones nuestras e ignora los demás.
func ParseTags(tags []string) []Version {
	var out []Version
	for _, t := range tags {
		if v, err := Parse(t); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// Highest devuelve la mayor de las versiones que cumplen la condición.
func Highest(vs []Version, keep func(Version) bool) (Version, bool) {
	kept := slices.DeleteFunc(slices.Clone(vs), func(v Version) bool { return !keep(v) })
	if len(kept) == 0 {
		return Version{}, false
	}
	return slices.MaxFunc(kept, Compare), true
}
