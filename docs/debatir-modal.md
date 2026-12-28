# Modal Debatir

Esta regla vive junta en tres sitios. Un cambio en uno exige el mismo cambio en los otros dos:

- código: `frontend/js/pages/v2-clases.js`, funciones `debateChrome`, `paintDrawRail`, `paintZoomRail`, `paintSheetRail`, `openRebuttal`, `closeRebuttal`, `undoLast`, `clearCurrentFragment`
- documentación: `docs/debatir-modal.md`
- regla de Cursor: `.cursor/rules/debatir-modal.mdc`

Esta regla vale solo en la actividad inmersiva y en el par inmersivo. Fuera de esos dos modos, Debatir se queda como estaba.

## Mientras Debatir está abierto

En la actividad inmersiva y en el par inmersivo, el recuadro de respuesta de la pregunta queda bloqueado. El usuario dibuja y sube imágenes en el modal Debatir para argumentar un aspecto particular de la pregunta: una pastilla de ortografía o el error de contenido.

En esos dos modos, cada control opera el modal Debatir, no el recuadro de respuesta:

- acercar
- dibujar
- borrar
- deshacer
- vaciar todo

En esos dos modos se ocultan:

- el botón de revisión de IA
- el botón de chat de IA
- la segunda barra lateral, la de las vistas y las hojas

En ese modo el usuario solo opera el modal de debate contra ese aspecto de la pregunta.

## Cuando Debatir se cierra

En la actividad inmersiva y en el par inmersivo, esos controles operan otra vez el recuadro de respuesta. La segunda barra lateral aparece. Los botones de revisión de IA y de chat de IA quedan habilitados.

## Fuera de esos dos modos

En la vista de hoja, en la clase inmersiva y en el dictado, abrir Debatir no cambia las barras, Revisar ni Chat, y no redirige las herramientas de la clase al modal.

La memoria está en `.memory/hoja-dibujo-y-citas.md`. Las barras están en `.cursor/rules/barras-y-menu.mdc`.
