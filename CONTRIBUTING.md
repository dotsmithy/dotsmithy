# Contribuir a dotsmithy

¡Gracias por pasarte! 🙌

Aquí tienes lo justo para llegar a tu primer PR. El detalle está en
[las guías](#las-guías), para cuando lo necesites.

## En qué trabajar

Si has encontrado un fallo o se te ocurre una mejora, abre una
[issue](https://github.com/dotsmithy/dotsmithy/issues) y
[cuéntalo con un ejemplo](contributing/workflow.md#las-issues).

¿Quieres echar una mano y no sabes por dónde empezar? Lo que mejor funciona es
arreglar algo que te hayas encontrado usando `dots`, o una parte de la documentación
que no se entienda. También puedes mirar las issues abiertas, por si alguna te llama.

Antes de ponerte:

- **Si hay una issue**, comenta en ella que la quieres coger, para que no la hagan dos
  personas a la vez.
- **Si es algo grande** (un comando nuevo, un cambio en `dots.yaml`, otra forma de
  hacer las cosas), háblalo primero en una issue. Así no trabajas en algo que luego no
  encaja.
- **Si es pequeño** (una errata, un arreglo claro), abre el PR directamente.

## Tu primer PR

1. Haz un fork, clónalo y saca de `main` una rama **`feat/<algo-descriptivo>`**:
   [trabajar desde un fork](contributing/workflow.md#trabajar-desde-un-fork).
2. Prepara [el entorno](contributing/development.md) y haz tu cambio. Si tocas código,
   mira [cómo lo escribimos](contributing/code.md).
3. Pasa los tests: `devbox run test`, o `go test ./...` si no usas devbox.
4. Abre el PR a **`main`** y cuenta qué cambia, por qué y cómo lo has comprobado. El
   título es un **Conventional Commit** en inglés (`feat: ...`, `fix: ...`,
   `docs: ...`): lo comprueba un check. Si aún no está para revisar, ábrelo como
   **Draft**.

Después, alguien del proyecto lo revisa. No hay un plazo fijo: si ves que se ha quedado
parado, deja un comentario en el PR. Puede que te pidamos cambios: súbelos a la misma
rama y el PR se actualiza solo. Cuando esté listo, lo mergeamos nosotros.

## Las guías

- [Cómo se trabaja en el repo](contributing/workflow.md): el fork, las ramas, los pull
  requests, los checks, las issues y la plantilla de contenido.
- [El entorno de desarrollo](contributing/development.md): el devbox, los tests, cómo
  probar un cambio sin tocar tu `$HOME` y el Lab.
- [Cómo escribimos el código](contributing/code.md): el mapa del repo, los idiomas, el
  estilo y los tests que se esperan.
- [Escribir documentación](contributing/documentation.md): dónde va cada cosa, el
  tono, el formato y cómo se ve en la web.
