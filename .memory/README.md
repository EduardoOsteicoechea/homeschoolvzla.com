# Memoria del proyecto homeschoolvzla.com

Lee esta carpeta antes de tocar código. Está escrita para que un modelo sin contexto previo pueda trabajar sin romper nada.

## Qué es la app

- Un niño (Elías, 8 años) hace sus clases en hojas. Escribe y dibuja con un lápiz encima de la hoja.
- La hoja se abre en la web (`frontend/`, HTML + CSS + JS sin framework). El escritorio y Android ya no están en el repositorio.
- El servidor es un API en Go (`backend/`) con MongoDB. Nginx es la entrada pública. El API escucha en `127.0.0.1:8088`.
- Varios aparatos pueden tener la misma hoja abierta. Lo que uno dibuja aparece en los otros casi al instante.

## Orden de lectura

1. `flujo-de-trabajo.md`: cómo compilar, subir y desplegar. Qué nunca subir a git.
2. `sincronizacion-de-tinta.md`: cómo viaja un trazo del lápiz al servidor y a los otros aparatos.
3. `sesion-y-seguridad.md`: sesión, renovación, CSRF y qué pasa cuando la sesión vence.
4. `android.md`: la app del teléfono ya no está en el repositorio.
5. `escritorio.md`: el cliente WPF ya no está en el repositorio.
6. `fragmentos-de-hoja.md`: por qué los recuadros de pregunta y de respuesta conservan la medida de la hoja carta, y por qué el borde de la respuesta queda siempre visible.
7. `especificidad-de-la-pregunta.md`: en las clases nuevas, la pregunta dice cada requisito que la revisión va a calificar, y la revisión nunca es más específica que la pregunta. La pregunta misma dice que la respuesta se espera desde una perspectiva protestante reformada. Al revisar, esa cosmovisión es la lente permanente aunque la pregunta no la nombre.
8. `hoja-dibujo-y-citas.md`: en la vista de hoja la barra 3 solo lleva la mano; se dibuja en el par, en la actividad y en el dictado; en la actividad inmersiva no se avanza hasta el 100; Continuar con puntaje 100 abre la pregunta siguiente, o la hoja completa si era la última; en la actividad inmersiva y en el par, con Debatir abierto, las herramientas operan ese modal y se ocultan la barra 2, Revisar y Chat; la hoja de evidencia es siempre la última, y una hoja extra de preguntas va antes de ella; cada pregunta de Biblia lleva citas posibles, y la revisión exige la cita solo cuando la pregunta la pide; las preguntas de Biblia van siempre sobre los pasajes de la lectura de ese día.
9. `escritura-sin-cuadricula.md`: las hojas de actividad de escritura a mano no llevan rayas verticales de fondo, porque las letras no tienen el mismo ancho.
10. `roadmap.md`: lo que ya se hizo, versión por versión, y lo que sigue.

## Reglas que más se rompen

