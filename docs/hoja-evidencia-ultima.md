# Hoja de evidencia al final

Esta regla vive junta en tres sitios. Un cambio en uno exige el mismo cambio en los otros dos:

- código: `backend/eoschool_homework_v2.go`, función `homeworkV2KeepEvidenceLast`
- documentación: `docs/hoja-evidencia-ultima.md`
- regla de Cursor: `.cursor/rules/hoja-evidencia-ultima.mdc`

La hoja de evidencia es siempre la última hoja de la clase.

Las hojas de preguntas quedan juntas. Si las preguntas no caben y hace falta otra hoja de actividad, esa hoja de desborde va antes de la hoja de evidencia.

La evidencia no se queda fija como tercera hoja. Una clase con hoja de clase, una hoja de preguntas y evidencia tiene la evidencia en la hoja 3. Si las preguntas pasan a otra hoja, esa hoja extra es la 3 y la evidencia pasa a ser la última.

Al abrir una clase guardada, si la evidencia no es la última hoja, la clase se vuelve a generar.

```text
❌ BAD: la evidencia queda como hoja 3 y las preguntas que no cupieron quedan como hoja 4
✅ GOOD: las hojas de preguntas van juntas, y la evidencia es siempre la última
```

La memoria de esta hoja está en `.memory/hoja-dibujo-y-citas.md`. Los tipos de hoja están en `.cursor/rules/sheet-kinds.mdc`.
