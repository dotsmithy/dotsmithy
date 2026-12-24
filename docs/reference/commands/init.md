<!-- Generado por tools/docgen: no lo edites a mano. -->

# dots init

Arranca una máquina desde cero (perfil, contenido, estado, aplica).

init deja una máquina lista: elige el perfil, consigue tu repo de contenido
(clonándolo desde --remote por SSH, o usando el de --content si ya lo tienes en
local), guarda el estado local y aplica todo (link).

Por defecto clona la rama principal del repo. Con --branch eliges otra (por
ejemplo, para probar en una máquina cambios del contenido que aún no has
mezclado). El contenido se queda en esa rama, y los update siguientes traen los
cambios de esa misma rama.

Para clonar necesita git (y, por SSH, el cliente SSH): si no los tienes, como
pasa en una Fedora recién instalada, te los instala con dnf antes de clonar.

Si clonas por SSH y no tienes clave, init te genera una (ed25519) y confía en el
host; solo tienes que registrar esa clave en GitHub y reejecutar. Si el clone
falla por permisos, te enseña la clave pública y cómo añadirla. Si falla por otra
cosa, ves el error tal cual lo da git.

## Uso

```text
dots init [opciones]
```

## Opciones

| Opción | Qué hace |
| --- | --- |
| `--backup` | si hay ficheros reales donde irían symlinks, respáldalos (.dots-bak) y enlaza |
| `--branch <texto>` | rama del repo de contenido a clonar (por defecto, la principal del repo) |
| `--content <texto>` | ruta a un repo de contenido ya presente en local (alternativa a --remote) |
| `--profile <texto>` | perfil de máquina a instalar (ej. laptop) |
| `--remote <texto>` | URL (SSH) del repo de contenido a clonar |

## Opciones globales

| Opción | Qué hace |
| --- | --- |
| `-n`, `--dry-run` | enseña qué haría sin tocar nada |
| `-h`, `--help` | enseña esta ayuda |
| `-v`, `--verbose` | saca más detalle de lo que va pasando |
| `-y`, `--yes` | no pregunta nada (modo no interactivo) |

## Ver también

- [`dots`](dots.md): dotsmithy: la herrería de tus dotfiles
- [Todos los comandos](README.md)
