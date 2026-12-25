package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.kreikol.dev/dotsmithy/internal/version"
)

const (
	// ReleasesURL es la página con todo lo publicado, para los mensajes.
	ReleasesURL = "https://github.com/dotsmithy/dotsmithy/releases"
	// APIURL es la API de la que sale qué versiones hay.
	APIURL = "https://api.github.com/repos/dotsmithy/dotsmithy"

	// queryTimeout es lo máximo que se espera a la API.
	queryTimeout = 30 * time.Second
	// downloadTimeout es lo máximo que puede tardar una descarga entera.
	downloadTimeout = 5 * time.Minute
	// maxSize es lo máximo que se acepta de una descarga, y también del binario ya
	// descomprimido. Un paquete son unos pocos MB.
	maxSize = 200 << 20
)

// Los nombres de los ficheros de una Release. SON UN CONTRATO: los dots ya instalados
// los llevan dentro, y si cambian no podrán actualizarse. Los pone .goreleaser.yaml, y
// contract_test.go comprueba que coinciden.
const checksumsName = "checksums.txt"

// PackageName es el nombre del paquete de una versión para una plataforma.
func PackageName(v version.Version, goos, goarch string) string {
	return fmt.Sprintf("dotsmithy_%s_%s_%s.tar.gz", strings.TrimPrefix(v.String(), "v"), goos, goarch)
}

// Release es una versión publicada y de dónde bajar sus ficheros.
type Release struct {
	Version version.Version
	assets  map[string]string // nombre del fichero -> URL
}

// Package devuelve el nombre del paquete de esta Release para una plataforma, o un
// error si no trae lo necesario para instalarlo.
func (r Release) Package(goos, goarch string) (string, error) {
	name := PackageName(r.Version, goos, goarch)
	if r.assets[name] == "" {
		return "", fmt.Errorf("la %s no tiene paquete para %s/%s. Mira qué trae en %s/tag/%s", r.Version, goos, goarch, ReleasesURL, r.Version)
	}
	if r.assets[checksumsName] == "" {
		return "", fmt.Errorf("la %s no trae %s, así que no puedo comprobar la descarga", r.Version, checksumsName)
	}
	return name, nil
}

// Client consulta y baja las Releases.
type Client struct {
	api       string
	userAgent string
	http      *http.Client
}

// NewClient crea un Client contra una API: APIURL, salvo en los tests. current es la
// versión que pregunta, para presentarse.
func NewClient(api, current string) *Client {
	// Sobre el transporte normal, que ya respeta HTTPS_PROXY y tiene tiempos máximos
	// para conectar.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = queryTimeout
	return &Client{api: api, userAgent: "dots/" + current, http: &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("demasiadas redirecciones")
			}
			if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
				return errors.New("me manda a una dirección sin cifrar")
			}
			return nil
		},
	}}
}

// Latest devuelve la última versión final publicada: la misma que baja el instalador.
func (c *Client) Latest(ctx context.Context) (Release, error) {
	var raw apiRelease
	if err := c.query(ctx, "/releases/latest", &raw); err != nil {
		if errors.Is(err, errNotFound) {
			err = errors.New("no hay ninguna versión final publicada")
		}
		return Release{}, err
	}
	v, err := version.Parse(raw.Tag)
	if err != nil {
		return Release{}, fmt.Errorf("no entiendo la última versión publicada (%q): actualiza con el instalador", raw.Tag)
	}
	return raw.release(v), nil
}

// Get devuelve una versión concreta.
func (c *Client) Get(ctx context.Context, v version.Version) (Release, error) {
	var raw apiRelease
	if err := c.query(ctx, "/releases/tags/"+v.String(), &raw); err != nil {
		if errors.Is(err, errNotFound) {
			err = fmt.Errorf("no existe la %s. Mira las que hay en %s", v, ReleasesURL)
		}
		return Release{}, err
	}
	return raw.release(v), nil
}

// List devuelve las últimas versiones publicadas, también candidatas y betas. Las que
// no tienen un formato conocido se ignoran.
func (c *Client) List(ctx context.Context) ([]Release, error) {
	var raws []apiRelease
	if err := c.query(ctx, "/releases?per_page=100", &raws); err != nil {
		return nil, err
	}
	var out []Release
	for _, raw := range raws {
		if v, err := version.Parse(raw.Tag); err == nil {
			out = append(out, raw.release(v))
		}
	}
	return out, nil
}

