package ui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// readLogs devuelve los logs de dir, por nombre.
func readLogs(t *testing.T, dir string) (paths []string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.log"))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestLogLlevaElRelatoEntero(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	p, out, _ := fakePrinter(false)
	run := p.Start(Options{Command: "dots update", Phases: names("Enlaces", "Hooks"), LogDir: dir, LogInfo: `dots dev, perfil "x"`})
	ph := run.Next()
	ph.Same("/ya/estaba")
	ph.SameTotal()
	ph.End(Same, "1 ya al día")
	ph = run.Next()
	cmd := exec.Command("bash", "-c", "echo por stdout; echo por stderr >&2; exit 3")
	ph.Attach(cmd)
	err := run.Finish(ph.Block("20-roto.sh", cmd.Run))

	logs := readLogs(t, dir)
	if len(logs) != 1 || !strings.HasSuffix(logs[0], "-update.log") {
		t.Fatalf("quiero un log de update; tengo %v", logs)
	}
	info, _ := os.Stat(logs[0])
	if info.Mode().Perm() != 0o600 {
		t.Errorf("el log solo debería leerlo su dueño; es %v", info.Mode())
	}
	data, _ := os.ReadFile(logs[0])
	for _, want := range []string{
		`dots update, `, `(dots dev, perfil "x")`,
		"= /ya/estaba\n", // en la terminal no sale sin --verbose
		" por stdout\n", " por stderr\n",
		"└ ✗ ha fallado (exit status 3), en 0,0 s\n",
		"Resumen de dots update",
		"ups, algo ha fallado en la fase 2 de 2 (Hooks)",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("falta %q en el log:\n%s", want, data)
		}
	}
	if strings.Contains(out.String(), "/ya/estaba") || !strings.Contains(out.String(), "por stdout") {
		t.Errorf("salida inesperada:\n%s", out)
	}

	// El error dice dónde está el log.
	var pe *PhaseError
	if !errors.As(err, &pe) || pe.Log == "" || !strings.Contains(failureText(stream{}, err), pe.Log) {
		t.Errorf("el error debería decir dónde está el log; tengo %#v", err)
	}
}

func TestLogQueNoSePuedeCrearNoPara(t *testing.T) {
	file := filepath.Join(t.TempDir(), "fichero")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p, out, errw := fakePrinter(false)
	run := p.Start(Options{Command: "dots link", Phases: names("Enlaces"), LogDir: filepath.Join(file, "logs")})
	run.Next().End(Done, "1 nuevo")
	if err := run.Finish(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errw.String(), "no he podido crear el log") || !strings.Contains(out.String(), "listo: 1 nuevo") {
		t.Errorf("debería avisar y seguir; stdout:\n%s\nstderr:\n%s", out, errw)
	}
}

