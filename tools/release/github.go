package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"strings"
)

// item es una issue o un PR, con lo justo para enlazarlo en el resumen.
type item struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// pullRequest es lo que hace falta saber de un PR para publicarlo.
type pullRequest struct {
	item
	State string `json:"state"`
	Draft bool   `json:"draft"`
	Base  string `json:"base"`
	Head  string `json:"head"`
	SHA   string `json:"sha"`
}

// github es lo que se consulta en GitHub. Es una interfaz para probar sin red.
type github interface {
	// pull devuelve un PR.
	pull(number int) (pullRequest, error)
	// openPulls devuelve los PRs abiertos hacia main.
	openPulls() ([]pullRequest, error)
	// openMilestoneItems devuelve lo que sigue abierto en un milestone. El segundo
	// valor dice si el milestone existe.
	openMilestoneItems(title string) ([]item, bool, error)
}

// ghClient consulta la API con gh, que ya viene en los runners. Solo lee.
type ghClient struct{ repo string }

// pullFields deja un PR de la API con los campos de pullRequest.
const pullFields = `{number, title, state, draft, base: .base.ref, head: .head.ref, sha: .head.sha}`

// api pide todas las páginas de una ruta del repo y decodifica cada objeto que
// devuelve el filtro.
func api[T any](c ghClient, path, filter string) ([]T, error) {
	cmd := exec.Command("gh", "api", "--paginate", "repos/"+c.repo+"/"+path, "--jq", filter)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("no he podido consultar GitHub (%s): %w: %s", path, err, strings.TrimSpace(stderr.String()))
	}
	var all []T
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var v T
		if err := dec.Decode(&v); errors.Is(err, io.EOF) {
			return all, nil
		} else if err != nil {
			return nil, fmt.Errorf("no entiendo la respuesta de GitHub (%s): %w", path, err)
		}
		all = append(all, v)
	}
}

func (c ghClient) pull(number int) (pullRequest, error) {
	prs, err := api[pullRequest](c, fmt.Sprintf("pulls/%d", number), pullFields)
	if err != nil {
		return pullRequest{}, err
	}
	if len(prs) != 1 {
		return pullRequest{}, fmt.Errorf("no encuentro el PR #%d", number)
	}
	return prs[0], nil
}

func (c ghClient) openPulls() ([]pullRequest, error) {
	return api[pullRequest](c, "pulls?state=open&base=main&per_page=100", ".[] | "+pullFields)
}

func (c ghClient) openMilestoneItems(title string) ([]item, bool, error) {
	milestones, err := api[item](c, "milestones?state=all&per_page=100", ".[] | {number, title}")
	if err != nil {
		return nil, false, err
	}
	for _, m := range milestones {
		if m.Title == title {
			q := url.Values{"milestone": {fmt.Sprint(m.Number)}, "state": {"open"}, "per_page": {"100"}}
			items, err := api[item](c, "issues?"+q.Encode(), ".[] | {number, title}")
			return items, true, err
		}
	}
	return nil, false, nil
}
