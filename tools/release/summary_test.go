package main

import (
	"strings"
	"testing"

	"go.kreikol.dev/dotsmithy/internal/version"
)

func TestRenderSummary(t *testing.T) {
	v, err := version.Parse("v1.1.0-rc.1")
	if err != nil {
		t.Fatal(err)
	}
	p := plan{
		Version: v, Source: "main", SHA: strings.Repeat("a", 40), Previous: "v1.0.0",
		Commits: []commit{
			{SHA: strings.Repeat("b", 40), Subject: "feat(cli): add status (#2)"},
			{SHA: strings.Repeat("c", 40), Subject: "fix: <img src=x> [click](http://evil)"},
			{SHA: strings.Repeat("d", 40), Subject: "ci: sign (#3)"},
			{SHA: strings.Repeat("e", 40), Subject: "Merge branch 'main'"},
		},
		Warnings: []warning{{Text: "Ojo:", Items: []item{{Number: 9, Title: "Una *issue*"}}}},
	}
	got := renderSummary(p, "o/r", "kreikol")
	for _, want := range []string{
		"# Publicar v1.1.0-rc.1", "| Tipo | candidata |",
		"### Funcionalidades\n\n- feat(cli): add status ([#2](https://github.com/o/r/pull/2))",
		"### Otros\n\n- ci: sign ([#3]", "&lt;img src=x&gt; \\[click\\](http://evil) ([`ccccccc`]",
		`[#9](https://github.com/o/r/issues/9) Una \*issue\*`, "pre-release", "DOTS_VERSION=v1.1.0-rc.1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %q en:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Merge branch") {
		t.Error("los merge commits no van en el resumen")
	}

	p.Version, p.PR = version.Version{Major: 1, Patch: 1}, 7
	got = renderSummary(p, "o/r", "")
	for _, want := range []string{"hotfix que sale solo", "**última versión**", "PR #7 entra en la cola"} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %q en:\n%s", want, got)
		}
	}
}

func TestEscapeCommand(t *testing.T) {
	if got := escapeCommand("a\n::set-output::b 100%"); got != "a%0A::set-output::b 100%25" {
		t.Errorf("sale %q", got)
	}
}
