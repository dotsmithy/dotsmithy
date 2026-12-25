# El día a día: actualizar y sincronizar

Has cambiado algo en una máquina y lo quieres en las demás. O al revés: llegas a
una máquina que lleva días sin tocar y quieres ponerla al día.

## En la máquina donde cambias algo

Tu contenido es un repo git normal. Cuando cambias un dotfile (o `dots add`
apunta un paquete), el cambio queda en el repo; súbelo como siempre:

```sh
cd ~/.local/share/dotsmithy/content
git status
git add .
git commit -m "Cambia los alias de git"
git push
```

> [!TIP]
> Como tus dotfiles son symlinks al repo, editar `~/.bashrc.d/aliases.sh` ya es
> editar el fichero del repo. Solo falta el commit.

## En las demás máquinas

```sh
dots update
```

Trae los cambios del repo y vuelve a aplicarlo todo, en este orden:

1. Enlaza los dotfiles nuevos y coloca los ficheros de sistema.
2. Ejecuta los hooks `post-link`.
3. Instala los paquetes que falten (y habilita sus repos COPR).
4. Ejecuta los hooks `post-packages`.
5. Trae los externals.

Todo es repetible: si algo ya está bien, no lo toca. Si quieres ver qué haría sin
hacer nada, añade `--dry-run`.

Mientras trabaja, `dots` va diciendo por qué fase va (`[5/7] Paquetes`), también en
una barra fija al final de la terminal. Lo que queda entre `┌` y `└` no lo escribe
`dots`, sino el programa que ha lanzado: un hook, `dnf`, `git`... Al terminar, un
resumen dice qué ha pasado en cada fase:

```text
── Resumen de dots update ──
  = Contenido              sin cambios
  = Enlaces                3 ya al día
  - Ficheros de sistema    no hay ninguno
  ✓ Hooks post-link        1 ejecutado
  = Paquetes               2 ya al día
  - Hooks post-packages    no hay ninguno
  - Recursos externos      no hay ninguno

listo: todo aplicado en 0,6 s.
```

Los símbolos significan esto:

| Símbolo | Qué quiere decir |
| --- | --- |
| `✓` | Hecho |
| `=` | Ya estaba al día |
| `+` | Nuevo |
| `~` | Cambiado |
| `!` | Aviso: algo no ha ido bien, pero `dots` ha seguido |
| `✗` | Error: `dots` se ha parado aquí |
| `-` | Nada que hacer, o sin hacer porque algo ha fallado antes |
| `·` | Información, o lo que haría en un `--dry-run` |

De lo que ya estaba al día solo ves cuántos son. Para ver la lista, añade
`--verbose`. Y si no quieres colores, define `NO_COLOR`:
`NO_COLOR=1 dots update`.

> [!TIP]
> ¿Prefieres emojis? Pon `icons: emoji` en `~/.config/dotsmithy/config.yaml`. Ahí también
> puedes quitar la barra, con `bar: false`
> ([todas las preferencias](../reference/content-layout.md#tus-preferencias-configyaml)).

Cada `dots update` deja además un log en `~/.local/state/dotsmithy/logs/`. Si algo falla o
hay avisos, `dots` te dice cuál es
([qué lleva el log](../reference/content-layout.md#el-log)).

> [!WARNING]
> `dots update` hace un `git pull` que solo avanza (`--ff-only`). Si tienes
> commits locales sin subir y en el remoto hay otros, se para. Resuélvelo con git
> (un `git pull --rebase` en el contenido suele bastar) y repite.

## Ver cómo está una máquina

¿Con qué perfil la montaste? ¿Tienes cambios en el contenido sin subir? Te lo
cuenta `dots status`:

```console
$ dots status
dotsmithy 1.1.0

Máquina
  perfil      laptop
  máquina     laptop
  dimensiones ux=desktop
  capas       shared → ux/desktop → machines/laptop

Contenido
  carpeta     ~/.local/share/dotsmithy/content
  remoto      git@github.com:tu-usuario/mis-dots.git
  versión     main · 3f9c2ab (2026-03-14)
  ! 1 fichero con cambios sin commitear
  ✓ sin commits por subir
```

Con `dots status --short` (o `-s`) lo tienes en tres líneas.

`dots status` no se conecta al remoto: te dice lo que tienes pendiente de subir, no si
hay algo nuevo que traer. Eso lo hace `dots update`.

> [!TIP]
> Si quieres usar esos datos en tus dotfiles (por ejemplo, para enseñar el perfil
> en el prompt), `dots status --format env` los da como variables listas para
> `source`, y `--format json` como JSON.

Para saber si falta algún paquete, sin instalar nada:

```sh
dots sync
```

Y para ver qué symlinks cambiarían:

```sh
dots link --dry-run
```

## Actualizar el propio dots

`dots update` actualiza tu contenido, no el motor. Para pasar a la última versión de
`dots`:

```sh
dots self update
```

```text
Versión de dots
  · tienes la v1.1.0 y la última es la v1.2.0
  · bajando dotsmithy_1.2.0_linux_amd64.tar.gz
  ✓ checksum comprobado
  ✓ la versión nueva arranca bien
  ~ /home/tu/.local/bin/dots actualizado
  · para aplicar tu contenido con la versión nueva: dots update

listo: v1.1.0 → v1.2.0, en 3,4 s.
```

Antes de cambiar nada comprueba que la descarga ha llegado bien y que la versión nueva
arranca. Si algo falla, te quedas con el `dots` que tenías. Tu perfil y tu contenido no
se tocan: después, un `dots update` deja la máquina al día con el motor nuevo.

Para ver qué versión instalaría, sin bajar nada, añade `--dry-run`.

> [!NOTE]
> `dots self update` existe desde la versión 1.1.0. Si tienes la 1.0.0, la primera vez usa
> [el instalador](#con-el-instalador).

### Probar una candidata o una beta

Las candidatas (`v1.2.0-rc.1`) son versiones casi listas, y las betas
(`v1.2.0-beta.<nombre>.1`), funcionalidades todavía en desarrollo. Hay que pedirlas por
su nombre:

```sh
dots self update v1.2.0-rc.1
```

A partir de ahí, `dots self update` te pregunta antes de instalar nada, y lo que te
propone depende de lo que tengas:

| Tienes | Te propone |
| --- | --- |
| Una versión final | No pregunta: instala la última final |
| Una candidata | Una final más nueva o, si no la hay, otra candidata |
| Una beta | Solo otra beta de la misma funcionalidad |

Para salir de una beta, pide la versión a la que quieras pasar:
`dots self update v1.2.0`.

### Con el instalador

También puedes volver a lanzar el instalador, que hace las mismas comprobaciones de la
descarga y sustituye el `dots` que tengas en `~/.local/bin`:

```sh
curl -fsSL https://github.com/dotsmithy/dotsmithy/releases/latest/download/install.sh | bash
```

Lo necesitas si tu `dots` no arranca, si lo has compilado a mano o para **bajar a una
versión anterior**, que `dots self update` no hace. La versión se le pasa en
`DOTS_VERSION`:

```sh
curl -fsSL https://github.com/dotsmithy/dotsmithy/releases/latest/download/install.sh | DOTS_VERSION=v1.1.0 bash
```

> [!WARNING]
> Un `dots` más antiguo puede no entender el estado que ha guardado uno más nuevo. Baja
> de versión solo si sabes que lo necesitas.

## Ver también

- [Añadir un dotfile](add-a-dotfile.md)
- [Instalar paquetes](manage-packages.md)
- [Comprobar una descarga](verify-a-download.md)
- [Comandos](../reference/commands/README.md)
