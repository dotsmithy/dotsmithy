package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// Printer escribe en stdout y stderr. Todo lo que cuenta dots sale por aquí.
type Printer struct {
	out, err stream
	verbose  bool
	log      *logFile         // nil si esta ejecución no lleva log
	now      func() time.Time // costura para los tests
}

// NewPrinter crea un Printer. Con verbose enseña también, línea a línea, lo que ya
// estaba al día.
func NewPrinter(out, err io.Writer, verbose bool) *Printer {
	return &Printer{out: newStream(out), err: newStream(err), verbose: verbose, now: time.Now}
}

// UseEmoji cambia los símbolos por emojis. Solo en la terminal: lo que vaya a un
// fichero sigue con símbolos.
func (p *Printer) UseEmoji() {
	p.out.emoji = isTerminal(p.out.w)
	p.err.emoji = isTerminal(p.err.w)
}

// OnTerminal indica si la salida normal va a una terminal.
func (p *Printer) OnTerminal() bool { return isTerminal(p.out.w) }

// say escribe en una salida y en el log. render recibe a cuál de los dos va, porque
// en el log no hay color ni emojis.
func (p *Printer) say(to stream, render func(s stream) string) {
	fmt.Fprint(to.w, render(to))
	p.note(render)
}

// note escribe solo en el log.
func (p *Printer) note(render func(s stream) string) {
	if p.log != nil {
		fmt.Fprint(p.log, render(stream{log: true}))
	}
}

// Warn avisa por stderr, fuera de cualquier fase.
func (p *Printer) Warn(text string) {
	p.say(p.err, func(s stream) string { return s.paint("ojo:", yellow) + " " + text + "\n" })
}

// Failure escribe por stderr el error con el que acaba el comando. Si viene de
// una fase, dice cuál y cómo seguir.
func (p *Printer) Failure(err error) { fmt.Fprint(p.err.w, failureText(p.err, err)) }

// failureText es el mensaje de Failure.
func failureText(s stream, err error) string {
	text := s.paint("ups, algo ha fallado", bold, red)
	var pe *PhaseError
	if !errors.As(err, &pe) {
		return fmt.Sprintf("%s: %v\n", text, err)
	}
	if pe.Total > 1 && pe.Index > 0 {
		text += fmt.Sprintf(" en la fase %d de %d (%s), a los %s:\n%v\n",
			pe.Index, pe.Total, pe.Phase, formatElapsed(pe.Elapsed), pe.Err)
	} else {
		text += fmt.Sprintf(": %v\n", pe.Err)
	}
	if pe.Hint != "" {
		text += pe.Hint + "\n"
	}
	if pe.Log != "" && !s.log {
		text += "Log: " + pe.Log + "\n"
	}
	return text
}

// PhaseError es el error de un comando con fases: el original y dónde ha pasado.
type PhaseError struct {
	Phase        string // nombre de la fase
	Index, Total int    // su número (0 si no había empezado ninguna) y cuántas hay
	Elapsed      time.Duration
	Hint         string // cómo seguir (puede ir vacío)
	Log          string // dónde está el log (vacío si no hay)
	Err          error
}

func (e *PhaseError) Error() string { return e.Err.Error() }

func (e *PhaseError) Unwrap() error { return e.Err }

// Options describe un comando: su nombre, sus fases y cómo se despide.
type Options struct {
	Command string      // para el título del resumen, ej. "dots update"
	Phases  []PhaseName // en el orden en que se hacen
	DryRun  bool
	Success string // línea final si va bien, sin el tiempo (vacía: el resultado de la fase)
	Hint    string // qué hacer si falla una fase que no sea la primera
	LogDir  string // dónde dejar el log (vacío: sin log)
	LogInfo string // con qué se ha lanzado, para la cabecera del log
	Bar     bool   // barra fija con la fase en curso, si la terminal puede

	// OnInterrupt se llama si cortan el comando (Ctrl+C), antes de salir: es la ocasión de
	// borrar temporales, porque los defer ya no se ejecutan.
	OnInterrupt func()
}

