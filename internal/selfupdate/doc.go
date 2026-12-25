// Paquete selfupdate: que dots se actualice a sí mismo desde las Releases de GitHub.
//
// Mira qué hay publicado (Client), baja el paquete de esta plataforma, lo comprueba con
// el checksums.txt de su Release y sustituye el binario (Staged). La nueva versión se
// prepara en un temporal junto a la actual y se cambia de golpe con un rename: hasta ese
// momento, el dots de antes no se toca.
//
// Comprobar el checksum detecta una descarga cortada o corrupta, no que alguien haya
// cambiado los ficheros de la Release: para eso está la firma, que se comprueba con «gh».
//
// OJO: las reglas para elegir, bajar y comprobar el paquete están también en
// script/installer.sh, que tiene que funcionar sin dots. Si cambias una aquí, cámbiala
// allí y añade el caso al test de paridad (internal/cli/selfupdate_parity_test.go).
package selfupdate
