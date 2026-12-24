package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

// Attach conecta la salida de cmd. En una terminal va directa, sin pasar por dots,
// para que el programa conserve el color, el progreso y las preguntas. Si está
// redirigida (cron, CI, un fichero) no hay nada de eso que perder, así que se copia
// también al log.
//
// Si cmd ya trae un Stderr, recibe además una copia de lo que salga por ahí.
func (ph *Phase) Attach(cmd *exec.Cmd) {
	copyErr := cmd.Stderr
	var stdout, stderr io.Writer = os.Stdout, os.Stderr
	var log *logFile
	if ph != nil {
		p := ph.run.p
		stdout, stderr, log = p.out.w, p.err.w, p.log
	}

	cmd.Stdout = withLog(stdout, log)
	switch {
	case copyErr != nil && log != nil:
		cmd.Stderr = io.MultiWriter(stderr, log, copyErr)
	case copyErr != nil:
		cmd.Stderr = io.MultiWriter(stderr, copyErr)
	case sameFile(stdout, stderr):
		// Mismo sitio (2>&1): un solo canal, para que no se desordene.
		cmd.Stderr = cmd.Stdout
	default:
		cmd.Stderr = withLog(stderr, log)
	}
	// Si un programa deja algo en segundo plano con la salida abierta, no lo
	// esperamos para siempre. Solo cuenta cuando su salida pasa por dots.
	cmd.WaitDelay = 2 * time.Second
}

// withLog devuelve w o, si no es una terminal, w y el log a la vez.
func withLog(w io.Writer, log *logFile) io.Writer {
	if log == nil || isTerminal(w) {
		return w
	}
	return io.MultiWriter(w, log)
}

// sameFile indica si a y b son el mismo fichero abierto.
func sameFile(a, b io.Writer) bool {
	fa, okA := a.(*os.File)
	fb, okB := b.(*os.File)
	if !okA || !okB {
		return false
	}
	ia, errA := fa.Stat()
	ib, errB := fb.Stat()
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

// Block marca dónde empieza y dónde acaba lo que escriben los programas que lanza
// fn, que los conecta con Attach. Devuelve el error de fn.
func (ph *Phase) Block(label string, fn func() error) error {
	if ph == nil {
		return ignoreWaitDelay(fn())
	}
	r, p := ph.run, ph.run.p
	p.say(p.out, func(s stream) string { return "  " + s.paint("┌ "+label, dim) + "\n" })
	if isTerminal(p.out.w) {
		p.note(func(stream) string { return "  (escribe directamente en la terminal)\n" })
	}
	r.bar.set(r.step(), p.out.title(ph.name), label)

	start := p.now()
	err := ignoreWaitDelay(fn())
	took := formatElapsed(p.now().Sub(start))

	r.bar.refresh()
	r.bar.set(r.step(), p.out.title(ph.name), "")
	st, text := Done, "hecho"
	if err != nil {
		st, text = Fail, "ha fallado"
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			text += fmt.Sprintf(" (%v)", exit)
		}
	}
	p.say(p.out, func(s stream) string {
		end := s.icon(st) + " " + text
		if s.log {
			end += ", en " + took
		}
		return "  " + s.paint("└", dim) + " " + s.paint(end, looks[st].color) + "\n"
	})
	return err
}

// ignoreWaitDelay quita el error de haber dejado de esperar a un proceso en segundo
// plano: el programa en sí ha terminado bien.
func ignoreWaitDelay(err error) error {
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}
