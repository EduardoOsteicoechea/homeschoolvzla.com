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

En las clases nuevas, desde ahora:

- La pregunta misma dice que la respuesta se espera desde una perspectiva protestante reformada.
- El niño lee ese requisito en la pregunta.

Al revisar:

- La regla de calificar solo lo que la pregunta dice de forma explícita gobierna las citas y los demás requisitos extra que la pregunta no dijo.
- La cosmovisión protestante reformada es la lente permanente para analizar las respuestas, aunque la pregunta no la nombre.
- Si una respuesta no está comunicada de manera protestante reformada, el texto del error y el razonamiento tienen que decirlo.

Esta regla no reescribe las preguntas de los días ya publicados. No se vuelve a penalizar una cita que la pregunta no pidió.

## Por qué está así

La respuesta esperada, el ejemplo y el tipo viven en `{materia}.review.json`. No se imprimen en la hoja y no se le dictan al niño. Si esos campos piden un detalle que la pregunta no dijo, la revisión puede marcar un error por algo que el niño nunca vio. La pregunta es lo que él lee. La revisión no puede ser más exigente que esa pregunta.

Si la pregunta sí pidió una distinción, faltar esa distinción es un fallo. Lo abierto no se cierra con un detalle oculto.

La revisión de contenido dice que la perspectiva de la evaluación es protestante reformada. En las clases nuevas, la pregunta misma también lo dice, para que el niño lo lea. Al revisar, esa cosmovisión es la lente permanente aunque la pregunta no la nombre. La regla de lo explícito sigue valiendo para citas y para otros requisitos extra que la pregunta no dijo.

## Dónde se escribe y dónde se revisa

La regla de redacción está en `.cursor/rules/class-creator.mdc`. El manual del día está en `.cursor/rules/pedir-clases.mdc`. La metadata de revisión está en `.cursor/rules/review-question-meta.mdc`. Biblia sigue también `.cursor/rules/biblia.mdc`. En Biblia, cada pregunta lleva `citations`. En las clases nuevas de Biblia, la pregunta pide esa cita, porque la revisión no puede ser más específica que la pregunta. Al revisar, el prompt comprueba si la pregunta pidió una cita. Si la pregunta no la pidió, no se penaliza la respuesta por no traerla. Si la pregunta sí la pidió, faltar la cita es un fallo.

El juez de contenido lee esa misma regla en `backend/review_criteria.go`: el sistema del texto, el del dibujo, el mensaje de usuario y el bloque de la respuesta esperada. Ese mismo juez usa la cosmovisión protestante reformada como lente permanente, y exige la cita bíblica solo si la pregunta la pidió. También devuelve `reasoning`, el razonamiento oculto de la conclusión, y la revisión lo guarda y lo muestra. El prompt pide devolver siempre `reasoning` y no dejar ese campo vacío. La ortografía no cambia.
