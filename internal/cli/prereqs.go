package cli

import (
	"fmt"
	"os/exec"
	"strings"

	"go.kreikol.dev/dotsmithy/internal/packages"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// Las herramientas de base que init necesita para bajar el contenido. En una
// máquina recién instalada pueden faltar (una Fedora limpia no siempre trae git),
// y sin ellas el clone ni arranca. init las comprueba antes de clonar y, si
// faltan, las instala con el gestor de paquetes del sistema.

// requiredTool relaciona un comando con el paquete del sistema que lo trae.
type requiredTool struct {
	cmd string // nombre del ejecutable a buscar en el PATH
	pkg string // paquete que lo instala
}

// cloneTools son las herramientas que hacen falta para clonar cualquier remoto.
// git-core es el git de línea de comandos sin extras (sin perl ni documentación):
// lo mínimo para clonar. Si el contenido declara el paquete git completo, ya se
// instalará luego con el resto de paquetes.
var cloneTools = []requiredTool{
	{cmd: "git", pkg: "git-core"},
}

// sshTools son las que además hacen falta para clonar por SSH: el cliente que
// usa git, ssh-keygen para crear la clave y ssh-keyscan para confiar en el host.
var sshTools = []requiredTool{
	{cmd: "ssh", pkg: "openssh-clients"},
	{cmd: "ssh-keygen", pkg: "openssh-clients"},
	{cmd: "ssh-keyscan", pkg: "openssh-clients"},
}

// Costuras para los tests: buscar un comando e instalar paquetes del sistema.
var (
	lookPath = exec.LookPath
	// installSystemPackages instala paquetes con el gestor de la plataforma. Antes
	// de clonar aún no hay manifiesto, así que no se puede preguntar qué gestor
	// declara el contenido: se usa el del sistema. Hoy es dnf (Fedora); si
	// algún día se soporta otra plataforma, su gestor se elige aquí.
	installSystemPackages = func(pkgs []string, ph *ui.Phase) error {
		mgr, ok := packages.Get("dnf")
		if !ok {
			return fmt.Errorf("no sé instalar paquetes en este sistema")
		}
		return mgr.Install(pkgs, ph)
	}
)

// toolsForRemote devuelve las herramientas que hacen falta para clonar remote.
func toolsForRemote(remote string) []requiredTool {
	tools := append([]requiredTool{}, cloneTools...)
	if isSSHRemote(remote) {
		tools = append(tools, sshTools...)
	}
	return tools
}

// missingTools devuelve los comandos que no están en el PATH y los paquetes (sin
// repetir, en orden) que hay que instalar para tenerlos.
func missingTools(tools []requiredTool) (cmds, pkgs []string) {
	seen := map[string]bool{}
	for _, t := range tools {
		if _, err := lookPath(t.cmd); err == nil {
			continue
		}
		cmds = append(cmds, t.cmd)
		if !seen[t.pkg] {
			seen[t.pkg] = true
			pkgs = append(pkgs, t.pkg)
		}
	}
	return cmds, pkgs
}

// ensureTools se asegura de que están las herramientas dadas. Si falta alguna,
// avisa y la instala (con sudo si no somos root, así que puede pedir la
// contraseña). En dry-run solo cuenta lo que instalaría. Si tras instalar sigue
// faltando algo, aborta con un error claro: sin ellas no se puede seguir.
func ensureTools(ph *ui.Phase, tools []requiredTool, dry bool) error {
	cmds, pkgs := missingTools(tools)
	if len(cmds) == 0 {
		return nil
	}
	list := strings.Join(cmds, ", ")
	if dry {
		ph.Line(ui.Info, fmt.Sprintf("te faltan %s; instalaría %s", list, strings.Join(pkgs, " ")))
		return nil
	}
	ph.Line(ui.Info, fmt.Sprintf("te faltan %s y los necesito para bajar tu contenido; te los instalo", list))
	if err := installSystemPackages(pkgs, ph); err != nil {
		return fmt.Errorf("no he podido instalar %s; instálalo a mano y vuelve a lanzar init: %w", strings.Join(pkgs, " "), err)
	}
	if still, _ := missingTools(tools); len(still) > 0 {
		return fmt.Errorf("he instalado %s pero sigo sin encontrar %s en el PATH", strings.Join(pkgs, " "), strings.Join(still, ", "))
	}
	return nil
}
