#!/usr/bin/env bash
#
# Integración de paquetes: se ejecuta DENTRO del contenedor Fedora (como root).
# Comprueba la parte de paquetes de punta a punta: que init deja los paquetes
# declarados instalados (idempotente) y que add registra + instala
# en la capa que toca.
set -euo pipefail

fail() {
	printf 'FALLO: %s\n' "$*" >&2
	exit 1
}

# git hace falta para los externals de tipo git.
dnf install -y git-core >/dev/null

C=/tmp/content
# Capas: shared, una dimensión (ux/terminal) y la máquina. El system vive en la
# capa de la máquina y el external en la de la dimensión, para comprobar que lo
# declarado por capa se resuelve relativo a su carpeta.
mkdir -p "$C/shared/packages" "$C/shared/hooks/post-link" "$C/shared/hooks/post-init" \
	"$C/ux/terminal/scripts" "$C/machines/laptop/system"
cat >"$C/dots.yaml" <<'EOF'
version: 1
dimensions: [ux]
profiles:
  laptop: { description: "integración", machine: laptop, params: { ux: terminal } }
packages: { managers: [dnf] }
hooks: { points: [post-link, post-packages, post-init] }
layers:
  ux/terminal:
    externals:
      - { dest: /tmp/ext-dest, type: git, repo: /tmp/ext-remote, ref: main, post: scripts/10-post.sh }
  machines/laptop:
    system:
      - { src: system/dotsmithy.conf, dest: /etc/dotsmithy.conf, type: copy, mode: "0644", validate: "grep -q hola {file}" }
      - { src: system/dots.link, dest: /etc/dotsmithy.link, type: symlink }
EOF
# Un paquete pequeño y con pocas dependencias.
echo tree >"$C/shared/packages/dnf.txt"
# Ficheros de sistema de prueba (copy con validación + symlink).
echo "hola=mundo" >"$C/machines/laptop/system/dotsmithy.conf"
echo "soy un target de symlink" >"$C/machines/laptop/system/dots.link"
# Hooks que dejan un rastro para comprobar que se dispararon (el heredoc con
# 'EOF' entrecomillado escribe las variables literales, sin expandirlas ahora).
cat >"$C/shared/hooks/post-link/10-marker.sh" <<'EOF'
echo "$DOTS_PROFILE" > "$DOTS_TARGET/.dots-postlink"
EOF
cat >"$C/shared/hooks/post-init/10-once.sh" <<'EOF'
touch "$DOTS_TARGET/.dots-postinit"
EOF
# Post del external: deja un rastro con el destino recibido.
cat >"$C/ux/terminal/scripts/10-post.sh" <<'EOF'
echo "$DOTS_EXTERNAL_DEST" > "$DOTS_TARGET/.ext-post"
EOF

# "Remoto" local del external (repo git con un fichero), sin red.
git init -q -b main /tmp/ext-remote
echo "soy un plugin externo" >/tmp/ext-remote/plugin.txt
git -C /tmp/ext-remote add .
git -C /tmp/ext-remote -c user.email=t@e -c user.name=t commit -q -m init

echo ">> init --dry-run no toca nada (ni instala, ni estado, ni hooks)"
dots init --profile laptop --content "$C" --dry-run
if rpm -q tree >/dev/null 2>&1; then fail "dry-run NO debería instalar tree"; fi
if [ -e "$HOME/.local/state/dotsmithy/state.yaml" ]; then fail "dry-run NO debería escribir el estado"; fi
if [ -e "$HOME/.dots-postlink" ]; then fail "dry-run NO debería ejecutar hooks"; fi
if [ -e /etc/dotsmithy.conf ]; then fail "dry-run NO debería tocar /etc"; fi
if [ -e /tmp/ext-dest ]; then fail "dry-run NO debería traer externals"; fi
if [ -e "$HOME/.local/state/dotsmithy/logs" ]; then fail "dry-run NO debería dejar log"; fi

echo ">> init instala los paquetes declarados y dispara los hooks"
dots init --profile laptop --content "$C"
rpm -q tree >/dev/null 2>&1 || fail "tree no quedó instalado tras init"
[ -f "$HOME/.dots-postlink" ] || fail "el hook post-link no se ejecutó"
[ -f "$HOME/.dots-postinit" ] || fail "el hook post-init no se ejecutó"

echo ">> init deja un log, con lo que escribe dnf (aquí no hay terminal)"
log="$(echo "$HOME"/.local/state/dotsmithy/logs/*-init.log)"
[ "$(stat -c %a "$log")" = "600" ] || fail "el log solo debería leerlo su dueño: $log"
grep -q "Installing" "$log" || fail "falta en el log la salida de dnf: $(cat "$log")"
grep -q "listo: máquina montada" "$log" || fail "falta en el log la línea final: $(cat "$log")"

echo ">> system: copia validada a /etc y symlink"
[ -f /etc/dotsmithy.conf ] || fail "system copy no se aplicó"
grep -q hola /etc/dotsmithy.conf || fail "system copy: contenido incorrecto"
[ "$(stat -c %a /etc/dotsmithy.conf)" = "644" ] || fail "system copy: mode incorrecto"
[ -L /etc/dotsmithy.link ] || fail "system symlink no se creó"

echo ">> externals: clona el repo y ejecuta su post"
[ -f /tmp/ext-dest/plugin.txt ] || fail "el external git no se materializó"
[ -f "$HOME/.ext-post" ] || fail "el post del external no se ejecutó"

echo ">> init es idempotente (segunda pasada: al día)"
out="$(dots init --profile laptop --content "$C")"
grep -q "al día" <<<"$out" || fail "la segunda pasada de init debería decir «al día»"
grep -q "Resumen de dots init" <<<"$out" || fail "init debería acabar con un resumen; salió: $out"
grep -q "^listo: máquina montada" <<<"$out" || fail "init debería decir que ha terminado bien; salió: $out"

echo ">> add registra (por defecto en la máquina del perfil activo) e instala"
dots add dnf jq --content "$C"
rpm -q jq >/dev/null 2>&1 || fail "jq no quedó instalado tras add"
grep -qx jq "$C/machines/laptop/packages/dnf.txt" || fail "jq no quedó registrado en la capa de la máquina"
if grep -qx jq "$C/shared/packages/dnf.txt"; then fail "jq NO debería ir a shared sin --layer"; fi

echo ">> add --layer registra en otra capa del perfil, y rechaza las ajenas"
dots add dnf jq --content "$C" --layer shared
grep -qx jq "$C/shared/packages/dnf.txt" || fail "con --layer shared, jq debería ir a shared"
if dots add dnf jq --content "$C" --layer ux/desktop 2>/dev/null; then
	fail "add debería rechazar una capa que no es del perfil activo"
fi

echo ">> link --backup respalda un dotfile preexistente (.bashrc de la imagen)"
if [ ! -f "$HOME/.bashrc" ] || [ -L "$HOME/.bashrc" ]; then fail "esperaba un .bashrc REAL de base"; fi
mkdir -p "$C/shared/home"
echo "export FROM_DOTS=1" >"$C/shared/home/.bashrc"
dots link --profile laptop --content "$C" --backup
[ -L "$HOME/.bashrc" ] || fail "link --backup no dejó .bashrc como symlink"
[ -f "$HOME/.bashrc.dots-bak" ] || fail "no se respaldó el .bashrc original"
grep -q FROM_DOTS "$HOME/.bashrc" || fail "el .bashrc no apunta al del repo"

echo "OK: init deja lo declarado instalado (idempotente), add registra+instala y --backup respalda."
