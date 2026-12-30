# Hoja, dibujo, avance y citas de Biblia

Estas reglas mandan la clase v2. El código las sigue. El detalle de las barras está en `.cursor/rules/barras-y-menu.mdc`. Biblia está en `.cursor/rules/biblia.mdc`.

## Vista de hoja

En la vista de hoja la barra de dibujo, la barra 3, queda visible. El único botón de esa barra es la mano. La mano mueve la hoja y acerca o aleja. El lápiz, el color, la goma, el grosor, deshacer, borrar este fragmento, revisar y el chat no están en esa vista. El lápiz no escribe sobre la hoja completa.

## Dónde se dibuja

Las herramientas de dibujo solo están en el par inmersivo, en la actividad inmersiva y en el dictado. La clase inmersiva no deja dibujar y no abre la barra 3.

Logic Noder, en `/app/logic-noder`, pone esa misma barra de dibujo inmediatamente a la derecha de su barra lateral: Mover, Lápiz con el botoncito de goma, Color, Goma, Grosor, Deshacer y Borrar este fragmento. El círculo de color lleva borde, para que el blanco se vea sobre la barra. La barra se pliega con el mismo plegador, y ese chevron se ve sobre el fondo oscuro del lienzo. Cada nodo con escritura a mano tiene Expandir, también el Enunciado para análisis. Expandido, el recuadro muestra las líneas de la actividad inmersiva. Plegado, el nodo vuelve al lienzo. Shift y clic eligen varios nodos, y esos nodos se arrastran juntos. Suprimir borra la selección. G agrupa la selección en un marco verde con un campo para el nombre. En la conclusión y en el Análisis de enunciado, la entrada de arriba es el conjunto hermenéutico y la de abajo es el conjunto de premisas. La tercera entrada es el Enunciado para análisis. La conclusión ya no tiene escritura a mano: un contenedor imprime la conclusión con formato, y el botón Generar conclusión queda en ese nodo. El Análisis de enunciado se ve como la conclusión, sin escritura a mano: un contenedor muestra el puntaje y el análisis del enunciado a la luz de las premisas y de las condiciones hermenéuticas, y el botón Analizar queda en ese nodo. Cada conjunto muestra sus entradas y una viñeta por cada nota conectada; al conectar, el conjunto lee esa nota. Cada premisa puede añadir una imagen o pasar a escritura de teclado. La sesión guarda la selección, los marcos, las listas, las imágenes, el texto de teclado, el nodo de análisis, sus cables, el puntaje y el análisis. Una sesión guardada que todavía llama Análisis de enunciado al nodo de escritura muestra el nombre Enunciado para análisis y conserva lo escrito. Revisar y Chat siguen siendo de la clase; el análisis de Logic Noder queda en el nodo Análisis de enunciado.

En la actividad inmersiva y en el par inmersivo, el texto del recuadro de pregunta mide 0,765 del tamaño de la hoja. El recuadro de respuesta no cambia. La vista de hoja conserva el tamaño de la hoja. El dictado no entra en este recorte.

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

## Modal Debatir

Esta regla vive junta en tres sitios. Un cambio en uno exige el mismo cambio en los otros dos:

- código: `frontend/js/pages/v2-clases.js`, funciones `debateChrome`, `paintDrawRail`, `paintZoomRail`, `paintSheetRail`, `openRebuttal`, `closeRebuttal`, `undoLast`, `clearCurrentFragment`
- documentación: `docs/debatir-modal.md`
- regla de Cursor: `.cursor/rules/debatir-modal.mdc`

Esta regla vale solo en la actividad inmersiva y en el par inmersivo. Fuera de esos dos modos, Debatir se queda como estaba.

Mientras el modal Debatir está abierto en la actividad inmersiva o en el par inmersivo, y el usuario dibuja y sube imágenes para argumentar la respuesta, cada control opera el modal Debatir, no el recuadro de respuesta. Ese recuadro queda bloqueado. Los controles son acercar, dibujar, borrar, deshacer y vaciar todo.

Mientras el modal Debatir está abierto en esos dos modos, se ocultan el botón de revisión de IA, el de chat de IA y la segunda barra lateral, la de las vistas y las hojas. En ese modo el usuario solo opera el modal de debate contra un aspecto particular de la pregunta.

Cuando el modal Debatir se cierra en esos dos modos, esos controles operan otra vez el recuadro de respuesta, la segunda barra lateral aparece, y los botones de revisión de IA y de chat de IA quedan habilitados.

## Hoja de evidencia al final

Esta regla vive junta en tres sitios. Un cambio en uno exige el mismo cambio en los otros dos:

- código: `backend/eoschool_homework_v2.go`, función `homeworkV2KeepEvidenceLast`
- documentación: `docs/hoja-evidencia-ultima.md`
- regla de Cursor: `.cursor/rules/hoja-evidencia-ultima.mdc`

La hoja de evidencia es siempre la última hoja de la clase. Las hojas de preguntas quedan juntas. Si las preguntas no caben y hace falta otra hoja de actividad, esa hoja de desborde va antes de la evidencia. La evidencia no se queda fija como tercera hoja.

## Preguntas de Biblia en la lectura del día

Esta regla vive junta en tres sitios. Un cambio en uno exige el mismo cambio en los otros dos:

- código: `backend/pkg/pdf/bible_reading.go`, funciones `BibleDayReading`, `BibleTextOffReading` y `BibleSheetOffReading`; y `backend/eoschool_homework_v2.go`, funciones `homeworkV2BibleReadingOK` y `staleBibleOffReadingV2Sheet`
- documentación: `docs/biblia-lectura-del-dia.md`
- regla de Cursor: `.cursor/rules/biblia-lectura-del-dia.mdc`

Ninguna pregunta de otro pasaje puede entrar en una clase de Biblia. Las preguntas de una clase de Biblia van siempre sobre los pasajes bíblicos de la lectura de ese día. El pasaje de trabajo de la semana no sustituye esa lectura. Si una pregunta cita un pasaje ajeno, la clase no se publica, y al abrir una hoja guardada se vuelve a generar.

## Citas de Biblia

Solo en Biblia: cada pregunta lleva un arreglo de citas posibles, `citations`, en `biblia.review.json`. La revisión exige una cita bíblica solo cuando la pregunta la pide. Si la pregunta pide esa cita, faltar la cita es un fallo: el contenido no queda en 100. Si la pregunta no pide una cita, no se penaliza la respuesta por no traerla. Las citas posibles de la metadata no añaden un requisito que la pregunta no dijo. En las clases nuevas, la pregunta misma pide la cita. Esta regla no reescribe las preguntas de los días ya publicados.
