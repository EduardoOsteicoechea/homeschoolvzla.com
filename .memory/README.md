# Memoria del proyecto homeschoolvzla.com

Lee esta carpeta antes de tocar código. Está escrita para que un modelo sin contexto previo pueda trabajar sin romper nada.

## Qué es la app

- Un niño (Elías, 8 años) hace sus clases en hojas. Escribe y dibuja con un lápiz encima de la hoja.
- La misma hoja se abre en la web (`frontend/`, HTML + CSS + JS sin framework) y en el escritorio (`desktop/`, C# y WPF). La app Android (`android/`) está pausada: el código queda de referencia y no recibe funciones nuevas.
- El servidor es un API en Go (`backend/`) con MongoDB. Nginx es la entrada pública. El API escucha en `127.0.0.1:8088`.
- Varios aparatos pueden tener la misma hoja abierta. Lo que uno dibuja aparece en los otros casi al instante.

## Orden de lectura

1. `flujo-de-trabajo.md`: cómo compilar, subir y desplegar. Qué nunca subir a git.
2. `sincronizacion-de-tinta.md`: cómo viaja un trazo del lápiz al servidor y a los otros aparatos.
3. `sesion-y-seguridad.md`: sesión, renovación, CSRF y qué pasa cuando la sesión vence.
4. `android.md`: la app del teléfono está pausada. Logs y cola viejos siguen ahí.
5. `escritorio.md`: el cliente WPF, la sesión, la tinta y cómo se compila.
6. `roadmap.md`: lo que ya se hizo, versión por versión, y lo que sigue.

## Reglas que más se rompen

- Todo cambio de la app va en la web **y** en el escritorio WPF en el mismo turno (`.cursor/rules/web-and-android.mdc`). Android no entra en ese turno.
- No hay tests en este repo. No agregues `*_test.go`, `*.test.js`, proyectos de test de .NET ni pasos de test (`.cursor/rules/no-tests.mdc`).
- No hay Android SDK en esta máquina. El APK ya no se arma en cada push: solo con un Deploy manual. El escritorio sí se compila aquí con `dotnet build desktop -c Release`.
- Nunca reemplaces una hoja con tinta por un SVG vacío.
- Nunca imprimas claves, cookies, tokens CSRF, coordenadas de trazos ni cuerpos SVG en logs o en el chat.
- Al terminar: compila lo que tocaste, commit, push y mira el Deploy hasta que quede verde (máximo 3 intentos de arreglo).
