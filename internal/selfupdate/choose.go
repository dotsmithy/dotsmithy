package selfupdate

import (
	"context"

	"go.kreikol.dev/dotsmithy/internal/version"
)

// Newer busca a qué versión se puede pasar desde current cuando no se pide ninguna. Lo
// que mira depende de lo que haya instalado:
//
//   - Una final: solo la última final.
//   - Una candidata: finales y candidatas. Una final posterior va antes que cualquier
//     candidata, aunque la candidata sea de una versión más nueva.
//   - Una beta: solo las de su misma funcionalidad. Una final posterior puede no
//     llevarla.
//
// Nunca devuelve una versión anterior. ok es false si no hay nada más nuevo.
func (c *Client) Newer(ctx context.Context, current version.Version) (r Release, ok bool, err error) {
	if current.Final() {
		latest, err := c.Latest(ctx)
		if err != nil {
			return Release{}, false, err
		}
		return latest, version.Compare(latest.Version, current) > 0, nil
	}
	releases, err := c.List(ctx)
	if err != nil {
		return Release{}, false, err
	}
	if current.Candidate() {
		if r, ok := newest(releases, current, version.Version.Final); ok {
			return r, true, nil
		}
	}
	r, ok = newest(releases, current, func(v version.Version) bool { return v.Name == current.Name })
	return r, ok, nil
}

// newest devuelve la mayor de las que cumplen keep y son posteriores a current.
func newest(releases []Release, current version.Version, keep func(version.Version) bool) (best Release, ok bool) {
	for _, r := range releases {
		if !keep(r.Version) || version.Compare(r.Version, current) <= 0 {
			continue
		}
		if !ok || version.Compare(r.Version, best.Version) > 0 {
			best, ok = r, true
		}
	}
	return best, ok
}
