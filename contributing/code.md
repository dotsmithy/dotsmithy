# Cómo escribimos el código

Qué hay en cada carpeta, en qué idioma va cada cosa, cómo se comenta y qué tests se
esperan. Para montar el entorno y pasar los tests, mira
[el entorno de desarrollo](development.md).

## El mapa del repo

| Dónde | Qué hay |
| --- | --- |
| `cmd/dots/` | El punto de entrada del binario. Solo arranca `internal/cli` |
| `internal/` | El motor, en Go, repartido en paquetes |
| `script/installer.sh` | El instalador, lo único del motor escrito en bash. Va en cada versión publicada como `install.sh` |
| `script/install.sh` | Un lanzador para la URL antigua: baja el instalador de la última versión y lo ejecuta |
| `template/` | La [plantilla de contenido](workflow.md#la-plantilla-de-contenido) |
| `tests/` | La integración en Fedora, el test del instalador y el Lab |
| `tools/` | Las herramientas del propio repo: la referencia de comandos, la web y la publicación de versiones |
| `docs/` | La documentación de uso |
| `contributing/` | Estas guías |

Y dentro de `internal/`:

| Paquete | Qué hace |
| --- | --- |
| `cli` | Los comandos: cada uno en su fichero, con su ayuda y sus opciones. Llama a los demás paquetes, que son los que hacen el trabajo |
| `manifest` | Lee y valida `dots.yaml`, y calcula la pila de capas de un perfil |
| `stow` | Enlaza los dotfiles en `$HOME` con symlinks |
| `packages` | Lee las listas de paquetes y mira qué falta por instalar |
| `system` | Coloca ficheros fuera de `$HOME` (`/etc`...). Es lo que necesita root |
| `hooks` | Ejecuta los hooks de cada capa |
| `externals` | Trae los recursos externos y los mantiene al día |
| `state` | Guarda qué perfil y qué contenido usa esta máquina |
| `dirs` | Dice en qué carpetas deja `dots` sus cosas, según XDG |
| `config` | Lee las preferencias de quien usa `dots` en esta máquina: iconos y barra |
| `selfupdate` | Busca, baja y comprueba las versiones publicadas, y sustituye el propio `dots` |
| `version` | Qué versiones hay (finales, candidatas y betas) y cómo se ordenan. Lo usa también `tools/release` |
| `ui` | Escribe todo lo que cuenta `dots`: fases, avisos, resumen y color. Ningún otro paquete escribe en la terminal por su cuenta |

Cada paquete cuenta lo suyo con más detalle en el comentario de cabecera, casi siempre
en su `doc.go`.

## Los idiomas y el tono

- **En inglés**: el código (paquetes, funciones, variables, tests) y los nombres de
  ficheros y carpetas.
- **En castellano**: los comentarios, los mensajes, los errores y la ayuda de los
  comandos.

Los mensajes de `dots` son cercanos y directos, y si algo falla dicen cómo seguir:

```go
return fmt.Errorf("no sé qué perfil usar: pásalo con --profile <nombre> o haz antes «dots init»")
```

## El formato y los comentarios

Pasa `gofmt` antes de subir los cambios. El CI no lo comprueba, así que depende de ti:

```sh
devbox run -- gofmt -l -w cmd internal tools
```

Los paquetes, los tipos y las funciones llevan un comentario que cuenta qué hacen,
aunque no sean públicos. Dentro de una función, comenta el porqué cuando no se vea a
simple vista, no lo que ya dice el código.

Si cambias la ayuda de un comando, regenera
[la referencia](documentation.md#la-referencia-de-comandos) y súbela con el código.

## Los tests

- **Un arreglo** lleva un test que falla sin él y pasa con él.
- **Una funcionalidad** lleva tests de lo que hace y de los errores más probables.
- **La documentación, los textos y los refactors** que no cambian el comportamiento no
  necesitan tests nuevos.

Dónde ponerlos:

| Si tu cambio... | El test va en... |
| --- | --- |
| es lógica del motor (lo normal) | un `_test.go`, junto al código |
| necesita una Fedora de verdad (`dnf`, `sudo`, `/etc`) | `tests/integration/` |
| toca el instalador | `tests/shim/run.sh` y, si cambia cómo elige o comprueba el paquete, también `internal/cli/selfupdate_parity_test.go` |

Los de Go usan solo el paquete `testing`, sin librerías aparte, y trabajan en
directorios temporales (`t.TempDir()`): un test nunca toca el `$HOME` de quien lo lanza.

¿No sabes cómo probar tu cambio? Abre el PR igualmente y cuéntalo en la descripción: lo
vemos en la revisión.
