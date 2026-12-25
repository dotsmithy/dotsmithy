package ui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// keepLogs es cuántos logs se guardan. Al abrir uno nuevo se borran los que sobran.
const keepLogs = 20

// logName reconoce los logs de dots. Limpiar solo borra lo que cuadre con esto:
// cualquier otra cosa que haya en el directorio no es suya.
var logName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{6}-[a-z]+(-[a-z]+)*(-\d+)?\.log$`)

// logFile es el log de una ejecución: el mismo relato que sale por la terminal,
// sin color y con la hora en cada línea.
type logFile struct {
	mu      sync.Mutex
	f       *os.File
	path    string
	now     func() time.Time
	midline bool // la última línea aún no ha terminado
}

// openLog crea en dir el log de command («update», «init»...) y borra los más
// antiguos. Solo lo puede leer su dueño: puede llevar, por ejemplo, la URL del repo.
func openLog(dir, command string, now func() time.Time) (*logFile, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	base := now().Format("2006-01-02_150405") + "-" + command
	for i := 1; ; i++ {
		path := filepath.Join(dir, base+".log")
		if i > 1 {
			path = filepath.Join(dir, fmt.Sprintf("%s-%d.log", base, i))
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if os.IsExist(err) && i < 100 {
			continue // dos ejecuciones en el mismo segundo
		}
		if err != nil {
			return nil, err
		}
		pruneLogs(dir)
		return &logFile{f: f, path: path, now: now}, nil
	}
}

// pruneLogs deja solo los últimos keepLogs. Es limpieza: si algo no se puede
// borrar, no pasa nada.
func pruneLogs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var logs []string
	for _, e := range entries {
		if e.Type().IsRegular() && logName.MatchString(e.Name()) {
			logs = append(logs, e.Name())
		}
	}
	sort.Strings(logs) // el nombre empieza por la fecha: orden alfabético = por fecha
	for len(logs) > keepLogs {
		_ = os.Remove(filepath.Join(dir, logs[0]))
		logs = logs[1:]
	}
}

// Write apunta b, con la hora al principio de cada línea. Nunca da error: que se
// llene el disco del log no puede parar una instalación ni al programa cuya salida
// se está copiando.
func (l *logFile) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out bytes.Buffer
	for _, line := range bytes.SplitAfter(b, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		if !l.midline && !bytes.Equal(line, []byte("\n")) {
			out.WriteString(l.now().Format("15:04:05 "))
		}
		out.Write(line)
		l.midline = line[len(line)-1] != '\n'
	}
	_, _ = l.f.Write(out.Bytes())
	return len(b), nil
}

// close cierra el log.
func (l *logFile) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.f.Close()
}

// shortPath acorta la ruta del log con ~ para los mensajes.
func (l *logFile) shortPath() string { return ShortPath(l.path) }

// ShortPath escribe con ~ una ruta que está dentro del HOME, para que se lea mejor.
func ShortPath(path string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(path, home+"/"); ok {
			return "~/" + rest
		}
	}
	return path
}
