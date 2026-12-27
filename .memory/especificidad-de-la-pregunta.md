# Especificidad de la pregunta

En las clases nuevas, desde ahora, la pregunta y la revisión dicen lo mismo.

## La regla

- La pregunta dice, de forma explícita, cada requisito que la revisión va a calificar.
- La especificidad de la pregunta iguala la mayor especificidad que exigen la respuesta esperada, el ejemplo y la revisión.
- Si la respuesta tiene que ser una distinción, la pregunta dice que el estudiante tiene que explicar esa distinción.
- Lo que la pregunta deja abierto se califica en un rango amplio: cualquier explicación válida cuenta.
- La revisión nunca puede ser más específica que la pregunta.
- El estudiante todavía puede fallar un requisito que la pregunta sí dijo. Faltar una distinción que la pregunta pidió es un fallo.

Esta regla no reescribe las preguntas de los días ya publicados.

## Perspectiva protestante reformada

En las clases nuevas, desde ahora, porque la pregunta y la revisión tienen que tener la misma especificidad:

- La pregunta misma dice que la respuesta se espera desde una perspectiva protestante reformada.
- Una regla oculta de revisión no alcanza. El niño tiene que leer ese requisito en la pregunta.
- Si la pregunta lo dijo, faltar esa perspectiva es un fallo.
- Si la pregunta de un día ya publicado no lo dijo, la revisión no exige esa perspectiva como un requisito que la pregunta no dijo.

Esta regla no reescribe las preguntas de los días ya publicados.

## Por qué está así

La respuesta esperada, el ejemplo y el tipo viven en `{materia}.review.json`. No se imprimen en la hoja y no se le dictan al niño. Si esos campos piden un detalle que la pregunta no dijo, la revisión puede marcar un error por algo que el niño nunca vio. La pregunta es lo que él lee. La revisión no puede ser más exigente que esa pregunta.

Si la pregunta sí pidió una distinción, faltar esa distinción es un fallo. Lo abierto no se cierra con un detalle oculto.

La revisión de contenido ya dice que la perspectiva de la evaluación es protestante reformada. Esa línea vive en el prompt, no en la hoja. Si la pregunta no lo dice, el niño no vio el requisito. Por eso, en las clases nuevas, la pregunta misma tiene que decirlo. Al revisar, el prompt comprueba si la pregunta lo dijo.

## Dónde se escribe y dónde se revisa

La regla de redacción está en `.cursor/rules/class-creator.mdc`. El manual del día está en `.cursor/rules/pedir-clases.mdc`. La metadata de revisión está en `.cursor/rules/review-question-meta.mdc`. Biblia sigue también `.cursor/rules/biblia.mdc`. En Biblia, cada pregunta lleva `citations`. En las clases nuevas de Biblia, la pregunta pide esa cita, porque la revisión no puede ser más específica que la pregunta. Al revisar, el prompt comprueba si la pregunta pidió una cita. Si la pregunta no la pidió, no se penaliza la respuesta por no traerla. Si la pregunta sí la pidió, faltar la cita es un fallo.

El juez de contenido lee esa misma regla en `backend/review_criteria.go`: el sistema del texto, el del dibujo, el mensaje de usuario y el bloque de la respuesta esperada. Ese mismo juez comprueba si la pregunta dijo la perspectiva protestante reformada, y si la pregunta pidió una cita bíblica. También devuelve `reasoning`, el razonamiento oculto de la conclusión, y la revisión lo guarda y lo muestra. La ortografía no cambia.