func TestLogLimpiaSoloLosSuyos(t *testing.T) {
	dir := t.TempDir()
	touch := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	touch("0000-notas.log") // no es de dots: ni se toca ni cuenta
	for i := range keepLogs + 5 {
		command := "update"
		if i%2 == 0 {
			command = "self-update" // con guion también es de dots
		}
		touch(fmt.Sprintf("2026-01-01_0000%02d-%s.log", i, command))
	}
	now := func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	for range 2 { // dos en el mismo segundo no se pisan
		l, err := openLog(dir, "init", now)
		if err != nil {
			t.Fatal(err)
		}
		l.close()
	}

	logs := readLogs(t, dir)
	if len(logs) != keepLogs+1 {
		t.Errorf("quiero %d logs y el ajeno; tengo %d", keepLogs, len(logs))
	}
	for _, name := range []string{"0000-notas.log", "2026-01-02_030405-init.log", "2026-01-02_030405-init-2.log"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("debería seguir %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "2026-01-01_000006-self-update.log")); err == nil {
		t.Error("los más antiguos deberían haberse borrado")
	}
}

func TestAttachNoEsperaALoQueSeQuedaEnSegundoPlano(t *testing.T) {
	p, _, _ := fakePrinter(false)
	ph := p.Start(Options{Phases: names("Hooks")}).Next()
	cmd := exec.Command("bash", "-c", "sleep 30 & echo $!")
	ph.Attach(cmd)
	cmd.WaitDelay = 50 * time.Millisecond
	start := time.Now()
	if err := ph.Block("x.sh", cmd.Run); err != nil {
		t.Errorf("el programa ha acabado bien; no debería ser un error: %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("ha esperado al proceso en segundo plano")
	}
}

func TestAttachRespetaLaCopiaDeStderr(t *testing.T) {
	p, _, errw := fakePrinter(false)
	ph := p.Start(Options{Phases: names("Contenido")}).Next()
	var copied bytes.Buffer
	cmd := exec.Command("bash", "-c", "echo fatal >&2")
	cmd.Stderr = &copied
	ph.Attach(cmd)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if copied.String() != "fatal\n" || errw.String() != "fatal\n" {
		t.Errorf("copia %q, stderr %q", copied.String(), errw.String())
	}
}

func TestEmojis(t *testing.T) {
	s := stream{emoji: true}
	if got := s.title(PhaseName{"Paquetes", "📦"}); got != "📦 Paquetes" {
		t.Errorf("tengo %q", got)
	}
	for st, l := range looks {
		if got := s.icon(st); got != l.emoji || textWidth(got) != 2 || len([]rune(got)) != 1 {
			t.Errorf("el emoji de %q debería ser uno solo de ancho doble; tengo %q", l.symbol, got)
		}
	}
	// UseEmoji no cambia lo que va a un fichero.
	p, _, _ := fakePrinter(false)
	p.UseEmoji()
	if p.out.emoji || p.err.emoji {
		t.Error("sin terminal debería seguir con símbolos")
	}
}

func TestCanEmoji(t *testing.T) {
	cases := []struct {
		term, lcAll, lang string
		want              bool
	}{
		{"xterm-256color", "", "es_ES.UTF-8", true},
		{"xterm-256color", "", "C.utf8", true},
		{"xterm-256color", "C", "es_ES.UTF-8", false}, // manda LC_ALL
		{"xterm-256color", "", "", false},
		{"linux", "", "es_ES.UTF-8", false},
		{"dumb", "", "es_ES.UTF-8", false},
	}
	for _, c := range cases {
		t.Setenv("TERM", c.term)
		t.Setenv("LC_ALL", c.lcAll)
		t.Setenv("LC_CTYPE", "")
		t.Setenv("LANG", c.lang)
		if got := CanEmoji(); got != c.want {
			t.Errorf("%+v: tengo %v", c, got)
		}
	}
}

// Al cortar con Ctrl+C no se ejecutan los defer: OnInterrupt es la ocasión de limpiar. Se
// prueba en otro proceso, porque acaba con él.
func TestOnInterrupt(t *testing.T) {
	const fileVar = "DOTS_TEST_INTERRUPT_FILE"
	if path := os.Getenv(fileVar); path != "" {
		p, _, _ := fakePrinter(false)
		p.Start(Options{Command: "dots self update", Phases: names("x"), OnInterrupt: func() { _ = os.Remove(path) }})
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		time.Sleep(10 * time.Second)
		os.Exit(0) // no debería llegar
	}

	path := filepath.Join(t.TempDir(), "temporal")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestOnInterrupt$")
	cmd.Env = append(os.Environ(), fileVar+"="+path)
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGINT {
		t.Errorf("debería acabar por la propia señal; tengo %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("no ha limpiado antes de salir")
	}
}

func TestLogDeUnSubcomandoDeGrupo(t *testing.T) {
	dir := t.TempDir()
	p, _, _ := fakePrinter(false)
	_ = p.Start(Options{Command: "dots self update", Phases: names("x"), LogDir: dir}).Finish(nil)
	if logs := readLogs(t, dir); len(logs) != 1 || !strings.HasSuffix(logs[0], "-self-update.log") || !logName.MatchString(filepath.Base(logs[0])) {
		t.Errorf("no se puede confundir con uno de «dots update»; tengo %v", logs)
	}
}
