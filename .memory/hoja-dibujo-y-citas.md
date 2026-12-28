# Hoja, dibujo, avance y citas de Biblia

Estas cuatro reglas mandan la clase v2. El código las sigue. El detalle de las barras está en `.cursor/rules/barras-y-menu.mdc`. Biblia está en `.cursor/rules/biblia.mdc`.

## Vista de hoja

En la vista de hoja la barra de dibujo, la barra 3, queda visible. El único botón de esa barra es la mano. La mano mueve la hoja y acerca o aleja. El lápiz, el color, la goma, el grosor, deshacer, borrar este fragmento, revisar y el chat no están en esa vista. El lápiz no escribe sobre la hoja completa.

## Dónde se dibuja

Las herramientas de dibujo solo están en el par inmersivo, en la actividad inmersiva y en el dictado. La clase inmersiva no deja dibujar y no abre la barra 3.

En la actividad inmersiva y en el par inmersivo, debajo de Deshacer, hay un botón que borra toda la tinta del fragmento abierto. No borra trazo a trazo. No borra otro fragmento, ni la guía, ni el resto de la hoja. Ese botón no se ve en la vista de hoja, en la clase inmersiva ni en el dictado.

## Avance en la actividad inmersiva

En la actividad inmersiva el estudiante no pasa a la pregunta siguiente hasta que la pregunta abierta queda en 100. Los cuadritos de las preguntas se quedan grises hasta que cada una queda perfectamente calificada, en 100. Un puntaje menor que 100 no pinta el cuadrito. Así el estudiante produce una respuesta correcta antes de avanzar.

## Continuar con puntaje 100

Esta regla vive junta en tres sitios. Un cambio en uno exige el mismo cambio en los otros dos:

- código: `frontend/js/pages/v2-clases.js`, función `continuePerfectAsk`
- documentación: `docs/continuar-puntaje-perfecto.md`
- regla de Cursor: `.cursor/rules/continuar-puntaje-perfecto.mdc`

Cuando una pregunta queda completamente aprobada, con puntaje 100, y el usuario pulsa Continuar:

- Si la clase estaba antes en actividad inmersiva, se abre la pregunta siguiente en ese modo inmersivo.
- Si esa pregunta perfectamente calificada es la última, se abre la vista de la hoja completa.

Un puntaje menor que 100 no toma este camino de Continuar.

La revisión, la réplica y el avance de la actividad se quedan como están, salvo este camino de Continuar.

## Citas de Biblia

Solo en Biblia: cada pregunta lleva un arreglo de citas posibles, `citations`, en `biblia.review.json`. La revisión exige una cita bíblica solo cuando la pregunta la pide. Si la pregunta pide esa cita, faltar la cita es un fallo: el contenido no queda en 100. Si la pregunta no pide una cita, no se penaliza la respuesta por no traerla. Las citas posibles de la metadata no añaden un requisito que la pregunta no dijo. En las clases nuevas, la pregunta misma pide la cita. Esta regla no reescribe las preguntas de los días ya publicados.
