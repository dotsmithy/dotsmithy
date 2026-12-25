package version

import (
	"cmp"
	"slices"
	"testing"
)

func TestParseVersion(t *testing.T) {
	for _, s := range []string{"v0.1.0", "v1.0.0", "v1.1.0-rc.1", "v1.1.0-beta.managed.1", "v2.10.3-beta.managed-files.12"} {
		v, err := Parse(s)
		if err != nil {
			t.Errorf("%s debería valer: %v", s, err)
		} else if v.String() != s {
			t.Errorf("%s se convierte en %s", s, v)
		}
	}
	for _, s := range []string{
		"", "1.1.0", "v1.1", "v01.1.0", "v1.1.0-rc", "v1.1.0-rc.0", "v1.1.0-rc.01", "v1.1.0-RC.1",
		"v1.1.0+build", "v1.1.0-a.b.1", "v1.1.0-../x.1", "v1.1.0 ", "v1.1.0\nx", "v1.1.0;id",
		"v1.1.99999999999999999999",
		"v1.1.0-managed.1", "v1.1.0-beta.1", "v1.1.0-beta.managed", "v1.1.0-beta.managed.0", // betas mal escritas
		"v1.1.0-beta.a.b.1", "v1.1.0-beta.../x.1", "v1.1.0-rc.managed.1",
		"v1.1.0-beta.feat.1", "v1.1.0-beta.hotfix.1", "v1.1.0-beta.rc.1", "v1.1.0-beta.beta.1", // nombres reservados
	} {
		if v, err := Parse(s); err == nil {
			t.Errorf("%q no debería valer, y sale %s", s, v)
		}
	}
}

func TestCompare(t *testing.T) {
	want := []string{"v1.0.0", "v1.0.1", "v1.1.0-beta.managed.1", "v1.1.0-rc.2", "v1.1.0-rc.10", "v1.1.0", "v1.10.0", "v2.0.0"}
	got := ParseTags([]string{"v1.10.0", "v1.1.0-rc.10", "v1.1.0", "v2.0.0", "v1.0.1", "v1.1.0-rc.2", "nightly", "v1.0.0", "v1.1.0-beta.managed.1"})
	slices.SortFunc(got, Compare)
	if len(got) != len(want) {
		t.Fatalf("salen %v", got)
	}
	for i := range want {
		if got[i].String() != want[i] {
			t.Errorf("posición %d: %s, se esperaba %s", i, got[i], want[i])
		}
	}
}

// Una beta va siempre entre la versión anterior y las candidatas de la suya, también si
// el nombre de la funcionalidad va después de «rc» en el alfabeto.
func TestCompareBetaBeforeCandidate(t *testing.T) {
	want := []string{"v1.1.0", "v1.2.0-beta.managed.4", "v1.2.0-beta.termux.3", "v1.2.0-beta.termux.10", "v1.2.0-rc.1", "v1.2.0"}
	vs := ParseTags(want)
	if len(vs) != len(want) {
		t.Fatalf("salen %v", vs)
	}
	for i, a := range vs {
		for j, b := range vs {
			if got := Compare(a, b); got != cmp.Compare(i, j) {
				t.Errorf("Compare(%s, %s) = %d, se esperaba %d", a, b, got, cmp.Compare(i, j))
			}
		}
	}
}
