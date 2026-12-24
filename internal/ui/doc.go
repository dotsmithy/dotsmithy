// Paquete ui: el único sitio por el que dots escribe lo que va contando.
//
// Un comando abre un Run con sus fases, y cada fase cuenta lo suyo con líneas
// (Line, Same) y bloques (Block). Al acabar, Finish pinta el resumen y la línea
// final, tanto si ha ido bien como si no.
//
// Lo que escriben los programas que lanza dots (hooks, dnf, git...) no pasa por
// aquí: va directo a la terminal, para que no pierdan el color, la barra de
// progreso ni las preguntas. Block solo marca dónde empieza y dónde acaba.
//
// El color solo refuerza: el estado se entiende siempre por el símbolo y el texto.
package ui
