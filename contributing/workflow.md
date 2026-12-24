# Cómo se trabaja en el repo

Esta guía cuenta cómo van las ramas, los pull requests y las issues en dotsmithy, y
por qué están así. Lo básico para abrir tu primer PR está en
[CONTRIBUTING.md](../CONTRIBUTING.md).

## Las ramas

| Rama | Qué contiene |
| --- | --- |
| `main` | Los cambios de la próxima versión, siempre en verde. Es la rama por defecto y la única permanente |
| `feat/<slug>` | Tu trabajo: funcionalidades, arreglos, documentación, CI... |

Tu rama sale de **`main`** y tu PR vuelve a **`main`**.

Lo publicado no es una rama: son los **tags** (`v1.0.0`, `v1.1.0`...). Es lo que
instala el instalador y lo que enseña la web de la documentación. Lo que entra en
`main` sale en la siguiente versión, así que cada PR tiene que dejarlo todo listo
para publicarse: nada a medias.

El tipo de cambio no va en el nombre de la rama: lo dice el título del PR. Por eso
todo es `feat/`.

## Los pull requests

### Cómo se mergean

Los PRs se mergean con **squash**: todos los commits de tu rama se quedan en uno. Así
que no te preocupes por los commits intermedios ("wip", "arreglo el test"...): lo que
cuenta es el PR.

Y no se mergean directamente, sino a través de una **cola de merge**. Cuando tu PR
está listo, quien mantiene el repo lo pone en la cola y GitHub vuelve a pasar los
checks sobre `main` más los PRs que lleva delante. Si salen en verde, entra solo; así
dos PRs que van bien por separado y mal juntos no rompen `main`.

Por eso **no hace falta que tengas la rama al día** con `main`. Solo te tocará
actualizarla si hay un conflicto o si tu PR falla en la cola: en ese caso sale de
ella, sigue abierto y, cuando lo arregles, se vuelve a encolar.

### El título

El título del PR es **el commit que queda** en la historia, y de él sale el
changelog de cada versión. Por eso tiene que ser un Conventional Commit, en inglés:

```text
tipo(ámbito opcional): descripción en minúscula
```

Por ejemplo, `feat(cli): add status command` o `docs: fix a typo in the manifest
reference`. Un check lo comprueba en cada PR. Tipos admitidos: `feat`, `fix`,
`docs`, `chore`, `test`, `refactor`, `ci`, `build`, `perf`, `style` y `revert`.

### La descripción

La descripción del PR, en castellano, es para quien revisa: qué cambia, por qué y
cómo lo has comprobado. **No** pasa a la historia (el commit del squash es solo el
título), así que puedes extenderte lo que haga falta.

Si el PR resuelve una issue, pon la palabra clave en la descripción: `Fix #N` para
un fallo, `Resolve #N` para una mejora. La issue se cierra sola al mergear en
`main`.

### Draft: cuando aún no está para revisar

Si tu PR todavía no está listo, ábrelo como **Draft** y cuenta en la descripción en
qué punto está. Un Draft no se puede mergear y no pide revisión. Cuando esté listo,
pulsa **Ready for review**.

Quien mantiene el repo puede ponerle un label para ordenarlo, por ejemplo `on-hold`
si está terminado pero va en una versión posterior.

### Los checks

Para mergear, el PR tiene que estar en verde en todos estos checks:

- `build + test`: compila, `go vet` y `go test`.
- `integración (Fedora)`: el binario real en una Fedora limpia.
- `shellcheck (shim)`: el instalador y los scripts del repo.
- `plantilla`: el `dots` de tu PR valida la plantilla de `template/`.
- `título Conventional Commit`: el título del PR.

Cómo pasar los tests en local, antes de abrir el PR:
[el entorno de desarrollo](development.md).

Si es tu primer PR en el repo, los checks esperan a que alguien del proyecto les dé
permiso para arrancar.

### Labels de área

Un labeler pone solo labels según los ficheros que toca el PR: `documentation`,
`ci`, `installer` (el instalador) y `tests`. Sirven para filtrar; no hace falta que
los pongas tú.

## Las issues

Si encuentras un fallo o se te ocurre una mejora, abre una
[issue](https://github.com/dotsmithy/dotsmithy/issues). Cuéntalo con un ejemplo: qué
comando, qué esperabas y qué ha pasado.

Desde ahí se clasifica: entra en el **milestone** de la versión en la que va a salir
(`v1.0`, `v1.1`...) o se queda en `backlog` si aún no tiene versión. Las
funcionalidades grandes son **épicas**: issues con el label `epic` y sus
**sub-issues** colgadas.

## La plantilla de contenido

La plantilla que se usa para empezar un contenido propio
([dotsmithy/content-template](https://github.com/dotsmithy/content-template)) se
mantiene **aquí**, en la carpeta [`template/`](../template/). Ese otro repo es un
espejo: en cada versión publicada se sincroniza solo desde `template/`. No se edita
a mano y no admite issues.

Si tu cambio afecta al manifiesto o a cómo se organiza el contenido, actualiza
`template/` en el mismo PR. El check `plantilla` comprueba que el `dots` de tu PR la
entiende.
