# Continuar con puntaje 100

Esta regla vive junta en tres sitios. Un cambio en uno exige el mismo cambio en los otros dos:

- código: `frontend/js/pages/v2-clases.js`, función `continuePerfectAsk`
- documentación: `docs/continuar-puntaje-perfecto.md`
- regla de Cursor: `.cursor/rules/continuar-puntaje-perfecto.mdc`

Cuando una pregunta queda completamente aprobada, con puntaje 100, y el usuario pulsa Continuar:

- Si la clase estaba antes en actividad inmersiva, se abre la pregunta siguiente en ese modo inmersivo.
- Si esa pregunta perfectamente calificada es la última, se abre la vista de la hoja completa.

Un puntaje menor que 100 no toma este camino de Continuar.

La revisión, la réplica y el avance de la actividad se quedan como están, salvo este camino de Continuar.

En la actividad inmersiva, Continuar solo aparece cuando el puntaje de la pregunta es 100. Repetir deja la pregunta abierta. El par inmersivo, el dictado y el resultado de la clase entera conservan el Continuar que solo cierra el resultado.

La memoria del avance está en `.memory/hoja-dibujo-y-citas.md`. El puntaje de la pregunta está en `.cursor/rules/v2-class-score.mdc`.
