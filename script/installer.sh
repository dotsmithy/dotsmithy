#!/usr/bin/env bash
#
# Shim de bootstrap de dotsmithy.
#
# Es lo ÚNICO que va en bash, y su único trabajo es: en una máquina limpia, bajar
# el binario del motor desde las Releases de GitHub, comprobar que ha llegado bien
# (contra el checksums.txt de la release), dejarlo instalado (con los mandos «dots»
# y su atajo «ds») y, si le pasas argumentos, ceder el control a «dots init».
#
# Si ya tenías dots instalado en el mismo sitio, lo actualiza: te dice de qué
# versión a qué versión has pasado y te sugiere «dots update» en vez de «init».
# Tu estado (perfil, contenido) no se toca.
#
# Va en cada Release con el nombre install.sh, y la gente se baja el de la última.
# script/install.sh es solo un lanzador que lleva hasta él.
#
# OJO: las reglas para elegir, bajar y comprobar el paquete están también en Go, en
# internal/selfupdate (es lo que usa «dots self update»). Si cambias una aquí, cámbiala
# allí y añade el caso al test de paridad (internal/cli/selfupdate_parity_test.go).
#
# Uso típico (una línea, en una Fedora recién puesta):
#   curl -fsSL https://github.com/dotsmithy/dotsmithy/releases/latest/download/install.sh | bash
# Y luego:
#   dots init --profile <perfil> --remote <url-ssh-del-contenido>
#
# Variables que puedes tunear:
#   DOTS_VERSION      versión a instalar (ej. v0.1.0-alpha; por defecto: la última)
#   DOTS_BIN          dónde instalar los binarios (por defecto: ~/.local/bin)
#   DOTS_RELEASE_URL  URL de metadatos de la release (uso interno/tests; por
#                     defecto se resuelve contra la API de GitHub)

set -euo pipefail

readonly REPO="dotsmithy/dotsmithy"
readonly BIN_NAME="dots"
readonly ALIAS_NAME="ds"

# Directorio de instalación de los binarios.
DOTS_BIN="${DOTS_BIN:-$HOME/.local/bin}"
# Versión a instalar (vacío = última).
DOTS_VERSION="${DOTS_VERSION:-}"
# URL de metadatos de la release (override para tests). Vacío = API de GitHub.
DOTS_RELEASE_URL="${DOTS_RELEASE_URL:-}"

# say imprime un mensaje al usuario, en tono cercano.
say() {
	printf '  %s\n' "$*"
}

# die aborta con un mensaje de error por stderr.
die() {
	printf 'ups: %s\n' "$*" >&2
	exit 1
}

# need_cmd comprueba que una herramienta imprescindible está disponible.
need_cmd() {
	command -v "$1" >/dev/null 2>&1 || die "me falta «$1» para poder seguir."
}

# detect_arch mapea la arquitectura de la máquina al nombre que usan los assets.
detect_arch() {
	local arch
	arch="$(uname -m)"
	case "$arch" in
	x86_64 | amd64) printf 'amd64' ;;
	aarch64 | arm64) printf 'arm64' ;;
	*) die "arquitectura no soportada todavía: $arch" ;;
	esac
}

# detect_os mapea el sistema operativo al nombre que usan los assets.
detect_os() {
	local os
	os="$(uname -s)"
	case "$os" in
	Linux) printf 'linux' ;;
	*) die "sistema no soportado todavía: $os" ;;
	esac
}

# fetch vuelca una URL a stdout (con curl o wget, lo que haya). Soporta file://
# para poder testear sin red.
fetch() {
	local url="$1"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$url"
	else
		wget -qO- "$url"
	fi
}

# fetch_to guarda una URL en un fichero.
fetch_to() {
	local url="$1" dest="$2"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$dest" "$url"
	else
		wget -qO "$dest" "$url"
	fi
}

# installed_version devuelve la versión de un binario de dots ya instalado
# (lo que dice «dots --version», sin el nombre), o «desconocida» si no responde.
installed_version() {
	local out
	out="$("$1" --version 2>/dev/null)" || out=""
	out="${out##* }"
	printf '%s' "${out:-desconocida}"
}

# release_metadata_url devuelve la URL de la que sacar los metadatos de la
# release (la última, o la de DOTS_VERSION), o el override de DOTS_RELEASE_URL.
release_metadata_url() {
	if [ -n "$DOTS_RELEASE_URL" ]; then
		printf '%s' "$DOTS_RELEASE_URL"
	elif [ -n "$DOTS_VERSION" ]; then
		printf 'https://api.github.com/repos/%s/releases/tags/%s' "$REPO" "$DOTS_VERSION"
	else
		printf 'https://api.github.com/repos/%s/releases/latest' "$REPO"
	fi
}

# asset_url saca, de los metadatos de la release, la URL de descarga del primer
# fichero que acabe como dice el patrón (una regex). Si no hay ninguno, no imprime
# nada: quien llama decide qué contar.
asset_url() {
	local meta="$1" pattern="$2"
	printf '%s\n' "$meta" |
		grep -oE '"browser_download_url"[ ]*:[ ]*"[^"]+"' |
		cut -d'"' -f4 |
		grep -E "${pattern}\$" |
		head -1 || true
}

