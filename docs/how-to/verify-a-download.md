# Comprobar una descarga

Cada versión de `dots` se publica con una atestación: un certificado firmado que dice
de qué repo, qué workflow y qué commit salió cada paquete. Con ella puedes confirmar
que el `.tar.gz` que te has bajado es el que generó este proyecto y que nadie lo ha
cambiado por el camino.

Funciona a partir de la versión 1.1.0, candidatas incluidas. La 1.0.0 no lleva
atestación.

## Lo que necesitas

La herramienta de GitHub, [`gh`](https://cli.github.com/), con la sesión iniciada
(`gh auth login`).

## 1. Baja el paquete

Elige la versión y tu arquitectura (`amd64` o `arm64`):

```sh
gh release download v1.1.0 -R dotsmithy/dotsmithy -p 'dotsmithy_*_linux_amd64.tar.gz'
```

También vale si lo bajas desde la
[página de versiones](https://github.com/dotsmithy/dotsmithy/releases).

## 2. Compruébalo

```sh
gh attestation verify dotsmithy_1.1.0_linux_amd64.tar.gz -R dotsmithy/dotsmithy
```

Si todo está bien, el comando te lo confirma y termina sin error. Si falla, no
instales ese fichero: bórralo y vuelve a bajarlo de la página de versiones.

> [!WARNING]
> Comprueba el `.tar.gz` tal como lo bajaste, no el binario `dots` ya extraído o
> instalado. Lo que está atestado es el paquete, así que con el binario suelto la
> comprobación falla aunque sea bueno.

## 3. Instala lo que has comprobado

El instalador se baja su propia copia del paquete y no comprueba la atestación. Para
usar justo el fichero que acabas de comprobar, extrae el binario tú:

```sh
mkdir -p ~/.local/bin
tar -xzf dotsmithy_1.1.0_linux_amd64.tar.gz -C ~/.local/bin dots
ln -sf dots ~/.local/bin/ds
```

## Ver también

- [El día a día: actualizar y sincronizar](update-and-sync.md)
- [Tu primera máquina con dotsmithy](../tutorials/first-machine.md)