// apiRelease es lo que nos interesa de una Release en la respuesta de GitHub.
type apiRelease struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (raw apiRelease) release(v version.Version) Release {
	r := Release{Version: v, assets: map[string]string{}}
	for _, a := range raw.Assets {
		r.assets[a.Name] = a.URL
	}
	return r
}

// errNotFound es un 404: qué significa depende de lo que se haya pedido.
var errNotFound = errors.New("no existe")

// query pregunta a la API y deja la respuesta en out.
func (c *Client) query(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	data, err := c.get(ctx, c.api+path)
	if err != nil {
		return fmt.Errorf("no he podido consultar las versiones publicadas: %w", err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("GitHub ha contestado algo que no entiendo al pedirle las versiones: %w", err)
	}
	return nil
}

// Download baja el paquete name y lo comprueba con el checksums.txt de su Release. Ante
// cualquier duda, error: sin poder comprobarlo no se instala nada.
func (c *Client) Download(ctx context.Context, r Release, name string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	sums, err := c.get(ctx, r.assets[checksumsName])
	if err != nil {
		return nil, fmt.Errorf("no he podido bajar %s para comprobar la descarga: %w", checksumsName, err)
	}
	want := expectedChecksum(string(sums), name)
	if want == "" {
		return nil, fmt.Errorf("%s no aparece en %s, así que no puedo comprobarlo", name, checksumsName)
	}
	data, err := c.get(ctx, r.assets[name])
	if err != nil {
		return nil, fmt.Errorf("no he podido bajar %s: %w", name, err)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != want {
		return nil, fmt.Errorf("el checksum de %s no coincide: la descarga ha llegado mal. Prueba otra vez", name)
	}
	return data, nil
}

// expectedChecksum busca un fichero, por su nombre exacto, en un checksums.txt. La lista
// trae también los demás ficheros de la Release.
func expectedChecksum(sums, name string) string {
	for _, line := range strings.Split(sums, "\n") {
		// El «*» delante del nombre es como sha256sum marca el modo binario.
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return f[0]
		}
	}
	return ""
}

// get baja una URL entera. Los errores dicen qué ha pasado y qué se puede hacer.
func (c *Client) get(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, networkError(err)
	}
	defer resp.Body.Close()
	if err := statusError(resp); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, networkError(err)
	}
	if len(data) > maxSize {
		return nil, errors.New("es demasiado grande para ser de dots")
	}
	return data, nil
}

// networkError explica un fallo de conexión.
func networkError(err error) error {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return errors.New("GitHub tarda demasiado en contestar. Prueba otra vez en un rato")
	}
	// url.Error repite la dirección entera, que aquí no ayuda.
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return fmt.Errorf("no llego a GitHub, mira si tienes conexión (%w)", err)
}

// statusError explica una respuesta que no es un 200.
func statusError(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return errNotFound
	case http.StatusForbidden, http.StatusTooManyRequests:
		if when, limited := rateLimit(resp.Header); limited {
			return fmt.Errorf("GitHub limita cuántas veces se le puede preguntar desde una misma conexión, y ya has llegado. Prueba otra vez %s", when)
		}
	}
	return fmt.Errorf("GitHub ha contestado con un error (%s). Prueba otra vez en un rato", resp.Status)
}

// rateLimit dice si la respuesta es por el límite de peticiones, y cuándo se puede
// volver a probar.
func rateLimit(h http.Header) (when string, limited bool) {
	if secs, err := strconv.Atoi(h.Get("Retry-After")); err == nil && secs >= 0 {
		return "a partir de las " + time.Now().Add(time.Duration(secs)*time.Second+time.Minute).Format("15:04"), true
	}
	if h.Get("X-RateLimit-Remaining") != "0" {
		return "", false
	}
	if at, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil {
		// Un minuto más, porque se enseña sin segundos.
		return "a partir de las " + time.Unix(at, 0).Add(time.Minute).Format("15:04"), true
	}
	return "en un rato", true
}
