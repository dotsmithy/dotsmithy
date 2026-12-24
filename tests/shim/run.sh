#!/usr/bin/env bash
#
# Test del instalador (script/installer.sh) con la descarga MOCKEADA vía file://, sin
# red ni release real. Comprueba que resuelve el asset del os/arch, descarga, extrae
# e instala dots + ds, que cede a «dots init» cuando se le pasan argumentos, que
# distingue una instalación nueva de una actualización y que, si no puede comprobar
# el checksum, se para sin tocar nada. Al final prueba el lanzador (script/install.sh).
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"

fail() {
	printf 'FALLO: %s\n' "$*" >&2
	exit 1
}

os=linux
case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) fail "arquitectura no contemplada en el test: $(uname -m)" ;;
esac

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Binario «dots» de mentira: un script que imprime sus argumentos, para poder
# comprobar que es el que instaló el shim y que init recibe lo que toca. Con
# --version responde como el de verdad («dots <versión>»).
mkdir -p "$work/pkg"
cat >"$work/pkg/dots" <<'EOF'
#!/usr/bin/env bash
if [ "${1:-}" = "--version" ]; then echo "dots 0.1.0-alpha"; exit 0; fi
echo "FAKE-DOTS $*"
EOF
chmod +x "$work/pkg/dots"
pkg="dotsmithy_0.1.0-alpha_${os}_${arch}.tar.gz"
tar -C "$work/pkg" -czf "$work/$pkg" dots

# Sumas de la release: como en una de verdad, con más ficheros que el nuestro.
{
	echo "$(printf 'otro' | sha256sum | cut -d' ' -f1)  dotsmithy_0.1.0-alpha_linux_ppc64.tar.gz"
	echo "$(sha256sum <"$work/$pkg" | cut -d' ' -f1)  $pkg"
	echo "$(printf 'instalador' | sha256sum | cut -d' ' -f1)  install.sh"
} >"$work/checksums.txt"

# Metadatos de release simulados: incluyen un asset decoy de otra arch para
# comprobar que el shim filtra por el os/arch correcto.
cat >"$work/release.json" <<EOF
{
  "tag_name": "v0.1.0-alpha",
  "assets": [
    { "browser_download_url": "file://$work/checksums.txt" },
    { "browser_download_url": "file://$work/dotsmithy_0.1.0-alpha_linux_ppc64.tar.gz" },
    { "browser_download_url": "file://$work/$pkg" }
  ]
}
EOF

# 1) Sin argumentos: instala y NO ejecuta init.
bin="$work/bin"
out="$(DOTS_RELEASE_URL="file://$work/release.json" DOTS_BIN="$bin" bash "$ROOT/script/installer.sh")"
[ -x "$bin/dots" ] || fail "no se instaló dots"
grep -q "dots init --profile" <<<"$out" || fail "en una instalación nueva debería sugerir init"
if grep -q "actualizado" <<<"$out"; then fail "una instalación nueva no es una actualización"; fi
[ -L "$bin/ds" ] || fail "no se creó el atajo ds (symlink)"
[ "$("$bin/dots" hola)" = "FAKE-DOTS hola" ] || fail "el dots instalado no funciona"

# 2) Con argumentos: cede el control a «dots init <args>».
bin2="$work/bin2"
out="$(DOTS_RELEASE_URL="file://$work/release.json" DOTS_BIN="$bin2" \
	bash "$ROOT/script/installer.sh" --profile laptop --remote git@x:y.git 2>/dev/null)"
grep -q "FAKE-DOTS init --profile laptop --remote git@x:y.git" <<<"$out" ||
	fail "el shim no cede a «dots init» con los argumentos"

