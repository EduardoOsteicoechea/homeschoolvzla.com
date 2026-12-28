# Fragmentos de la hoja

Cada pregunta y cada respuesta de clases v2 es un fragmento colocado sobre una hoja carta (US Letter). El recuadro en pantalla, al imprimir y en la foto de una hoja escrita a mano tiene que coincidir con esa hoja.

## Por qué está así

Eduardo lo dejó así porque una persona que no quiere trabajar en tableta, teléfono ni escritorio puede imprimir la hoja, escribir la respuesta a mano, fotografiar la hoja y hacer que el modelo lea esa respuesta manuscrita. Si el recuadro de pantalla se estira, la foto ya no coincide con la hoja, y la revisión lee mal el sitio de lo escrito.

Si Eduardo pide cambiar esto, la explicación es esa: la hoja impresa y la foto mandan. El panel puede acomodar los fragmentos; no puede cambiarles la medida.

## Qué se conserva

- El recuadro de la pregunta y el de la respuesta guardan la proporción y las medidas que tienen en la hoja.
- En la actividad inmersiva, si el panel es más ancho que alto, los dos recuadros pueden ir lado a lado. Si el panel es más alto que ancho, van uno debajo del otro, como en la hoja.
- Si no caben, se escalan juntos. El mismo factor vale para el ancho y para el alto. No se estira un lado sin el otro.
- El par inmersivo sigue el sitio de la hoja. El estirado del panel ancho no se le aplica.
- En la actividad inmersiva y en el par inmersivo, el texto del recuadro de pregunta mide 0,765 del tamaño de la hoja: 3,06 mm en Líneas y 2,295 mm en Filas y en Reticular. El recuadro de respuesta no cambia. La vista de hoja conserva 4 mm en Líneas y 3 mm en Filas y en Reticular.

## El borde de la respuesta

El recuadro de respuesta queda siempre visible: borde de 1 px dashed `#ccc` y ningún fondo. El trazo mide 6 px y el hueco 4 px. Vale en Filas, en Reticular y en Líneas, en la hoja completa y en la actividad inmersiva. Así la hoja impresa muestra dónde se escribe, y la foto de esa hoja también.

No hay un botón que marque el área de respuesta con un fondo y un borde. Fragment View se quitó de la barra 1 por eso: el área ya se reconoce por el borde permanente.

En la actividad inmersiva el recuadro de respuesta se mueve al lado de la pregunta y deja de coincidir con el fondo de la hoja. Por eso las líneas de escritura se dibujan dentro de ese recuadro: en Líneas, cada fila de 6 mm, la banda central de 3 mm, la raya discontinua de caligrafía, 1,75 mm encima del borde inferior de esa banda, y ese borde inferior, que es la línea de base y también va discontinuo. Esas rayas discontinuas llevan trazo de 0,9 mm y hueco de 0,6 mm, y van en `#cdcdd0`. El espacio de escritura de una hoja de escritura a mano no lleva rayas verticales: las letras no tienen el mismo ancho, y la M es más ancha que la Y. En Filas, las bandas de la hoja. Esas rayas son guía y no se guardan con la tinta. El porqué de no llevar cuadrícula está en `escritura-sin-cuadricula.md`.

La regla de trabajo está en `.cursor/rules/fragmentos-hoja.mdc`.
