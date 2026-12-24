package ui

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Printer escribe en stdout y stderr. Todo lo que cuenta dots sale por aquí.
type Printer struct {
	out, err stream
	verbose  bool
	now      func() time.Time // costura para los tests
}

// NewPrinter crea un Printer. Con verbose enseña también, línea a línea, lo que ya
// estaba al día.
func NewPrinter(out, err io.Writer, verbose bool) *Printer {
	return &Printer{out: newStream(out), err: newStream(err), verbose: verbose, now: time.Now}
}

// Warn avisa por stderr, fuera de cualquier fase.
func (p *Printer) Warn(text string) {
	fmt.Fprintf(p.err.w, "%s %s\n", p.err.paint("ojo:", yellow), text)
}

// Failure escribe por stderr el error con el que acaba el comando. Si viene de
// una fase, dice cuál y cómo seguir.
func (p *Printer) Failure(err error) {
	head := p.err.paint("ups, algo ha fallado", bold, red)
	var pe *PhaseError
	if !errors.As(err, &pe) {
		fmt.Fprintf(p.err.w, "%s: %v\n", head, err)
		return
	}
	fmt.Fprintf(p.err.w, "%s en la fase %d de %d (%s), a los %s:\n%v\n",
		head, pe.Index, pe.Total, pe.Phase, formatElapsed(pe.Elapsed), pe.Err)
	if pe.Hint != "" {
		fmt.Fprintln(p.err.w, pe.Hint)
	}
}

// PhaseError es el error de un comando con fases: el original y dónde ha pasado.
type PhaseError struct {
	Phase        string // nombre de la fase
	Index, Total int    // su número y cuántas hay
	Elapsed      time.Duration
	Hint         string // cómo seguir (puede ir vacío)
	Err          error
}

func (e *PhaseError) Error() string { return e.Err.Error() }

func (e *PhaseError) Unwrap() error { return e.Err }

// Options describe un comando: su nombre, sus fases y cómo se despide.
type Options struct {
	Command string   // para el título del resumen, ej. "dots update"
	Phases  []string // en el orden en que se hacen
	DryRun  bool
	Success string // línea final si va bien, sin el tiempo (vacía: el resultado de la fase)
	Hint    string // qué hacer si falla una fase que no sea la primera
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
}

// Start abre la ejecución de un comando.
func (p *Printer) Start(opts Options) *Run {
	r := &Run{p: p, opts: opts, start: p.now(), skipped: "sin hacer"}
	for _, name := range opts.Phases {
		r.phases = append(r.phases, &Phase{run: r, name: name, counts: map[State]int{}})
	}
	if opts.DryRun {
		fmt.Fprintln(p.out.w, "dry-run: te enseño lo que haría, sin tocar nada.")
	}
	return r
}

// Next empieza la siguiente fase y pinta su cabecera.
func (r *Run) Next() *Phase {
	ph := r.phases[r.next]
	r.next++
	r.current = ph
	out := r.p.out
	if r.next > 1 || r.opts.DryRun {
		fmt.Fprintln(out.w)
	}
	if len(r.phases) > 1 {
		fmt.Fprintf(out.w, "%s ", out.paint(fmt.Sprintf("[%d/%d]", r.next, len(r.phases)), cyan))
	}
	fmt.Fprintln(out.w, out.paint(ph.name, bold))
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
	fmt.Fprintf(r.p.err.w, "  %s %s\n", r.p.err.symbol(Warn), text)
}

// Skip dice por qué no se van a hacer las fases que quedan, sin que sea un error.
func (r *Run) Skip(reason string) { r.skipped = reason }

// Advise deja un consejo que sale tras la línea final si ha habido avisos.
func (r *Run) Advise(text string) { r.advice = text }

// Finish cierra el comando: pinta el resumen y la línea final. Con error, marca
// la fase en la que se ha parado y lo devuelve con esa información, para que lo
// escriba Printer.Failure.
func (r *Run) Finish(err error) error {
	elapsed := r.p.now().Sub(r.start)
	many := len(r.phases) > 1
	if err != nil && r.current != nil && r.current.state != Fail {
		r.current.End(Fail, "ha fallado")
	}
	if many {
		r.summary()
	}
	// La línea en blanco va a stdout también al fallar: separa el relato del error
	// que sale después por stderr.
	fmt.Fprintln(r.p.out.w)
	if err != nil {
		if !many || r.current == nil {
			return err
		}
		pe := &PhaseError{Phase: r.current.name, Index: r.next, Total: len(r.phases), Elapsed: elapsed, Err: err}
		if r.next > 1 {
			// Si falla la primera no hay nada hecho: el propio error ya dice qué pasa.
			pe.Hint = r.opts.Hint
		}
		return pe
	}
	r.farewell(elapsed)
	return nil
}

