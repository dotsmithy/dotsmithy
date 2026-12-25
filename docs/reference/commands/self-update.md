<!-- Generado por tools/docgen: no lo edites a mano. -->

# dots self update

Actualiza el propio dots a la última versión.

self update cambia el dots que estás ejecutando por la última versión publicada.
No toca tu perfil ni tu contenido: para eso está «dots update».

Sin decirle ninguna versión, solo te propone algo más nuevo que lo que tienes:

  - con una versión final, instala la última final;
  - con una candidata, busca una final o una candidata más nueva y te pregunta;
  - con una beta, busca solo entre las betas de la misma funcionalidad y te pregunta.

También puedes pedirle una versión concreta, si es posterior a la tuya. Para bajar a
una anterior está el instalador.

Antes de cambiar nada comprueba el checksum de la descarga y que la versión nueva
arranca. Si algo falla, te quedas con el dots que tenías. La firma del paquete no la
comprueba.

## Uso

```text
dots self update [versión]
```

## Ejemplos

```sh
dots self update
dots self update --dry-run
dots self update v1.1.0-rc.2
```

## Opciones globales

| Opción | Qué hace |
| --- | --- |
| `-n`, `--dry-run` | enseña qué haría sin tocar nada |
| `-h`, `--help` | enseña esta ayuda |
| `-v`, `--verbose` | saca más detalle de lo que va pasando |
| `-y`, `--yes` | no pregunta nada (modo no interactivo) |

## Ver también

- [`dots self`](self.md): gestiona el propio dots, no tu contenido
- [Todos los comandos](README.md)
