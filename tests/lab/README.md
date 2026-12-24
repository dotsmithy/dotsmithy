# Lab

Una Fedora limpia **con systemd**, dentro de un contenedor y con un contenido de muestra
ya aplicado, para trastear con `dots` a mano.

## En local

Necesitas **podman** en el sistema. Go lo pone el devbox del proyecto. Desde la raíz del
repo:

```sh
devbox run -- ./tests/lab/up.sh                            # montarlo
podman exec -it -u lab -w /home/lab dotsmithy-lab bash -l  # entrar
podman rm -f dotsmithy-lab                                 # tirarlo
```

Dentro entras como `lab`, con sudo sin contraseña. Puedes romper lo que quieras: se tira
y se monta otro.

Para probar una versión publicada en vez de compilar tu código, dile cuál:

```sh
LAB_DOTS_VERSION=v1.0.0 ./tests/lab/up.sh
```

La instala con el `script/installer.sh` de tu clon, como en una máquina real.

## En GitHub

El workflow manual **Lab** monta lo mismo en GitHub y abre una sesión SSH con
[upterm](https://github.com/owenthereal/upterm). Para lanzarlo hace falta permiso de
escritura en el repo: si no lo tienes, usa el Lab en local.

Se lanza desde la pestaña Actions o con `gh`. Con `dots_version` usa una versión
publicada; sin él, compila la rama:

```sh
gh workflow run lab.yml -f dots_version=v1.0.0
```

En el log del job salen el comando `ssh` para entrar y la versión de `dots` que se está
probando. **Solo pueden entrar las claves SSH que tenga en GitHub la cuenta que lo ha
lanzado**. Dura hasta 2 h; para cerrarlo antes, sal de la shell (`exit`) o haz
`touch /tmp/close-lab`.

## Cómo está montado

- `up.sh` lo hace todo: compila el motor en `tests/lab/bin/dots` (ignorado por git),
  construye la imagen (`Containerfile`), arranca el contenedor con systemd y aplica el
  contenido con `dots init`, como el usuario `lab`.
- `content/` es el contenido de muestra: un dotfile, una lista de paquetes dnf y un hook
  `post-link`. Se **copia** dentro de la imagen, en `/home/lab/content`, así que puedes
  probar lo que escribe en él (`dots add`...) sin tocar el del repo.
