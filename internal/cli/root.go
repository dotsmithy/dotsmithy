// Paquete cli define el árbol de comandos del motor (raíz dots + subcomandos).
//
// Cada subcomando vive en su fichero: declara su interfaz (nombre, ayuda, flags)
// y orquesta los paquetes de internal/, que son los que hacen el trabajo.
package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// Flags globales, compartidos por todos los subcomandos. Se resuelven una vez
// y la lógica de cada comando los consulta.
var (
	// dryRun: enseña qué haría sin tocar nada. Clave para probar sin miedo.
	dryRun bool
	// assumeYes: no pregunta nada (modo no interactivo, para CI y scripts).
	assumeYes bool
	// verbose: saca más detalle de lo que va pasando.
	verbose bool
)

// version la inyecta el linker en los builds de release (goreleaser, vía -X).
// En builds de desarrollo se queda como "dev".
var version = "dev"

// rootCmd es la raíz del árbol. El binario canónico es "dots" (con alias "ds"
// creado por el instalador como symlink).
var rootCmd = &cobra.Command{
	Use:   "dots",
	Short: "dotsmithy: la herrería de tus dotfiles",
	Long: `dots es el motor de dotsmithy: despliega tus dotfiles (modelo Stow),
gestiona paquetes, perfiles de máquina, hooks y externals.

El motor es genérico y no guarda nada personal: tu contenido (dotfiles, listas
de paquetes, perfiles) vive en un repo aparte y se engancha por el manifiesto
dots.yaml.`,
	// Silenciamos el uso/errores automáticos: los gestionamos nosotros para
	// dar mensajes coloquiales y en castellano.
	SilenceUsage:  true,
	SilenceErrors: true,
	Version:       version,
	// Un argumento suelto en la raíz es un comando que no existe: lo decimos en
	// castellano (y sugerimos el parecido). Sin argumentos, enseña la ayuda.
	Args: subcommandArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return cmd.Help()
	},
}

// Execute arranca la CLI. Es el único símbolo que main necesita.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "ups, algo ha fallado:", err)
		os.Exit(1)
	}
}

func init() {
	// Flags globales (persistentes: valen para la raíz y todos los hijos).
	rootCmd.PersistentFlags().BoolVarP(&dryRun, "dry-run", "n", false,
		"enseña qué haría sin tocar nada")
	rootCmd.PersistentFlags().BoolVarP(&assumeYes, "yes", "y", false,
		"no pregunta nada (modo no interactivo)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false,
		"saca más detalle de lo que va pasando")

	// Registro de los subcomandos del motor.
	rootCmd.AddCommand(
		newInitCmd(),
		newLinkCmd(),
		newUpdateCmd(),
		newAddCmd(),
		newSyncCmd(),
		newExternalsCmd(),
		newStatusCmd(),
	)

	// Textos de cobra/pflag en castellano (plantilla de uso, errores de flags,
	// help, completion…). Va después de registrar los subcomandos.
	localize(rootCmd)
}

// Root devuelve la raíz del árbol de comandos, ya completa y en castellano
// (subcomandos, plantilla de uso, completion...). La usa tools/docgen para
// generar la referencia de comandos a partir de la propia ayuda.
func Root() *cobra.Command {
	return rootCmd
}