// Run es la ejecución de un comando. Con una sola fase no hay numeración ni tabla
// de resumen: basta con la línea final.
type Run struct {
	p        *Printer
	opts     Options
	start    time.Time
	phases   []*Phase
	current  *Phase // nil hasta que empieza la primera
	next     int
	warnings int
	skipped  string // por qué no se han hecho las fases que faltan
	advice   string // consejo tras la línea final, si hay avisos
	bar      *bar   // nil si no hay barra
	signals  chan os.Signal
}

// Start abre la ejecución de un comando.
func (p *Printer) Start(opts Options) *Run {
	r := &Run{p: p, opts: opts, start: p.now(), skipped: "sin hacer"}
	for _, name := range opts.Phases {
		r.phases = append(r.phases, &Phase{run: r, name: name, counts: map[State]int{}})
	}
	if opts.LogDir != "" {
		// El nombre lleva solo el subcomando: «dots update» -> update, «dots self update» ->
		// self-update.
		name := strings.ReplaceAll(strings.TrimPrefix(opts.Command, "dots "), " ", "-")
		log, err := openLog(opts.LogDir, name, p.now)
		if err != nil {
			p.Warn(fmt.Sprintf("no he podido crear el log, sigo sin él: %v", err))
		}
		p.log = log
		p.note(func(stream) string {
			return fmt.Sprintf("%s, %s (%s)\n\n", opts.Command, r.start.Format("2006-01-02 15:04:05"), opts.LogInfo)
		})
	}
	// Con una sola fase, la cabecera está ahí mismo: la barra no aporta nada.
	if opts.Bar && len(opts.Phases) > 1 {
		r.bar = newBar(p.out)
	}
	r.watchSignals()
	if opts.DryRun {
		p.say(p.out, func(stream) string { return "dry-run: te enseño lo que haría, sin tocar nada.\n" })
	}
	return r
}

// watchSignals recoloca la barra al cambiar el tamaño de la ventana y, si cortan el
// comando (Ctrl+C), deja la terminal en su sitio y lo apunta en el log antes de salir.
func (r *Run) watchSignals() {
	if r.bar == nil && r.p.log == nil && r.opts.OnInterrupt == nil {
		return
	}
	r.signals = make(chan os.Signal, 4)
	if r.bar != nil {
		signal.Notify(r.signals, syscall.SIGWINCH)
	}
	for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(sig) { // con nohup, por ejemplo, se sigue ignorando
			signal.Notify(r.signals, sig)
		}
	}
	go func(signals <-chan os.Signal) {
		for sig := range signals {
			if sig == syscall.SIGWINCH {
				r.bar.resized()
				continue
			}
			r.bar.stop()
			if r.opts.OnInterrupt != nil {
				r.opts.OnInterrupt()
			}
			r.p.note(func(stream) string { return fmt.Sprintf("\ncortado a medias (%v)\n", sig) })
			// Se sale por la propia señal, como si nadie la hubiera capturado: quien
			// lanzó dots ve lo mismo que siempre.
			signal.Reset(sig)
			_ = syscall.Kill(os.Getpid(), sig.(syscall.Signal))
		}
	}(r.signals)
}

// release suelta lo que se ha puesto al empezar: barra y señales.
func (r *Run) release() {
	if r.signals != nil {
		signal.Stop(r.signals)
		close(r.signals)
		r.signals = nil
	}
	r.bar.stop()
}

// step es el número de la fase en curso: «[5/8]».
func (r *Run) step() string { return fmt.Sprintf("[%d/%d]", r.next, len(r.phases)) }

