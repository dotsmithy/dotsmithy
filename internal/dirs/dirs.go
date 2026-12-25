// Paquete dirs: en qué carpetas deja dots sus cosas en cada máquina, según XDG.
//
// Llevan el nombre del producto, no el del comando: «dots» es muy genérico y otra
// herramienta podría usar la misma carpeta.
package dirs

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// name es la carpeta de dotsmithy dentro de cada base de XDG.
	name = "dotsmithy"
	// legacyName es la que usaba la v1.0.
	legacyName = "dots"
)

// Config es la carpeta de las preferencias, lo que edita la persona:
// $XDG_CONFIG_HOME/dotsmithy, o ~/.config/dotsmithy.
func Config() (string, error) { return under("XDG_CONFIG_HOME", name, ".config") }

// State es la carpeta de lo que dots guarda para sí, el estado y los logs:
// $XDG_STATE_HOME/dotsmithy, o ~/.local/state/dotsmithy.
func State() (string, error) { return under("XDG_STATE_HOME", name, ".local", "state") }

// Data es la carpeta donde se clona el contenido: $XDG_DATA_HOME/dotsmithy, o
// ~/.local/share/dotsmithy.
func Data() (string, error) { return under("XDG_DATA_HOME", name, ".local", "share") }

// LegacyConfig es donde la v1.0 guardaba el estado: ~/.config/dots.
func LegacyConfig() (string, error) { return under("XDG_CONFIG_HOME", legacyName, ".config") }

// LegacyData es donde la v1.0 clonaba el contenido: ~/.local/share/dots.
func LegacyData() (string, error) {
	return under("XDG_DATA_HOME", legacyName, ".local", "share")
}

// under devuelve la carpeta dir dentro de la base de XDG que dice variable. Si no está
// definida, la base es la de por defecto, relativa al HOME.
func under(variable, dir string, fallback ...string) (string, error) {
	base := os.Getenv(variable)
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("no he podido averiguar tu HOME: %w", err)
		}
		base = filepath.Join(append([]string{home}, fallback...)...)
	}
	return filepath.Join(base, dir), nil
}