- Todo cambio de la app va solo en la web (`.cursor/rules/web-and-android.mdc`). El escritorio y Android ya no están en el repositorio.
- El respaldo hasta el día 56 está en v1; desde el 57, y todo cambio de clases, van en v2 (`.cursor/rules/respaldo-v1-v2.mdc`). Clases v2 muestra las semanas 1 a 11 en solo lectura: días 1 a 40 el plan, días 41 a 55 la hoja guardada de v1. No se generan clases v2 de esos días.
- Desde el día 59 la clase se crea en el creador (`.cursor/rules/class-creator.mdc`). Pedir una clase nueva la genera con esas medidas. Los días 1 a 58 no se rehacen con esa regla.
- Desde el día 61, toda materia que no sea Matemática usa Líneas (`lattice` `lines`), con las rayas discontinuas de caligrafía. Matemática sigue en Reticular. El recuadro de respuesta de Líneas mide de 6 a 10 líneas, el mismo recuento de la Biblia del día 60. Los días 1 a 60 no se reescriben: el día 59 asignado sigue en Filas, y el día 60 asignado de Biblia sigue en Líneas. En la semana 13, días 61 a 63, Lenguaje, Identidad, Ciencias e Inglés llevan diez preguntas. IA no cambia. Biblia sigue en seis. Matemática no cambia.
- La hoja de evidencia es siempre la última. Las hojas de preguntas quedan juntas. Si las preguntas no caben, la hoja extra de actividad va antes de la evidencia. Esa regla vive junta en el código, en `docs/hoja-evidencia-ultima.md` y en `.cursor/rules/hoja-evidencia-ultima.mdc` (`hoja-dibujo-y-citas.md`).
- Ninguna pregunta de otro pasaje entra en una clase de Biblia. Las preguntas van siempre sobre los pasajes de la lectura de ese día. Esa regla vive junta en el código, en `docs/biblia-lectura-del-dia.md` y en `.cursor/rules/biblia-lectura-del-dia.mdc` (`hoja-dibujo-y-citas.md`).
- Desde el día 59, Biblia sigue `.cursor/rules/biblia.mdc`: sin explicación, la cita primero, una fila en blanco y después las preguntas. Los días 59 y 60 ya publicados conservan quince. Una clase nueva, desde el día 61, lleva seis: dos del Antiguo Testamento, dos de poesía o sabiduría y dos del Nuevo Testamento. Cada pregunta dice el tipo de respuesta, como el día 60. Los días 1 a 58 no se reescriben. Al revisar Biblia, si hay un error, la metadata de la IA nombra los versículos que el análisis debía usar. Cada pregunta de Biblia lleva `citations`. La revisión exige la cita solo cuando la pregunta la pide. Si la pregunta no pide cita, no se penaliza la respuesta por no traerla. Si la pregunta sí pide cita, faltar la cita es un fallo. En las clases nuevas, la pregunta misma pide la cita (`hoja-dibujo-y-citas.md`).
- En la vista de hoja la barra 3 solo lleva la mano. Se dibuja en el par inmersivo, en la actividad inmersiva y en el dictado. La clase inmersiva no deja dibujar. En la actividad inmersiva no se pasa a la pregunta siguiente hasta el 100, y los cuadritos siguen grises hasta ese 100. Continuar con puntaje 100 abre la pregunta siguiente en la actividad inmersiva, o la hoja completa si era la última. Esa regla vive junta en el código, en `docs/continuar-puntaje-perfecto.md` y en `.cursor/rules/continuar-puntaje-perfecto.mdc` (`hoja-dibujo-y-citas.md`).
- En la actividad inmersiva y en el par inmersivo, mientras el modal Debatir está abierto, acercar, dibujar, borrar, deshacer y vaciar operan ese modal, no el recuadro de respuesta. Se ocultan la barra 2, Revisar y Chat. Al cerrar, vuelven. Fuera de esos dos modos, Debatir se queda como estaba. Esa regla vive junta en el código, en `docs/debatir-modal.md` y en `.cursor/rules/debatir-modal.mdc` (`hoja-dibujo-y-citas.md`).
- Los recuadros de pregunta y de respuesta conservan la proporción y la medida de la hoja carta. El recuadro de respuesta queda siempre visible, dashed `#ccc` y sin fondo (`.cursor/rules/fragmentos-hoja.mdc`). En la actividad inmersiva y en el par inmersivo, el texto del recuadro de pregunta mide 0,765 del tamaño de la hoja. El recuadro de respuesta y la vista de hoja no cambian (`fragmentos-de-hoja.md`).
- Las hojas de actividad de escritura a mano no llevan rayas verticales de fondo. Las letras no tienen el mismo ancho: la M es más ancha que la Y. Las rayas horizontales de caligrafía se quedan (`.cursor/rules/escritura-sin-cuadricula.mdc`, `escritura-sin-cuadricula.md`).
- Toda evaluación de IA pone primero el contenedor de ortografía y gramática, pase o falle. La ortografía mira la tinta en un pedido propio, con su puntaje. Si ese pedido lista detecciones, un tercer pedido vuelve a mirar el mismo recorte y conserva solo las que la letra sí muestra. El puntaje de ortografía y las pastillas usan solo esas detecciones. El contenido mira la misma tinta en otro pedido y no baja por ortografía. Esos errores se leen en pastillas (`.cursor/rules/review-question-meta.mdc`).
- En las clases nuevas, la pregunta dice de forma explícita cada requisito que la revisión va a calificar. La especificidad de la pregunta iguala la mayor especificidad de la respuesta esperada, del ejemplo y de la revisión. Si hay que explicar una distinción, la pregunta lo dice. Lo que la pregunta deja abierto se acepta con cualquier explicación válida. La revisión nunca es más específica que la pregunta. Faltar un requisito que la pregunta sí dijo sigue siendo un fallo. Esta regla no reescribe las preguntas de los días ya publicados (`.cursor/rules/class-creator.mdc`, `especificidad-de-la-pregunta.md`).
- En las clases nuevas, la pregunta misma dice que la respuesta se espera desde una perspectiva protestante reformada. Al revisar, esa cosmovisión es la lente permanente aunque la pregunta no la nombre. La regla de calificar solo lo explícito gobierna las citas y los demás requisitos extra que la pregunta no dijo. Esta regla no reescribe las preguntas de los días ya publicados (`.cursor/rules/class-creator.mdc`, `especificidad-de-la-pregunta.md`).
- No hay tests en este repo. No agregues `*_test.go`, `*.test.js`, proyectos de test de .NET ni pasos de test (`.cursor/rules/no-tests.mdc`).
- No hay Android SDK en esta máquina. El escritorio y Android ya no están en el repositorio.
- Nunca reemplaces una hoja con tinta por un SVG vacío.
- Nunca imprimas claves, cookies, tokens CSRF, coordenadas de trazos ni cuerpos SVG en logs o en el chat.
- Al terminar: compila lo que tocaste, commit, push y mira el Deploy hasta que quede verde (máximo 3 intentos de arreglo).