# 3) Encima de otra versión: es una actualización (de dónde a dónde, y update).
bin3="$work/bin3"
mkdir -p "$bin3"
printf '#!/usr/bin/env bash\necho "dots 0.0.9"\n' >"$bin3/dots"
chmod +x "$bin3/dots"
out="$(DOTS_RELEASE_URL="file://$work/release.json" DOTS_BIN="$bin3" bash "$ROOT/script/installer.sh")"
grep -q "actualizado: 0.0.9 → 0.1.0-alpha" <<<"$out" || fail "debería decir de qué versión a qué versión; dijo: $out"
grep -q "dots update" <<<"$out" || fail "en una actualización debería sugerir update"
if grep -q "dots init" <<<"$out"; then fail "en una actualización no debería sugerir init"; fi

# 4) Encima de la misma versión: lo dice, sin hablar de actualizar.
out="$(DOTS_RELEASE_URL="file://$work/release.json" DOTS_BIN="$bin3" bash "$ROOT/script/installer.sh")"
grep -q "ya tenías la 0.1.0-alpha" <<<"$out" || fail "debería decir que ya tenía esa versión; dijo: $out"

# expect_refusal <caso> <carpeta de la release> <texto> [PATH]: el instalador tiene que
# fallar diciendo <texto>, tanto en una máquina limpia (no deja nada) como encima de
# otro dots (que se queda como estaba).
expect_refusal() {
	local name="$1" release="$2" text="$3" path="${4:-$PATH}" fresh old err
	fresh="$(mktemp -d "$work/fresh.XXXX")/bin"
	if err="$(PATH="$path" DOTS_RELEASE_URL="file://$release/release.json" DOTS_BIN="$fresh" \
		bash "$ROOT/script/installer.sh" 2>&1)"; then
		fail "$name: debería haberse parado; dijo: $err"
	fi
	grep -q "$text" <<<"$err" || fail "$name: no explica qué ha pasado; dijo: $err"
	[ ! -e "$fresh" ] || fail "$name: ha dejado algo instalado"

	old="$(mktemp -d "$work/old.XXXX")"
	printf '#!/usr/bin/env bash\necho "dots 0.0.9"\n' >"$old/dots"
	chmod +x "$old/dots"
	if err="$(PATH="$path" DOTS_RELEASE_URL="file://$release/release.json" DOTS_BIN="$old" \
		bash "$ROOT/script/installer.sh" 2>&1)"; then
		fail "$name: la actualización debería haberse parado"
	fi
	grep -q "$text" <<<"$err" || fail "$name: al actualizar no explica qué ha pasado; dijo: $err"
	[ "$("$old/dots" --version)" = "dots 0.0.9" ] || fail "$name: se ha perdido el dots anterior"
	[ "$(ls "$old")" = "dots" ] || fail "$name: ha dejado restos junto al dots anterior"
}

# clone_release <carpeta>: copia la release simulada, para estropearla a gusto.
clone_release() {
	mkdir -p "$1"
	cp "$work/$pkg" "$work/checksums.txt" "$1/"
	sed "s#file://$work/#file://$1/#" "$work/release.json" >"$1/release.json"
}

# path_without <carpeta> <comando>: un PATH con todo lo que usa el instalador menos
# ese comando.
path_without() {
	local dir="$1" missing="$2" cmd
	mkdir -p "$dir"
	for cmd in bash uname install tar gzip grep cut head mktemp rm mkdir ln sha256sum curl; do
		if [ "$cmd" != "$missing" ]; then ln -s "$(command -v "$cmd")" "$dir/$cmd"; fi
	done
}

# 5) Paquete alterado: sigue siendo un tar.gz válido, pero no es el de la lista.
clone_release "$work/tampered"
mkdir -p "$work/evil"
printf '#!/usr/bin/env bash\necho "dots 6.6.6"\n' >"$work/evil/dots"
chmod +x "$work/evil/dots"
tar -C "$work/evil" -czf "$work/tampered/$pkg" dots
expect_refusal "paquete alterado" "$work/tampered" "no coincide"

