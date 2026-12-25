package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.kreikol.dev/dotsmithy/internal/version"
)

const (
	// binaryName es cómo se llama el binario dentro del paquete.
	binaryName = "dots"
	// probeTimeout es lo que se le da al binario nuevo para decir su versión.
	probeTimeout = 10 * time.Second
)

// Executable devuelve la ruta real del dots que se está ejecutando, aunque se haya
// lanzado por un symlink como «ds».
func Executable() (string, error) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return "", fmt.Errorf("no encuentro el dots que se está ejecutando: %w", err)
	}
	return exe, nil
}

// Staged es la versión nueva, preparada en un temporal junto a la actual. Nada cambia
// hasta Commit.
//
// Discard se puede llamar en cualquier momento, también desde otra goroutine (al cortar
// con Ctrl+C) y más de una vez.
type Staged struct {
	mu     sync.Mutex
	target string
	tmp    string // vacío si no hay temporal
}

// Prepare crea el temporal. Se hace antes de bajar nada: si no hay permiso, se sabe ya.
func (s *Staged) Prepare(target string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Dir(target)
	f, err := os.CreateTemp(dir, ".dots-self-update-*")
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("no puedo escribir en %s, que es donde está tu dots. Si lo instaló otro usuario (root, por ejemplo), lanza el comando con él", dir)
	}
	if err != nil {
		return fmt.Errorf("no puedo preparar la versión nueva en %s: %w", dir, err)
	}
	s.target, s.tmp = target, f.Name()
	return f.Close()
}

// Extract saca el binario del paquete, ya comprobado, y lo deja en el temporal.
func (s *Staged) Extract(pkg []byte) error {
	binary, err := openBinary(pkg)
	if err != nil {
		return fmt.Errorf("el paquete está roto: %w", err)
	}
	f, err := os.OpenFile(s.tmp, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(binary, maxSize+1))
	if err != nil {
		return fmt.Errorf("no he podido descomprimir la versión nueva: %w", err)
	}
	if n > maxSize {
		return errors.New("el paquete está roto: el binario es demasiado grande")
	}
	if err := f.Chmod(0o755); err != nil {
		return err
	}
	// Al disco antes del rename: un corte de luz no puede dejar un dots a medias.
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

// openBinary busca el binario dentro de un .tar.gz.
func openBinary(pkg []byte) (io.Reader, error) {
	gz, err := gzip.NewReader(bytes.NewReader(pkg))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("no trae el binario «%s»", binaryName)
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && path.Clean(h.Name) == binaryName {
			return tr, nil
		}
	}
}

// Check prueba que el binario nuevo arranca en esta máquina y es la versión que toca.
func (s *Staged) Check(ctx context.Context, want version.Version) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.tmp, "--version")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("la %s no arranca en esta máquina: %w", want, err)
	}
	if got, expected := strings.TrimSpace(string(out)), "dots "+strings.TrimPrefix(want.String(), "v"); got != expected {
		return fmt.Errorf("el paquete de la %s trae otra cosa: dice ser %q", want, got)
	}
	return nil
}

// Commit pone la versión nueva en el sitio de la actual, de golpe.
func (s *Staged) Commit() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tmp == "" {
		return errors.New("no hay ninguna versión preparada")
	}
	if err := os.Rename(s.tmp, s.target); err != nil {
		return fmt.Errorf("no he podido sustituir %s: %w", s.target, err)
	}
	s.tmp = ""
	return nil
}

// Discard borra el temporal, si lo hay.
func (s *Staged) Discard() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tmp != "" {
		_ = os.Remove(s.tmp)
		s.tmp = ""
	}
}
