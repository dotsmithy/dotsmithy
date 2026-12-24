# El entorno de desarrollo

Cómo montar el entorno para trabajar en el motor, pasar los tests y probar `dots` sin
tocar tu máquina.

## El devbox

Las herramientas del proyecto (Go, shellcheck...) vienen en un
[devbox](https://www.jetify.com/devbox): un entorno que solo existe dentro de la carpeta
del repo y no se mezcla con lo que ya tengas. Lo que sí se instala en tu sistema son el
propio devbox y Nix, que es lo que usa por debajo.

```sh
devbox shell           # entra al entorno
devbox run build       # compila el binario en dist/dots
devbox run test        # los tests unitarios
devbox run lint-shim   # shellcheck del instalador
devbox run docs        # regenera la referencia de comandos
devbox run site-serve  # la web de la documentación, en local (localhost:8000)
```

La primera vez tarda un poco, porque descarga las herramientas. Para lanzar cualquier
otra cosa con ellas sin entrar al entorno, ponle delante `devbox run --`.

La versión de Go es la misma que usa el CI. La de shellcheck puede no serlo: si el CI se
queja de algo que en local pasa, hazle caso al CI.

### Sin devbox

El devbox es opcional. Si ya tienes Go (la versión que pide `go.mod`) y shellcheck, esto
es lo mismo:

```sh
go build -o dist/dots ./cmd/dots
go test ./...
shellcheck script/*.sh
go generate ./tools/docgen
```

Y en los demás comandos de esta guía, quita el `devbox run --` de delante.

Eso sí, `go install` no funciona con este módulo, y es a propósito: compila desde tu
clon, como arriba.

## Probar un cambio sin tocar tu `$HOME`

`dots link` crea symlinks en tu `$HOME`. Para probarlo sin que toque el tuyo, dale uno
temporal y usa la plantilla como contenido:

```sh
devbox run build
HOME="$(mktemp -d)" dist/dots link --dry-run --content "$PWD/template" --profile laptop
```

Con `--dry-run` enseña lo que haría. Si quieres ver los symlinks de verdad, créate el
`$HOME` temporal aparte y quita esa opción:

```sh
tmp_home="$(mktemp -d)"
HOME="$tmp_home" dist/dots link --content "$PWD/template" --profile laptop
ls -lA "$tmp_home/.bashrc.d"
```

> [!WARNING]
> Esto vale para `dots link`. Otros comandos, como `init`, `update` o `add`, también
> instalan paquetes, ejecutan hooks o escriben en `/etc`, y de eso no te protege un
> `$HOME` temporal. Pruébalos en [el Lab](#el-lab).

## Los tests

### Unitarios

```sh
devbox run test
```

### Integración

Corren el binario real en una Fedora limpia, dentro de un contenedor:

```sh
devbox run -- ./tests/integration/run.sh
```

Necesitan `podman` o `docker` instalado en el sistema. **No** va en el devbox a
propósito: se integra tanto con el sistema que vía Nix da guerra. Si tienes los dos,
elige con `DOTS_CONTAINER_ENGINE=podman|docker`.

### El instalador

El instalador (`script/installer.sh`) es lo único del motor escrito en bash. Lo revisa
`shellcheck`, y un test simula una instalación completa (con una descarga de
mentira, sin red):

```sh
devbox run lint-shim
./tests/shim/run.sh
```

Lo que se baja la gente es el instalador de la última versión publicada, así que un
cambio en él sale con la siguiente. `script/install.sh` es solo un lanzador para quien
use la URL antigua, y ese sí cambia al mergear.

En cada PR, el CI pasa todo esto (`shellcheck`, además, sobre todos los `.sh` del
repo) y alguna comprobación más: lo cuenta
[cómo se trabaja en el repo](workflow.md#los-checks).

## Si no tienes Fedora

dotsmithy es para Fedora, pero para trabajar en él no te hace falta tenerla:

- **En otro Linux** puedes compilar y pasar todos los tests. La integración ya trae su
  Fedora en el contenedor.
- **En macOS** puedes compilar y pasar los unitarios. El test del instalador falla,
  porque el instalador solo admite Linux.
- **En una máquina ARM**, la integración y el Lab pueden no arrancar: compilan el
  binario para `amd64`.

Lo que no puedas pasar en local lo pasa el CI en tu PR.

## El Lab

Una Fedora con systemd y `dots` ya aplicado, dentro de un contenedor, para trastear a
mano sin miedo a romper nada: [tests/lab](../tests/lab/README.md).
