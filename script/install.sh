#!/usr/bin/env bash
#
# Lanzador del instalador: baja el de la última versión publicada y lo ejecuta.
#
# Está aquí porque esta ruta de main fue durante un tiempo la URL para instalar
# dotsmithy, y sigue circulando. Así, quien la use se lleva también el instalador
# publicado, y no el que haya en main, que puede ir por delante. La URL buena es:
#   curl -fsSL https://github.com/dotsmithy/dotsmithy/releases/latest/download/install.sh | bash
#
# El instalador de verdad está en script/installer.sh, y es el que va en cada
# Release con el nombre install.sh. Los argumentos y las variables (DOTS_VERSION,
# DOTS_BIN...) le llegan tal cual.
#
# Ojo: lo que cambies aquí le llega a la gente al mergear, sin esperar a una versión.

set -euo pipefail

# De dónde sale el instalador (se puede cambiar para los tests).
DOTS_INSTALLER_URL="${DOTS_INSTALLER_URL:-https://github.com/dotsmithy/dotsmithy/releases/latest/download/install.sh}"

# die aborta con un mensaje de error por stderr.
die() {
	printf 'ups: %s\n' "$*" >&2
	exit 1
}

# fetch_to guarda una URL en un fichero (con curl o wget, lo que haya).
fetch_to() {
	local url="$1" dest="$2"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$dest" "$url"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$dest" "$url"
	else
		die "necesito «curl» o «wget» para bajar el instalador."
	fi
}

main() {
	# tmp es global a propósito: la trap EXIT se ejecuta fuera de main.
	tmp="$(mktemp -d)"
	trap 'rm -rf "${tmp:-}"' EXIT

	# Primero a un fichero y luego se ejecuta: si la descarga se corta, no se queda
	# a medio ejecutar.
	fetch_to "$DOTS_INSTALLER_URL" "$tmp/install.sh" ||
		die "no he podido bajar el instalador de $DOTS_INSTALLER_URL"
	bash "$tmp/install.sh" "$@"
}

main "$@"