// Next empieza la siguiente fase y pinta su cabecera.
func (r *Run) Next() *Phase {
	ph := r.phases[r.next]
	r.next++
	r.current = ph
	r.p.say(r.p.out, func(s stream) string {
		text := ""
		if r.next > 1 || r.opts.DryRun {
			text = "\n"
		}
		if len(r.phases) > 1 {
			text += s.paint(r.step(), cyan) + " "
		}
		return text + s.paint(s.title(ph.name), bold) + "\n"
	})
	r.bar.set(r.step(), r.p.out.title(ph.name), "")
	return ph
}

// Warn avisa por stderr de algo que no es de una línea concreta, y lo cuenta para
// el resumen.
func (r *Run) Warn(text string) {
	r.warnings++
	if r.current == nil {
		r.p.Warn(text)
		return
	}
	r.current.warned = true
	r.p.say(r.p.err, func(s stream) string { return "  " + s.symbol(Warn) + " " + text + "\n" })
}

// Skip dice por qué no se van a hacer las fases que quedan, sin que sea un error.
func (r *Run) Skip(reason string) { r.skipped = reason }

// Advise deja un consejo que sale tras la línea final si ha habido avisos.
func (r *Run) Advise(text string) { r.advice = text }

// Finish cierra el comando: pinta el resumen y la línea final. Con error, marca
// la fase en la que se ha parado y lo devuelve con esa información, para que lo
// escriba Printer.Failure.
func (r *Run) Finish(err error) error {
	r.release()
	if r.p.log != nil {
		defer r.p.log.close()
	}
	elapsed := r.p.now().Sub(r.start)
	if err != nil && r.current != nil && r.current.state != Fail {
		r.current.End(Fail, "ha fallado")
	}
	if r.current != nil {
		if len(r.phases) > 1 {
			r.summary()
		}
		// La línea en blanco va a stdout también al fallar: separa el relato del error
		// que sale después por stderr.
		r.p.say(r.p.out, func(stream) string { return "\n" })
	}
	if err == nil {
		r.farewell(elapsed)
		return nil
	}

	pe := &PhaseError{Index: r.next, Total: len(r.phases), Elapsed: elapsed, Err: err}
	if r.current != nil {
		pe.Phase = r.current.name.Name
	}
	if r.next > 1 {
		// Si falla la primera no hay nada hecho: el propio error ya dice qué pasa.
		pe.Hint = r.opts.Hint
	}
	if r.p.log != nil {
		pe.Log = r.p.log.shortPath()
	}
	r.p.note(func(s stream) string { return failureText(s, pe) })
	return pe
}

// summary pinta una fila por fase, también las que no se han hecho.
func (r *Run) summary() {
	title := "Resumen de " + r.opts.Command
	if r.opts.DryRun {
		title += " (dry-run, no he tocado nada)"
	}
	r.p.say(r.p.out, func(s stream) string {
		text := "\n" + s.paint("── "+title+" ──", bold) + "\n"
		for i, ph := range r.phases {
			st, result := ph.state, ph.text
			switch {
			case i >= r.next:
				st, result = None, r.skipped
			case !ph.ended:
				st, result = Done, "hecho"
			}
			text += fmt.Sprintf("  %s %-22s %s\n", s.symbol(st), ph.name.Name, result)
		}
		return text
	})
}

// farewell pinta la línea final de un comando que ha acabado bien.
func (r *Run) farewell(elapsed time.Duration) {
	took := formatElapsed(elapsed)
	warnings := Count(r.warnings, "aviso", "avisos")
	// Sin tabla de resumen, el resultado de la única fase va en esta línea.
	result := ""
	if len(r.phases) == 1 {
		result = r.phases[0].text
	}

	r.p.say(r.p.out, func(s stream) string {
		var line string
		switch {
		case r.opts.DryRun:
			line = s.paint("dry-run:", bold) + " no he tocado nada"
			if result != "" {
				line += " (" + result + ")"
			}
			line += "."
			if r.warnings > 0 {
				line += " Hay " + warnings + "."
			}
		case r.warnings > 0:
			line = s.paint("listo,", bold, yellow) + " pero con " + warnings + ", en " + took
			if result != "" {
				line += " (" + result + ")"
			}
			line += "."
			if r.advice != "" {
				line += " " + r.advice
			}
			if r.p.log != nil && !s.log {
				line += "\nLog: " + r.p.log.shortPath()
			}
		case r.opts.Success != "":
			line = s.paint("listo:", bold, green) + " " + r.opts.Success + " en " + took + "."
		default:
			line = s.paint("listo:", bold, green) + " " + result + ", en " + took + "."
		}
		return line + "\n"
	})
}

