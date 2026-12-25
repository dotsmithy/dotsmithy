#!/usr/bin/env bash
#
# Integración del arranque en una máquina pelada: se ejecuta DENTRO del contenedor
# Fedora, que NO trae git (como una Fedora recién instalada). Comprueba que init
# instala git antes de clonar, que en dry-run solo lo cuenta, que si el clone
# falla se ve el error real de git (y no la guía de la clave SSH, que es solo para
# fallos de permisos) y que, con un remoto válido, clona y aplica.
#
# Necesita red para dnf. Va en un contenedor aparte: si otro escenario instala
# git antes, este ya no prueba nada.
set -euo pipefail

fail() {
	printf 'FALLO: %s\n' "$*" >&2
	exit 1
}

if command -v git >/dev/null 2>&1; then
	fail "este escenario necesita una Fedora sin git, y aquí ya hay"
fi

echo ">> init --dry-run cuenta que instalaría git, pero no lo instala"
out="$(dots init --profile vm --remote /tmp/no-existe --dry-run)"
grep -q "instalaría git-core" <<<"$out" || fail "el dry-run debería decir que instalaría git-core; dijo: $out"
if command -v git >/dev/null 2>&1; then fail "el dry-run NO debería instalar git"; fi

echo ">> init instala git y, si el clone falla, enseña el error de git"
if out="$(dots init --profile vm --remote /tmp/no-existe 2>&1)"; then
	fail "el init contra un remoto inexistente debería fallar"
fi
command -v git >/dev/null 2>&1 || fail "init debería haber instalado git"
grep -q "fatal:" <<<"$out" || fail "debería verse el error de git; salió: $out"
if grep -q "Añádela en GitHub" <<<"$out"; then
	fail "la guía de la clave SSH es solo para fallos de permisos; salió: $out"
fi

echo ">> con un remoto válido, init clona y aplica"
R=/tmp/content-repo
mkdir -p "$R/shared/home" "$R/machines/vm/home"
cat >"$R/dots.yaml" <<'EOF'
version: 1
profiles:
  vm: { description: "máquina de pruebas", machine: vm }
EOF
echo hola >"$R/shared/home/.dots-bootstrap"
# git no guarda directorios vacíos: la capa de la máquina lleva su propio fichero.
echo vm >"$R/machines/vm/home/.dots-vm"
git init -q -b main "$R"
git -C "$R" add .
git -C "$R" -c user.email=t@e -c user.name=t commit -q -m init

dots init --profile vm --remote "$R"
[ -d "$HOME/.local/share/dotsmithy/content/.git" ] || fail "no se clonó el contenido en su sitio"
[ -L "$HOME/.dots-bootstrap" ] || fail "no se enlazó el dotfile del contenido clonado"

echo "OK: en una máquina sin git, init lo instala, enseña el error real del clone y clona."
