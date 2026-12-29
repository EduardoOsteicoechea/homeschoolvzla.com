# Flujo de trabajo

## Compilar solo lo que tocaste

| Tocaste | Corre | Desde |
| --- | --- | --- |
| `backend/**` | `go build ./...` y `gofmt -l <archivos>` (debe salir vacío) | `backend/` |
| `frontend/**/*.js` | `node --check <archivo>` en cada archivo tocado | raíz |
| `android/**` | nada. La carpeta ya no está en el repositorio | — |
| `desktop/**` | nada. La carpeta ya no está en el repositorio | — |

No hay `npm run build`: el frontend es estático y se sube tal cual.

## Versiones que hay que subir a mano

| Cuándo | Qué subir | Dónde |
| --- | --- | --- |
| Cambia JS del editor o una librería que importa | `actividades-editor.js?v=N` | `frontend/app/clases/index.html` y `frontend/app/actividades/editor/index.html` |
| Cambia cualquier JS o CSS servido | `const CACHE = "hs-shell-vN"` | `frontend/sw.js` |
| Cambia Kotlin (solo si se reanuda Android) | `versionCode` +1 y `versionName` | `android/app/build.gradle.kts` |
| Cambia el escritorio | nada en la web. El exe no se sube al VPS | `desktop/` |

Si no subes el service worker, los navegadores siguen con el JS viejo en caché.

Valores actuales: `?v=114`, `hs-shell-v278`, `versionCode = 29`, `versionName = "2.18"`. El menú carga `app.js?v=4`. El CSS del editor va en `site.css?v=77`. El creador v2 carga `site.css?v=143` y `v2-creador.js?v=48`. Las clases v2 cargan `site.css?v=172` y `v2-clases.js?v=114`. La hoja v2 carga `v2-sheet.js?v=28`. El marketplace v2 carga `site.css?v=141` y `v2-marketplace.js?v=15`. X-ray carga `xray.js?v=6`. Logic Noder carga `site.css?v=172` y `logic-noder.js?v=5`. La semana carga `curriculum.js?v=27`. Entrar carga `site.css?v=142`. La portada carga `site.css?v=142`. Las demás páginas cargan `site.css?v=141`.

La programación de tercero desde D51 está en `frontend/eoschool/requirements/curriculum/day-sheets/`. Al cambiar las fichas sube `contentRevision` en `day-sheets-manifest.json`. El calendario, los feriados y la correspondencia entre áreas se explican en [la guía de las semanas 11 a 40](../docs/tercero-semanas-11-40.md). Al redactar una hoja de esos días, la ficha es la fuente del proyecto, la fase, el objetivo y las actividades (`.cursor/rules/update-class.mdc`). Desde el día 49 la hoja es una retícula de cuatro columnas. La semana 11 usa esa misma retícula. Desde el día 59 la clase se crea en `/app/v2/creador` (`.cursor/rules/class-creator.mdc`). Desde ese mismo día, Biblia sigue `.cursor/rules/biblia.mdc`. Una clase nueva de Biblia lleva seis preguntas: dos del Antiguo Testamento, dos de poesía o sabiduría y dos del Nuevo Testamento. Cada pregunta de Biblia lleva `citations`. La revisión exige la cita solo cuando la pregunta la pide. En las clases nuevas, la pregunta dice de forma explícita cada requisito que la revisión va a calificar, y la revisión nunca es más específica que la pregunta. En esas mismas clases, la pregunta misma dice que la respuesta se espera desde una perspectiva protestante reformada. Al revisar, esa cosmovisión es la lente permanente aunque la pregunta no la nombre. La regla de lo explícito sigue valiendo para citas y para otros requisitos extra que la pregunta no dijo (`.memory/especificidad-de-la-pregunta.md`). Pedir una clase nueva usa `POST /api/v1/homework-v2/generate` o `POST /api/eoschool/curriculum/homework-v2/generate`, y desde el día 59 esa generación coloca columnas y filas en blanco. Hasta el día 60 coloca Filas o Reticular, salvo la Biblia asignada del día 60, que sigue en Líneas. Desde el día 61, toda materia que no sea Matemática coloca Líneas, con las rayas discontinuas de caligrafía, y Matemática sigue en Reticular. El recuadro de respuesta de Líneas mide de 6 a 10 líneas, igual que la Biblia del día 60. La hoja llena las cuatro columnas antes de abrir la siguiente. El reparto no tiene que ser parejo. Si la cuarta columna queda vacía y la hoja siguiente tiene contenido que cabe, ese contenido vuelve. La hoja de evidencia es siempre la última: si las preguntas no caben, la hoja extra de actividad va antes de la evidencia (`docs/hoja-evidencia-ultima.md`). Las preguntas de Biblia van siempre sobre los pasajes de la lectura de ese día (`docs/biblia-lectura-del-dia.md`). En la semana 13, días 61 a 63, Lenguaje, Identidad, Ciencias e Inglés llevan diez preguntas. IA, Biblia y Matemática no cambian ese recuento. Los días 1 a 58 no se rehacen con esa regla. La hoja se imprime en español: las líneas `@@EN` no se dibujan en la web ni en el escritorio. La materia Inglés sigue en el programa. Si el día tiene una disposición publicada con Guardar, o un `*.disp.json` embebido, la imagen y las preguntas fijadas usan esas cajas; si no, el texto baja por las columnas y la imagen espera a que el administrador suelte una caja en `/app/preparacion`.

## Commit y push (PowerShell)

- Encadena comandos con `;`, no con `&&`.
- Dentro de comillas dobles, PowerShell no acepta `\"`. Usa comillas simples por fuera.
- El mensaje de commit va entre comillas dobles, en español y explicando el porqué.
- `git status` primero. Agrega solo los archivos de tu tarea, por nombre.
- No hagas `amend` de commits publicados ni `push --force`.

Nunca hagas stage de:

- `.env`, `.homework/.env`, `.homework/inbox/`
- el keystore `C:\Users\eduar\homeschool-release.keystore`
- `data/ELA_Standards1.pdf`, `data/Math_Standards1.pdf`, `data/PRIMARY_national_curriculum.pdf`, `data/curriculum-workbook.xlsx` (están sin seguimiento a propósito)

## Deploy

Un push a `main` corre `.github/workflows/deploy.yml`. Hace solo lo que cambió:

- `frontend/**` → sube los archivos estáticos.
- `backend/**` → compila el API para Linux, lo sube y reinicia el servicio.
- `android/**` ya no está en el repositorio. El Deploy no arma el APK.

Para mirarlo:

```text
gh run list --branch main --limit 3 --json databaseId,headSha,status,conclusion
gh run watch <id> --exit-status
gh run view <id> --log-failed
```

Espera unos segundos después del push: si no, `gh run list` todavía muestra el run anterior. Compara `headSha` con tu commit.

Si falla, lee el log, arregla lo mínimo y vuelve a subir. Después de 3 intentos fallidos, para y reporta.

## Nginx

El WebSocket de la tinta necesita `location = /api/eoschool/curriculum/homework/ink` en nginx. No pidas recargar nginx salvo que cambie esa ruta.

Las rutas de clases v1 (`/app/clases` y `/app/actividades`) quedan comentadas y redirigen a `/app/v2/clases`. El menú abre Clases en esa ruta.
