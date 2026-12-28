# Preguntas de Biblia en la lectura del día

Esta regla vive junta en tres sitios. Un cambio en uno exige el mismo cambio en los otros dos:

- código: `backend/pkg/pdf/bible_reading.go`, funciones `BibleDayReading`, `BibleTextOffReading` y `BibleSheetOffReading`; y `backend/eoschool_homework_v2.go`, funciones `homeworkV2BibleReadingOK` y `staleBibleOffReadingV2Sheet`
- documentación: `docs/biblia-lectura-del-dia.md`
- regla de Cursor: `.cursor/rules/biblia-lectura-del-dia.mdc`

Ninguna pregunta de otro pasaje puede entrar en una clase de Biblia. Las preguntas de una clase de Biblia van siempre sobre los pasajes bíblicos de la lectura de ese día.

La lectura del día es la que nombra la hoja de esa clase: el Antiguo Testamento, la poesía o sabiduría y el Nuevo Testamento de esa jornada. El pasaje de trabajo de la semana no sustituye esa lectura. Si la clase de hoy lee Juan 11, una pregunta no puede pedir Juan 13.

Si una pregunta cita un libro o un capítulo que esa clase no lee, la clase no se publica. Al abrir una hoja guardada, si una pregunta cita un pasaje ajeno, la clase se vuelve a generar.

No se inventa un pasaje de recambio. Se usa el pasaje que esa clase de Biblia sí está leyendo.

```text
❌ BAD: el día 61 lee Juan 11 y la pregunta 6 pide la toalla de Juan 13:3-15
✅ GOOD: esa pregunta 6 pregunta sobre Juan 11, el pasaje que esa clase sí lee
❌ BAD: el día 56 lee Juan 5 y las últimas preguntas piden los panes de Juan 6
✅ GOOD: esas preguntas se quedan en Juan 5
```

La memoria de esta lectura está en `.memory/hoja-dibujo-y-citas.md`. El recuento y las citas de cada pregunta están en `.cursor/rules/biblia.mdc`.