// Phase es una fase en marcha. Un *Phase nil vale: no escribe nada (Block ejecuta
// igual), así los paquetes se pueden probar sin salida.
type Phase struct {
	run    *Run
	name   PhaseName
	counts map[State]int
	warned bool

	ended bool
	state State
	text  string
}

// Line cuenta algo que ha pasado, con su estado.
func (ph *Phase) Line(st State, text string) {
	if ph == nil {
		return
	}
	ph.counts[st]++
	if st == Warn {
		ph.warned = true
		ph.run.warnings++
	}
	p := ph.run.p
	p.say(p.out, func(s stream) string { return lineText(s, st, text) })
}

// lineText es una línea de una fase. Lo que no ha cambiado va atenuado entero, para
// que destaque lo demás.
func lineText(s stream, st State, text string) string {
	if st == Same || st == None {
		return "  " + s.paint(s.icon(st)+" "+text, dim) + "\n"
	}
	return "  " + s.symbol(st) + " " + text + "\n"
}

// Same apunta algo que ya estaba al día. En la terminal solo se ve con --verbose (el
// recuento lo da SameTotal); en el log, siempre.
func (ph *Phase) Same(text string) {
	if ph == nil {
		return
	}
	if ph.run.p.verbose {
		ph.Line(Same, text)
		return
	}
	ph.counts[Same]++
	ph.run.p.note(func(s stream) string { return lineText(s, Same, text) })
}

// SameTotal pinta cuántas cosas estaban ya al día, si hay alguna.
func (ph *Phase) SameTotal() {
	if ph == nil || ph.counts[Same] == 0 {
		return
	}
	n := ph.counts[Same]
	ph.Line(Same, fmt.Sprintf("%d ya al día", n))
	ph.counts[Same] = n
}

// Tally suma al recuento de un estado sin escribir nada: para lo que ya se ha
// contado con un bloque.
func (ph *Phase) Tally(st State) {
	if ph != nil {
		ph.counts[st]++
	}
}

// Count devuelve cuántas líneas de ese estado lleva la fase.
func (ph *Phase) Count(st State) int {
	if ph == nil {
		return 0
	}
	return ph.counts[st]
}

// Detail escribe texto de apoyo de la línea anterior, sangrado (por ejemplo, lo
// que ha dicho git de un fallo).
func (ph *Phase) Detail(text string) {
	if ph == nil || text == "" {
		return
	}
	p := ph.run.p
	p.say(p.out, func(stream) string { return "      " + strings.ReplaceAll(text, "\n", "\n      ") + "\n" })
}

// Raw escribe el texto tal cual, sin sangrar: para lo que hay que poder copiar.
func (ph *Phase) Raw(text string) {
	if ph != nil {
		ph.run.p.say(ph.run.p.out, func(stream) string { return text })
	}
}

// End deja el estado y el texto de la fase para el resumen. Si la fase ha avisado
// de algo, sale como aviso aunque el resto haya ido bien.
func (ph *Phase) End(st State, text string) {
	if ph == nil {
		return
	}
	if ph.warned && st != Fail {
		st = Warn
	}
	ph.ended, ph.state, ph.text = true, st, text
}

// Nothing cierra una fase que no tenía nada que hacer, diciendo por qué.
func (ph *Phase) Nothing(why string) {
	ph.Line(None, why)
	ph.End(None, why)
}
