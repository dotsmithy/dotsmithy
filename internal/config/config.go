// Paquete config: preferencias de quien usa dots en esta máquina.
//
// Viven en ~/.config/dots/config.yaml, aparte del estado (state.yaml): el estado
// lo gestiona el motor y no se toca, y esto en cambio se puede editar a mano. Un
// campo que no se conoce se ignora, para que un motor más antiguo no se pare por
// una preferencia más nueva.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Valores de Icons.
const (
	IconsEmoji   = "emoji"
	IconsSymbols = "symbols"
)

// fileHeader encabeza el fichero cuando lo crea dots.
const fileHeader = "# Preferencias de dots en esta máquina. Puedes editarlo a mano.\n"

// Config son las preferencias.
type Config struct {
	// Icons elige los iconos de la salida: "emoji" o "symbols". Vacío: aún no se ha
	// elegido.
	Icons string `yaml:"icons"`
	// Bar quita (false) la barra fija con la fase en curso. Sin indicar, se pone.
	Bar *bool `yaml:"bar"`
}

// ShowBar indica si se quiere la barra fija.
func (c Config) ShowBar() bool { return c.Bar == nil || *c.Bar }

// ValidIcons indica si v es un valor de Icons que se conoce.
func ValidIcons(v string) bool { return v == IconsEmoji || v == IconsSymbols }

// Path es la ruta de las preferencias: $XDG_CONFIG_HOME/dots/config.yaml (o
// ~/.config/dots/config.yaml).
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("no he podido averiguar tu directorio de config: %w", err)
	}
	return filepath.Join(dir, "dots", "config.yaml"), nil
}

// Load lee las preferencias. Que no exista el fichero es lo normal: devuelve las
// de por defecto, sin error.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("no he podido leer %s: %w", path, err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("no entiendo %s: %w", path, err)
	}
	if c.Icons != "" && !ValidIcons(c.Icons) {
		return Config{Bar: c.Bar}, fmt.Errorf("en %s, icons tiene que ser %s o %s, no %q", path, IconsEmoji, IconsSymbols, c.Icons)
	}
	return c, nil
}

// SaveIcons guarda la elección de iconos. Solo se llama cuando aún no hay ninguna,
// así que añade la línea al final y respeta lo que ya hubiera (otros campos y
// comentarios).
func SaveIcons(icons string) error {
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("no he podido crear el directorio de config: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("no he podido leer %s: %w", path, err)
	}
	text := string(data)
	switch {
	case text == "":
		text = fileHeader
	case text[len(text)-1] != '\n':
		text += "\n"
	}
	if err := os.WriteFile(path, []byte(text+"icons: "+icons+"\n"), 0o644); err != nil {
		return fmt.Errorf("no he podido guardar tus preferencias en %s: %w", path, err)
	}
	return nil
}