// summary pinta una fila por fase, también las que no se han hecho.
func (r *Run) summary() {
	out := r.p.out
	title := "Resumen de " + r.opts.Command
	if r.opts.DryRun {
		title += " (dry-run, no he tocado nada)"
	}
	fmt.Fprintf(out.w, "\n%s\n", out.paint("── "+title+" ──", bold))
	for i, ph := range r.phases {
		st, text := ph.state, ph.text
		switch {
		case i >= r.next:
			st, text = None, r.skipped
		case !ph.ended:
			st, text = Done, "hecho"
		}
		fmt.Fprintf(out.w, "  %s %-22s %s\n", out.symbol(st), ph.name, text)
	}
}

// farewell pinta la línea final de un comando que ha acabado bien.
func (r *Run) farewell(elapsed time.Duration) {
	out := r.p.out
	took := formatElapsed(elapsed)
	warnings := Count(r.warnings, "aviso", "avisos")
	// Sin tabla de resumen, el resultado de la única fase va en esta línea.
	result := ""
	if len(r.phases) == 1 {
		result = r.phases[0].text
	}

	var line string
	switch {
	case r.opts.DryRun:
		line = out.paint("dry-run:", bold) + " no he tocado nada"
		if result != "" {
			line += " (" + result + ")"
		}
		line += "."
		if r.warnings > 0 {
			line += " Hay " + warnings + "."
		}
	case r.warnings > 0:
		line = out.paint("listo,", bold, yellow) + " pero con " + warnings + ", en " + took
		if result != "" {
			line += " (" + result + ")"
		}
		line += "."
		if r.advice != "" {
			line += " " + r.advice
		}
	case r.opts.Success != "":
		line = out.paint("listo:", bold, green) + " " + r.opts.Success + " en " + took + "."
	default:
		line = out.paint("listo:", bold, green) + " " + result + ", en " + took + "."
	}
	fmt.Fprintln(out.w, line)
}

// Phase es una fase en marcha. Un *Phase nil vale: no escribe nada (Block ejecuta
// igual), así los paquetes se pueden probar sin salida.
type Phase struct {
	run    *Run
	name   string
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
	out := ph.run.p.out
	if st == Same || st == None {
		// Lo que no ha cambiado va atenuado entero, para que destaque lo demás.
		fmt.Fprintf(out.w, "  %s\n", out.paint(looks[st].symbol+" "+text, dim))
		return
	}
	fmt.Fprintf(out.w, "  %s %s\n", out.symbol(st), text)
}

// Same apunta algo que ya estaba al día. Solo se ve con --verbose; el recuento lo
// da SameTotal.
func (ph *Phase) Same(text string) {
	if ph == nil {
		return
	}
	if ph.run.p.verbose {
		ph.Line(Same, text)
		return
	}
	ph.counts[Same]++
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
	for _, l := range strings.Split(text, "\n") {
		fmt.Fprintf(ph.run.p.out.w, "      %s\n", l)
	}
}

// Raw escribe el texto tal cual, sin sangrar: para lo que hay que poder copiar.
func (ph *Phase) Raw(text string) {
	if ph != nil {
		fmt.Fprint(ph.run.p.out.w, text)
	}
}

// Block marca dónde empieza y dónde acaba lo que escribe otro programa. fn lo
// lanza con la salida directa a la terminal; Block no la toca. Devuelve el error
// de fn tal cual.
func (ph *Phase) Block(label string, fn func() error) error {
	if ph == nil {
		return fn()
	}
	out := ph.run.p.out
	fmt.Fprintf(out.w, "  %s\n", out.paint("┌ "+label, dim))
	err := fn()
	end := out.paint("✓ hecho", green)
	if err != nil {
		text := "✗ ha fallado"
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			text += fmt.Sprintf(" (%v)", exit)
		}
		end = out.paint(text, red)
	}
	fmt.Fprintf(out.w, "  %s %s\n", out.paint("└", dim), end)
	return err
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
