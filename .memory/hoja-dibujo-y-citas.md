# Hoja, dibujo, avance y citas de Biblia

Estas cuatro reglas mandan la clase v2. El código las sigue. El detalle de las barras está en `.cursor/rules/barras-y-menu.mdc`. Biblia está en `.cursor/rules/biblia.mdc`.

## Vista de hoja

En la vista de hoja la barra de dibujo, la barra 3, queda visible. El único botón de esa barra es la mano. La mano mueve la hoja y acerca o aleja. El lápiz, el color, la goma, el grosor, deshacer, revisar y el chat no están en esa vista. El lápiz no escribe sobre la hoja completa.

## Dónde se dibuja

Las herramientas de dibujo solo están en el par inmersivo, en la actividad inmersiva y en el dictado. La clase inmersiva no deja dibujar y no abre la barra 3.

## Avance en la actividad inmersiva

En la actividad inmersiva el estudiante no pasa a la pregunta siguiente hasta que la pregunta abierta queda en 100. Los cuadritos de las preguntas se quedan grises hasta que cada una queda perfectamente calificada, en 100. Un puntaje menor que 100 no pinta el cuadrito. Así el estudiante produce una respuesta correcta antes de avanzar.

## Citas de Biblia

Solo en Biblia: cada pregunta lleva un arreglo de citas posibles, `citations`, en `biblia.review.json`. Ninguna respuesta de Biblia puede quedar sin una cita. La revisión exige esa cita. En las clases nuevas, la pregunta misma pide la cita. Esta regla no reescribe las preguntas de los días ya publicados.