# expected_checksum busca un fichero por su nombre en un checksums.txt y devuelve la
# suma que le toca, o nada si no está. La lista trae también los demás ficheros de
# la release, así que «sha256sum -c» sobre toda ella no nos vale.
expected_checksum() {
	local sums="$1" wanted="$2" sum name
	while read -r sum name || [ -n "$sum" ]; do
		# El «*» delante del nombre es como sha256sum marca el modo binario.
		if [ "${name#\*}" = "$wanted" ]; then
			printf '%s' "$sum"
			return
		fi
	done <"$sums"
}

# verify_package comprueba que el paquete descargado es el que dice checksums.txt.
# Ante cualquier duda, para: sin poder comprobarlo no se instala nada.
#
# Esto detecta una descarga cortada o corrupta, no que alguien haya cambiado los
# ficheros de la release: para eso está la firma, que se comprueba con «gh».
verify_package() {
	local file="$1" name="$2" sums="$3" expected actual
	expected="$(expected_checksum "$sums" "$name")"
	[ -n "$expected" ] ||
		die "$name no aparece en checksums.txt, así que no puedo comprobarlo. No he instalado nada."
	actual="$(sha256sum <"$file")" || die "no he podido calcular el checksum de $name. No he instalado nada."
	actual="${actual%% *}"
	[ "$actual" = "$expected" ] ||
		die "el checksum de $name no coincide: la descarga ha llegado mal. No he instalado nada; prueba otra vez."
}

main() {
	need_cmd uname
	need_cmd install
	need_cmd tar
	need_cmd sha256sum
	if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
		die "necesito «curl» o «wget» para bajar el motor."
	fi

	local os arch meta url sums_url package
	os="$(detect_os)"
	arch="$(detect_arch)"

	# ¿Ya había un dots en el destino? Entonces esto es una actualización.
	local previous=""
	if [ -x "$DOTS_BIN/$BIN_NAME" ]; then
		previous="$(installed_version "$DOTS_BIN/$BIN_NAME")"
		say "ya tienes dotsmithy ${previous}; lo actualizo a ${DOTS_VERSION:-la última versión} (${os}/${arch})…"
	else
		say "instalando dotsmithy para ${os}/${arch} (${DOTS_VERSION:-última versión})…"
	fi
	meta="$(fetch "$(release_metadata_url)")" || die "no he podido consultar la release."
	url="$(asset_url "$meta" "_${os}_${arch}\.tar\.gz")"
	[ -n "$url" ] || die "no encuentro un binario para ${os}/${arch} en la release."
	sums_url="$(asset_url "$meta" "/checksums\.txt")"
	[ -n "$sums_url" ] ||
		die "la release no trae checksums.txt, así que no puedo comprobar la descarga. No he instalado nada."
	package="${url##*/}"

	# tmp es global a propósito: la trap EXIT se ejecuta en scope global, así que
	# no puede ser una variable local de main. El ${tmp:-} evita fallos si la trap
	# saltara antes de asignarlo (con set -u).
	tmp="$(mktemp -d)"
	trap 'rm -rf "${tmp:-}"' EXIT

	say "bajando $url"
	fetch_to "$url" "$tmp/dots.tar.gz" || die "falló la descarga del binario."
	fetch_to "$sums_url" "$tmp/checksums.txt" ||
		die "no he podido bajar checksums.txt para comprobar la descarga. No he instalado nada."
	# Antes de descomprimir: hasta aquí no se ha tocado nada fuera de $tmp.
	verify_package "$tmp/dots.tar.gz" "$package" "$tmp/checksums.txt"
	say "checksum comprobado"
	tar -xzf "$tmp/dots.tar.gz" -C "$tmp" || die "no he podido descomprimir el binario."
	[ -f "$tmp/$BIN_NAME" ] || die "el paquete no trae el binario «$BIN_NAME»."

	mkdir -p "$DOTS_BIN"
	install -m 0755 "$tmp/$BIN_NAME" "$DOTS_BIN/$BIN_NAME"
	ln -sf "$BIN_NAME" "$DOTS_BIN/$ALIAS_NAME"
	say "instalado: $DOTS_BIN/$BIN_NAME (+ atajo «$ALIAS_NAME»)"

	# Aviso si el destino no está en el PATH.
	case ":$PATH:" in
	*":$DOTS_BIN:"*) : ;;
	*) say "ojo: $DOTS_BIN no está en tu PATH; añádelo para usar «$BIN_NAME»." ;;
	esac

	# Si te han pasado argumentos, cedemos el control a «dots init». Si no, te
	# decimos cómo seguir (no forzamos un init a ciegas).
	if [ "$#" -gt 0 ]; then
		exec "$DOTS_BIN/$BIN_NAME" init "$@"
	fi

	# Actualización: decimos de dónde a dónde y que lo siguiente es update.
	if [ -n "$previous" ]; then
		local current
		current="$(installed_version "$DOTS_BIN/$BIN_NAME")"
		if [ "$previous" = "$current" ]; then
			say "ya tenías la ${current}; la he reinstalado tal cual."
		else
			say "actualizado: ${previous} → ${current}"
		fi
		say "tu perfil y tu contenido siguen como estaban. Para traer lo último de tu contenido:"
		say "  $BIN_NAME update"
		return
	fi
	say "ahora arranca tu entorno con:"
	say "  $BIN_NAME init --profile <perfil> --remote <url-ssh-del-contenido>"
}

main "$@"