# 6) La release no trae checksums.txt.
clone_release "$work/nosums"
grep -v 'checksums\.txt' "$work/release.json" | sed "s#file://$work/#file://$work/nosums/#" >"$work/nosums/release.json"
expect_refusal "sin checksums" "$work/nosums" "no trae checksums.txt"

# 7) Dice que lo trae, pero no se puede bajar.
clone_release "$work/lostsums"
rm "$work/lostsums/checksums.txt"
expect_refusal "checksums sin descargar" "$work/lostsums" "no he podido bajar checksums.txt"

# 8) Nuestro paquete no está en la lista.
clone_release "$work/unlisted"
grep -v "$pkg" "$work/checksums.txt" >"$work/unlisted/checksums.txt"
expect_refusal "paquete sin listar" "$work/unlisted" "no aparece en checksums.txt"

# 9) No hay sha256sum en la máquina.
path_without "$work/path-nosha" sha256sum
expect_refusal "sin sha256sum" "$work" "me falta «sha256sum»" "$work/path-nosha"

# 10) Sin curl, con wget. El de verdad no entiende file://, así que va uno de mentira
# que admite solo las dos formas en que lo llamamos (-qO- URL y -qO FICHERO URL).
path_without "$work/path-wget" curl
cat >"$work/path-wget/wget" <<EOF
#!$(command -v bash)
case "\$1" in
-qO-) exec $(command -v cat) "\${2#file://}" ;;
-qO) exec $(command -v cat) "\${3#file://}" >"\$2" ;;
*) exit 2 ;;
esac
EOF
chmod +x "$work/path-wget/wget"
PATH="$work/path-wget" DOTS_RELEASE_URL="file://$work/release.json" DOTS_BIN="$work/bin-wget" \
	bash "$ROOT/script/installer.sh" >/dev/null || fail "con wget debería instalar igual"
[ "$("$work/bin-wget/dots" hola)" = "FAKE-DOTS hola" ] || fail "el dots instalado con wget no funciona"
expect_refusal "paquete alterado, con wget" "$work/tampered" "no coincide" "$work/path-wget"

# 11) El lanzador de la URL antigua, por la entrada estándar como en «curl … | bash»:
# pasa los argumentos y las variables al instalador publicado, con curl y con wget.
for path in "$PATH" "$work/path-wget"; do
	launched="$(mktemp -d "$work/launched.XXXX")"
	out="$(PATH="$path" DOTS_INSTALLER_URL="file://$ROOT/script/installer.sh" \
		DOTS_RELEASE_URL="file://$work/release.json" DOTS_BIN="$launched" \
		bash -s -- --profile laptop <"$ROOT/script/install.sh")" || fail "el lanzador ha fallado"
	grep -q "FAKE-DOTS init --profile laptop" <<<"$out" || fail "el lanzador no pasa los argumentos; dijo: $out"
	[ -x "$launched/dots" ] || fail "el lanzador no respeta DOTS_BIN"
done

# 12) El lanzador falla si no puede bajar el instalador, y si el instalador falla.
if out="$(DOTS_INSTALLER_URL="file://$work/no-existe" bash "$ROOT/script/install.sh" 2>&1)"; then
	fail "el lanzador debería fallar si no baja el instalador"
fi
grep -q "no he podido bajar el instalador" <<<"$out" || fail "el lanzador no explica el fallo; dijo: $out"
if DOTS_INSTALLER_URL="file://$ROOT/script/installer.sh" DOTS_BIN="$work/bin-launcher" \
	DOTS_RELEASE_URL="file://$work/tampered/release.json" \
	bash "$ROOT/script/install.sh" >/dev/null 2>&1; then
	fail "el lanzador debería fallar si falla el instalador"
fi
[ ! -e "$work/bin-launcher" ] || fail "el lanzador ha dejado algo instalado tras un fallo"

echo "OK: el instalador descarga (mock), comprueba el checksum, instala dots+ds, cede a init, distingue instalar de actualizar y no toca nada si algo no cuadra; el lanzador lleva hasta él."
