package main

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// changeGroups son los apartados del changelog. Tienen que ir a la par que los de
// .goreleaser.yaml, para que el resumen enseñe lo mismo que saldrá en la Release.
var changeGroups = []struct {
	Title string
	re    *regexp.Regexp
}{
	{"Funcionalidades", regexp.MustCompile(`^.*?feat(\(.+\))??!?:.+$`)},
	{"Arreglos", regexp.MustCompile(`^.*?fix(\(.+\))??!?:.+$`)},
	{"Documentación", regexp.MustCompile(`^.*?docs(\(.+\))??!?:.+$`)},
	{"Otros", regexp.MustCompile(``)},
}

// skipRe son los commits que el changelog no enseña (filters.exclude en goreleaser).
var skipRe = regexp.MustCompile(`^(Merge pull request|Merge branch|chore: sync )`)

// prRe encuentra el número de PR que GitHub pone al final del título del squash.
var prRe = regexp.MustCompile(` \(#(\d+)\)$`)

// renderSummary escribe en Markdown lo que hay que leer antes de aprobar.
func renderSummary(p plan, repo, actor string) string {
	var b strings.Builder
	link := "https://github.com/" + repo

	fmt.Fprintf(&b, "# Publicar %s\n\n", p.Version)
	fmt.Fprintf(&b, "| | |\n| --- | --- |\n")
	fmt.Fprintf(&b, "| Tipo | %s |\n", p.kind())
	source := escapeMarkdown(p.Source)
	if p.PR != 0 {
		source += fmt.Sprintf(" ([#%d](%s/pull/%d))", p.PR, link, p.PR)
	}
	fmt.Fprintf(&b, "| Sale de | %s |\n", source)
	fmt.Fprintf(&b, "| Commit | [`%s`](%s/commit/%s) |\n", short(p.SHA), link, p.SHA)
	fmt.Fprintf(&b, "| Cambios desde | [`%s`](%s/compare/%s...%s) |\n", shortRef(p.Previous), link, p.Previous, p.SHA)
	if actor != "" {
		fmt.Fprintf(&b, "| La lanza | %s |\n", escapeMarkdown(actor))
	}

	if len(p.Warnings) > 0 {
		b.WriteString("\n## Antes de aprobar, mira esto\n\n")
		for _, w := range p.Warnings {
			fmt.Fprintf(&b, "- ⚠️ %s\n", w.Text)
			for _, it := range w.Items {
				// /issues/N lleva también a los PRs: GitHub redirige.
				fmt.Fprintf(&b, "  - [#%d](%s/issues/%d) %s\n", it.Number, link, it.Number, escapeMarkdown(it.Title))
			}
		}
	}

	b.WriteString("\n## Qué entra\n")
	groups := make([][]string, len(changeGroups))
	for _, c := range p.Commits {
		if skipRe.MatchString(c.Subject) {
			continue
		}
		for i, g := range changeGroups {
			if g.re.MatchString(c.Subject) {
				groups[i] = append(groups[i], changeLine(c, link))
				break
			}
		}
	}
	empty := true
	for i, lines := range groups {
		if len(lines) > 0 {
			empty = false
			fmt.Fprintf(&b, "\n### %s\n\n%s\n", changeGroups[i].Title, strings.Join(lines, "\n"))
		}
	}
	if empty {
		b.WriteString("\nNada nuevo.\n")
	}

	b.WriteString("\n## Qué pasa al aprobar\n\n")
	for _, s := range p.effects() {
		fmt.Fprintf(&b, "- %s\n", s)
	}
	b.WriteString("\nSi algo no te cuadra, rechaza: no se crea nada.\n")
	return b.String()
}

// changeLine escribe un cambio, enlazando su PR (o el commit, si no lo dice).
func changeLine(c commit, link string) string {
	if m := prRe.FindStringSubmatch(c.Subject); m != nil {
		title := strings.TrimSuffix(c.Subject, m[0])
		return fmt.Sprintf("- %s ([#%s](%s/pull/%s))", escapeMarkdown(title), m[1], link, m[1])
	}
	return fmt.Sprintf("- %s ([`%s`](%s/commit/%s))", escapeMarkdown(c.Subject), short(c.SHA), link, c.SHA)
}

// kind describe el tipo de versión.
func (p plan) kind() string {
	switch {
	case p.PR != 0:
		return "parche (hotfix que sale solo)"
	case p.Version.Candidate():
		return "candidata"
	case !p.Version.Final():
		return "beta de " + p.Version.Name
	case p.Version.IsPatch():
		return "parche"
	default:
		return "versión final"
	}
}

// effects cuenta qué se pone en marcha al aprobar.
func (p plan) effects() []string {
	out := []string{fmt.Sprintf("Se pone el tag `%s` en ese commit y se publica la Release, con los paquetes firmados.", p.Version)}
	if p.Version.Final() {
		out = append(out,
			"Pasa a ser la **última versión**: es la que baja el instalador.",
			"Se actualizan la web de la documentación y la plantilla de contenido.")
	} else {
		out = append(out,
			fmt.Sprintf("Sale como **pre-release**: solo la instala quien la pida con `DOTS_VERSION=%s`.", p.Version),
			"Ni la web ni la plantilla se tocan.")
	}
	if p.PR != 0 {
		out = append(out, fmt.Sprintf("El PR #%d entra en la cola de merge de `main`.", p.PR))
	}
	return out
}

// short acorta un SHA.
func short(sha string) string { return sha[:min(7, len(sha))] }

// shortRef acorta la referencia solo si es un SHA: un tag se enseña entero.
func shortRef(ref string) string {
	if strings.HasPrefix(ref, "v") {
		return ref
	}
	return short(ref)
}

// markdownEscaper neutraliza lo que Markdown interpretaría.
var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", `*`, `\*`, `_`, `\_`, `[`, `\[`, `]`, `\]`, `|`, `\|`, `~`, `\~`,
	"\n", " ", "\r", " ",
)

// escapeMarkdown deja un texto ajeno (títulos, nombres de rama) como texto plano: el
// de un fork no puede colar enlaces ni HTML en el resumen que se lee para aprobar.
func escapeMarkdown(s string) string { return markdownEscaper.Replace(html.EscapeString(s)) }

// commandEscaper escapa lo que pide Actions en los mensajes de sus comandos.
var commandEscaper = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")

// escapeCommand prepara un texto para ir en un «::error::» de Actions.
func escapeCommand(s string) string { return commandEscaper.Replace(s) }
