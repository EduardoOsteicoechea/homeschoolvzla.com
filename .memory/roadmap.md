# Roadmap

## Hecho

| Versión | Qué cambió | Por qué |
| --- | --- | --- |
| 2.13 | Simplificación RDP de trazos en web, Android y servidor | Hojas de varios MB cerraban la app |
| 2.14 | La sala abre con `https://`; el crash se sube desde otro hilo; rellenos nativos | `wss://` rompía OkHttp y cerraba la clase |
| 2.15 | Curvas suaves solo al dibujar; el servidor guarda en lotes (`queuePersist`) | Trazos muy rectos; los otros aparatos veían el cambio tarde |
| 2.16 | El trazo recuerda su tema; la sala junta puntos y reintenta el WebSocket; `ShellDns`; `GET /api/health` | El negro salía blanco en modo oscuro; sin sincronización; fallos de DNS |
| 2.17 | Android renueva la sesión ante 401; reenvíos con `merge`; límite de 1,5 MB; cola sin duplicados; logs arreglados; esperas crecientes; trazo 1,5× (0.1125 mm); eps 0.03 | A los 15 min todo daba 401; un reenvío podía borrar trazos de otro aparato; los logs no salían |
| 2.18 | Indicador de sincronización en la barra (web y Android); volver a entrar cuando la sesión vence; CSRF sin estado (HMAC); renovación de a una con 409 en carreras | El niño no sabía si su tinta llegó; la app quedaba "conectada" sin poder guardar; cada deploy invalidaba los CSRF |
| web | El generador de clases pasa a `/app/preparacion`. El escritorio deja esa pantalla y se queda en abrir la hoja, dibujar, guardar en local, subir en cola y sincronizar. | La clase se publica desde cualquier lugar al pulsar Guardar. |
| web | Se quitan `desktop/` y `android/` del repositorio. La app se programa solo en la web. | Esas carpetas ya no se compilan ni se despliegan. El historial de git las conserva. |
| web | En el modo inmersivo el chat se abre entre las dos barras y el recuadro. Cada envío manda la foto de la pregunta con el texto, se lee con los criterios de la clase y, si el mensaje salió del micrófono, se contesta en voz. | La revisión en vivo usa la misma clave de ElevenLabs para oír y para hablar. |
| web | Al cerrar el chat se corta el micrófono, aunque todavía se estuviera abriendo, y no empieza la voz de una respuesta que llega después. | El navegador seguía escuchando con el chat ya cerrado. |
| web | Después de revisar, cada pregunta muestra su puntaje en la hoja, el informe marca bien o mal, y la semana recibe la nota de la clase. | La revisión terminaba y el cuadrito de la semana seguía vacío. |
| web | El puntero del lápiz sigue visible mientras se traza, con forma de lápiz o de goma, y el botoncito del lápiz deja el borrador. | Al apoyar el lápiz el puntero se iba, y no había forma clara de pasar a la goma desde el propio lápiz. |
| web | El puntero del lápiz y el de la goma van al doble, y el botoncito alterna entre los dos. | El dibujo quedaba chico y el botoncito solo encendía el borrador. |
| web | El cuadrito de cada pregunta es verde por encima de 70, amarillo de 50 a 70 y rojo por debajo de 50. El modal dice si el promedio es aprobado, golpeado o raspado. | El acierto solo se veía bien o mal, y el informe no nombraba el promedio. |
| web | Lenguaje del día 52 dice que las preguntas de color salen de la pregunta 1, y cada revisión manda las demás preguntas. La hoja sigue editable y se puede volver a revisar mientras el día no haya pasado. | La nota del rollo buscaba el color en la clase, y una revisión cerraba la hoja el mismo día. |
| web | Inteligencia artificial del día 52 queda en la hoja de la clase, sin la hoja de preguntas. Con el video subido la nota es 100. | La ejecución era el video, y las preguntas de la segunda hoja no medían esa tarea. |
| web | Cada recuadro de la planilla de matemática muestra su puntaje arriba a la derecha. La hoja de evidencias sigue en todas las materias y no entra en la nota si no hay fotos. | La revisión de las multiplicaciones no dejaba el cuadrito en el recuadro. |
| web | En la multiplicación larga, una línea corrida vale con los dígitos del producto. El cero del número se conserva; solo se omite el cero del lugar. | 1320 × 311 tenía bien 1320, 1320, 3960 y 410520, y la segunda línea salía mala. |
| web | Cada recuadro de la planilla lleva el tipo de ejercicio: tabla, multiplicación o división. La división se revisa por el cociente y el residuo. | 756 ÷ 6 se leía como una multiplicación y salía en 0. |
| web | La dirección de la clase guarda la hoja y el recuadro abierto, de la actividad o de la clase. Al recargar se abre ese mismo. | Recargar volvía a la hoja y perdía el recuadro. |
| web | Al recargar, la clase abre el recuadro que ya estaba en la dirección y no el primer párrafo. | El arranque abría la clase en el párrafo 1 y reescribía la dirección. |
| web | Los puntos de la barra de la actividad miden el doble. | Costaba verlos y acertar el clic. |
| web | La clase abre en lectura: el primer botón de la segunda barra muestra un párrafo grande, solo lectura, con flechas y «1 de n». El segundo botón deja ver la hoja completa. | El texto de la clase se leía en cuatro columnas pequeñas. |
| web | El día 52, Biblia incluida, trae clase inmersiva y par. Generar una clase deja la hoja, la clase inmersiva, el modo inmersivo y el par. | Biblia abría solo en las quince preguntas y esos dos modos quedaban apagados. |
| web | El dictador, en Lenguaje, Identidad, Ciencias y Matemática. `@@DICTADO` imprime rayas y, en la actividad inmersiva, cada punto dice una oración. Se puede revisar esa oración o el dictado completo. | El niño copia al oído, sin ver el texto en la hoja. |
| web | El dictado del día 53 abre una quinta barra: bocina y revisión por oración, y el icono de revisar mira toda la columna. La hoja son dos medias páginas, con 5 mm a cada lado y rayas de 7 mm. La segunda columna sigue el mismo dictado. | La raya ocupaba el ancho de la hoja y «esta», «todo» y el chat tapaban el dictado. |
| web | Las rayas del dictado empiezan debajo de la cabecera, donde empiezan las preguntas. Lenguaje e Identidad dictan la clase en unas veinte oraciones. | Las rayas pisaban el código de la hoja y el texto era una lista corta. |
| web | El dictado abierto ocupa el ancho del panel. La bocina y la revisión miden lo mismo que los cuadritos de la barra de al lado. | La columna quedaba angosta en el centro y las filas no coincidían con los números. |
| web | Cada oración del dictado suena en un reproductor nuevo. Si el aviso de fin no llega, la cola sigue a la pausa de copiar. | El mismo reproductor se quedaba mudo en la segunda o tercera oración y había que recargar. |
| web | La corneta y la raya llevan el mismo número. Una corneta nueva corta la anterior. El audio ya bajado se vuelve a oír sin llamar otra vez a ElevenLabs. | No se sabía qué bocina era qué raya, y varias cornetas seguidas dejaban la voz pegada. |
| web | La voz del dictado espera como máximo doce segundos y solo una oración llama a ElevenLabs a la vez. | Varias llamadas largas ocupaban las conexiones y la página quedaba pegada. |
| web | En la clase inmersiva y en el par, el dictador de la barra de la clase lee la diapositiva que está en pantalla. Mientras suena, la corneta se vuelve tres palitos que se mueven. | El niño oye el párrafo grande y ve que la voz sigue. |
| web | Al abrir la clase, el dictador baja en segundo plano las voces de las diapositivas y del dictado, y las guarda. | El toque suena al instante, sin esperar a que se genere la voz. |
| web | El servidor genera una sola voz a la vez, reutiliza el dibujo de la hoja y no vuelve a rasterizar una foto que ya está guardada. | El API sigue atendiendo la clase mientras prepara el audio. |
| web | En el par y en la actividad inmersiva, los botones de la actividad van en una tercera barra. Los puntos de las preguntas se envuelven y la cabecera crece. | Esos botones ocupaban la cabecera, y los puntos se iban de lado en una sola fila. |
| web | La clase, el par y la actividad tienen una barra de progreso: puntos en columna y, abajo, anterior y siguiente. Esos modos ya no tienen botón de cerrar. | El avance vivía en la cabecera, y cerrar repetía los botones de modo. |
| web | El «n de m» va en vertical entre las dos flechas de la barra de progreso. La cabecera de esos modos desaparece. | Esa franja solo repetía el contador y restaba alto a la hoja. |
| web | Los puntos de la barra de progreso son cuadritos con el número de la pregunta. Abajo quedan solo las dos flechas. | El contador en vertical entre las flechas no se leía, y el círculo no decía cuál pregunta era. |
| web | La revisión de la clase ocupa la vista, con el veredicto arriba y una caricatura abajo: contenta, embromada o golpeada. | El informe quedaba chico y el promedio no se veía de un vistazo. |
| web | La revisión se parte en dos: a la izquierda «Saliste…» y la caricatura, a la derecha lo escrito, y abajo Copiar junto a Continuar o Repetir. | El veredicto, el dibujo y los botones estaban en una sola columna. |
| web | La caricatura de la revisión queda al doble, en el mismo panel de la izquierda. | Se leía chica al lado del informe. |
| web | La foto de una sola pregunta sale a la misma escala que la hoja, sin agrandarla a 1600 px. | Esa foto grande hacía que una pregunta tardara más que la clase entera. |
| web | La pregunta suelta pide la foto en detalle bajo. La clase completa sigue en detalle alto. | El detalle alto conservaba la foto y alargaba esa única llamada. |
| web | La nota visible es la del último intento corregido. Los días 51, 52 y 53 tienen una celda por materia de la ficha. Asentar el día 52 o las cuentas largas escribe solo esos campos, y un guardado que borraría notas se rechaza. | Una copia incompleta del alumno, al reemplazar el documento, podía dejar la semana y Progreso sin las notas que seguían en el intento. |
| web | Inteligencia artificial del día 53 queda en 100 cuando se sube el video de la pared. Solo se escribe esa materia. | La actividad es la foto y la animación, y la hoja no tiene preguntas. |
| web | Cada multiplicación larga y cada división de la planilla va en una hoja de recuadros cuadrados. El recuadro sigue diciendo si es multiplicación o división y cuáles son los dos números. Las tablas no cambian. | La cuenta salía en cifras sueltas y el recorte no mostraba los lugares, así que la revisión leía mal la imagen. |
| web | La planilla de Matemática del día 54 es una cuadrícula de cuadros de 3 mm, sin hueco, de borde a borde. Cada tabla, producto y división ocupa casillas enteras, y la tinta usa esas mismas casillas. | El fondo y el recuadro de dibujo tenían medidas distintas, y la revisión no sabía dónde recortar. |
| web | En esa cuadrícula cada cifra, el signo y el igual van centrados en su cuadro, un poco más grandes. | «9 × 12 =» salía en una sola frase y cruzaba las líneas. |
| web | El día 54 abre las siete clases del repaso con el molde del día 53: ejemplo, nombre y preguntas. Ciencias e IA conservan la hoja de fotos. | Las hojas de hoy traían inglés debajo de cada frase y no seguían la ficha del 17 de diciembre. |
| web | En la cuadrícula del día 54, las tablas dejan una fila en blanco entre preguntas y las casillas del hueco entre columnas quedan en #ddd. | Las tablas iban pegadas y el hueco de las otras hojas no se veía en esta planilla. |
| web | La planilla del día 54 deja en blanco la fila bajo la cabecera, parte cada columna con un cuadro gris y pone tablas, redondeos, productos, divisiones y tres fotos al 5 % para dibujar. La cuadrícula es de 0,5 px y #f0f0f0. | La hoja seguía con las cuentas juntas y sin lugar para redondear ni dibujar las figuras. |
| web | En la planilla del día 54 el verde claro queda solo donde se escribe la tabla, el producto o la división. La foto va sin verde, con un 2 % de blanco, y cinco filas debajo. La raya vertical de la división mide tres cuadros. | El verde tapaba la foto, la raya de la división bajaba de más y salían recuadros vacíos. |
| web | Matemática del día 54 es solo la cuadrícula. Cada redondeo dice el lugar y el modo, y la casilla de la respuesta va en verde claro. | La clase abría otra hoja, y centena no decía si era alza, baja o aproximada. |
| web | En la división del día 54 el dividendo y el divisor van en la fila de arriba, la raya vertical mide un cuadro y el verde queda en el trabajo de abajo. Los huecos entre columnas quedan blancos, sin cuadrícula. | La raya bajaba de más, el verde ocupaba la fila de los números y esos huecos seguían en gris. |
| web | La raya vertical de la división sube por la fila de los números, y la fila de abajo va entera en verde claro. | El palito no llegaba arriba y los cuadros bajo el dividendo quedaban en blanco. |
| web | El dictado se revisa con signos de puntuación y tildes. Las preguntas del día 54 dicen si la respuesta es sí o no, una elección o una frase, y en Inglés si va en inglés. | La revisión pasaba una tilde o un punto, y varias preguntas no decían qué había que escribir. |
| web | Biblia, Lenguaje, Identidad, Ciencias e Inglés llevan quince preguntas con raya y sin figura. Matemática es la planilla del día 54, con exercise, A, B y el área verde. | El día 56 salió con tres preguntas y un dibujo, y la revisión miraba la figura en vez de la tinta. |
| web | La planilla del día 54 es la clase de Matemática de los días siguientes. En la semana 12 las multiplicaciones llegan a 4000, 5000 y 6000. | El día 57 seguía con el dibujo de la caja, y las cuentas largas no pasaban de 3000. |
| web | La barra izquierda tiene Subir, con confirmación. Un día ya pasado acepta el dibujo si esa materia no tiene nota. El reloj escribe solo los segundos. | Las hojas del día 53 seguían en la tablet y el servidor las rechazaba porque el día ya pasó. |
| web | El botón verde de revisar queda activo en un día ya pasado si esa materia no tiene nota. El toque que abre la revisión no la cierra. | El día 53 apagaba revisar, y en la tablet el aviso se iba al instante. |
| web | El veredicto de la revisión empieza después de las dos barras. | El recuadro arrancaba en el borde y la segunda barra tapaba la nota y el dibujo. |
| web | Si el servidor tiene más trazos que la copia de este aparato, la hoja muestra el dibujo del servidor. | La computadora seguía con una copia vacía y tapaba el SVG que ya había subido la tablet. |
| web | Subir ofrece la hoja que el servidor rechazó. Al confirmar, el dibujo se une al que ya está guardado, aunque la materia tenga nota. | Matemática del día 53 seguía en la cola y el botón decía que no había nada. |
| web | Subir también ofrece los dibujos de ese día que están en el aparato y no entraron en la cola. | Lenguaje del día 53 se veía en la tablet y el botón decía que no había nada por subir. |
| web | La nube de cada día pide confirmación y guarda en `app/archive/` una copia nueva: el PDF con la tinta y los cuadritos, y un zip con los fondos y las evidencias. La carpeta de al lado lista esas copias por fecha. | El botón solo traía el fondo en blanco y no quedaba un respaldo del día hecho. |
| web | Inteligencia artificial del día 54 da la escala en la clase. El niño pide cada paso por voz, mira un render preliminar y sube las fotos finales y el video. La materia es esa clase y la hoja de evidencias, y queda en 100 con el video. | La escala ya está dicha, y la entrega también va al sitio con la fecha del día. |
| web | Los premios (chiste o adivinanza al terminar una materia, y la línea que quedaba arriba de la hoja) quedan comentados. | Por ahora no se muestran. El catálogo sigue en el repo. |
| web | En la vista de semana la barra izquierda deja solo el menú y la pantalla completa. | Imprimir, las herramientas de la clase y los botones de Clases y Comparación no sirven mientras se elige el día. |
| web | Al abrir la hoja, cada área de pregunta y de respuesta se queda con la copia que tiene tinta. Si las dos copias tienen tinta distinta, se pregunta de a un área, lado a lado. La tinta queda en el aparato aunque la sala esté en vivo. Al recargar se pintan las notas, y revisar una pregunta guarda ese ítem sin borrar los demás. | Al recargar, una copia incompleta pisaba el último grupo de cuentas, y las notas no se veían en la tableta. |
| web | Clases v2, creador, marketplace, planes y x-ray quedan detrás del administrador. La hoja es blanca, con cabecera de una fila, y cada pregunta y cada respuesta es un ítem. v1 sigue igual. | Hace falta un modelo nuevo sin pisar la foto, la nota ni las pantallas que ya usa el niño. |
| web | `/app/v2/clases` usa las mismas barras y botones que `/app/clases`. El dictado numera párrafos. Un tray de fragmentos agrupa las copias de cada aparato, con Setear y comparación. | El formulario de v2 no era la clase, y hacía falta ver la cola de cada tableta o escritorio. |
| web | El tablero de clases v2 ocupa el panel, con estudiante, nivel, semanas desde el día 56, días y materias. Comparar usa el mismo cuerpo y la misma carga que v1. | El tablero quedaba en una grilla estrecha, los diálogos no se ocultaban y Comparar salía vacío. |
| web | En clases v2, Par y Actividad abren desde la hoja de clase. La clase inmersiva lee el párrafo en grande, con Dictador. Deshacer borra el trazo de la caja acercada y la hoja muestra esa misma tinta. | En la hoja 1 esos modos quedaban apagados, Deshacer no tocaba la caja abierta y el trazo no volvía a la hoja. |
| web | Matemática v2 muestra la misma planilla de v1, con la cuadrícula y las primeras filas. El chat inmersivo manda la foto de la pregunta abierta. | La hoja de cuentas salía sin cuadrícula, las filas de 3 mm se encogían y el chat no tenía la pregunta. |
| web | En Ver plan de clases v2 las materias van de a tres por columna. | Las siete tarjetas ocupaban el ancho entero, una debajo de otra. |
| web | Fragment View en la primera barra de clases v2 marca las cajas de respuesta: verde pastel si no están en cola, amarillo pastel si siguen en cola o no se guardaron. | Hacía falta ver de un vistazo qué fragmentos de la hoja ya llegaron al servidor. |
| web | En clases v2, Abrir en creador lleva a `/app/v2/creador?planDay=&section=` y genera esa clase si hay permiso. Lenguaje del día 56 enseña a recomendar con título, autor, evidencia y ajuste, con metadata de revisión. | Desde la hoja no se podía abrir el generador de esa misma clase, y la revisión no tenía la respuesta esperada ni el tipo. |
| web | La hoja y la clase inmersiva de v2 muestran viñetas y negritas. Lenguaje del día 56 usa esas marcas en la recomendación literaria. | Las listas se aplastaban en un párrafo y la lectura grande perdía el formato. |
| web | En clases v2, los cuadritos de la barra de progreso se desplazan y dejan ver las flechas de abajo. | Con muchas unidades, los cuadritos tapaban la sección inferior de esa barra. |
| web | El creador v2 elige la hoja con un desplegable y muestra las capas en una barra a la izquierda. | La clase generada tiene varias hojas y el tray de capas quedaba debajo, fuera de la vista. |
| web | En clases v2 el botón de grosor muestra el icono, y el área dibujable de la actividad inmersiva guarda la misma proporción que el fragmento de la hoja. | El grosor quedaba en un hueco vacío y el lienzo inmersivo se estiraba distinto al recuadro de la respuesta. |
| web | El creador v2 elige año, semana, día, materia y hoja; añade fragmentos con +, los mueve y redimensiona, y guarda sus datos y campos extra. | Hacía falta colocar cada caja, ver el objetivo de la ficha y editar la metadata de la pregunta. |
| web | En el creador v2, año, semana, día, materia, hoja, título y objetivo quedan en una barra izquierda, delante de las unidades. | Esos datos ocupaban la franja de arriba y tapaban la hoja. |
| web | En v2, el recuadro de respuesta queda dentro del ítem de la pregunta y se mueve con ella. | La respuesta era una caja hermana y se podía separar del enunciado. |
| web | En el creador v2, el botón activo queda marcado, la mano panea sin arrastrar ítems, y los rectángulos de fragmentos se ven hasta que se ocultan. | El acento no se distinguía del texto, la mano seguía moviendo cajas y no había cómo apagar los recuadros. |
| web | El creador v2 pliega datos, fragmentos y edición con un botón en el centro del borde derecho de cada barra. | Esas barras ocupaban el ancho y no se podían recoger para ver la hoja. |
| web | La generación v2 ajusta cada caja a los módulos de línea y estima las líneas de respuesta por la cantidad de palabras. | El recuadro de respuesta no seguía la retícula y no tenía en cuenta cuánto hay que escribir. |
| web | En el creador v2, el recuadro de respuesta se pinta de azul. | El acento era el mismo negro del texto y la caja de respuesta no se distinguía de la pregunta. |
| web | Al plegar una barra del creador v2 queda una franja de 30 px con el nombre en vertical, y los datos del rectángulo también se pliegan. | Al recoger la barra desaparecía y no se sabía qué se había plegado; el panel del fragmento no tenía plegador. |
| web | En el creador v2, al elegir la pregunta el recuadro de respuesta queda punteado, y al elegir la respuesta queda punteada la pregunta que la contiene. | No se veía el par inseparable mientras se editaba una de las dos cajas. |
| web | El nombre de la barra plegada del creador v2 queda arriba. | El texto vertical estaba en el centro y costaba leer de qué barra se trataba. |
| web | En el creador v2, la fuente sigue la retícula de la hoja. Las hojas de filas encajan las cajas en vertical; las reticulares de Matemática encajan en horizontal y en vertical. | El texto y los recuadros no caían sobre las bandas del fondo. |
| web | El creador v2 deja elegir el tipo de hoja, Filas o Reticular, y muestra el título de la actividad en la primera línea. | El tipo no estaba en la barra de datos, y la pregunta 1 empezaba debajo de un título que no se veía. |
| web | El creador v2 sube un JSON `homework-v2-class` y genera la clase colocada. En hojas de filas el alto va en filas y el ancho en %; en la cuadrícula el ancho va en filas. | Un agente puede entregar la clase hecha, con el placing, y la app la lee entera. |
| web | `GET /api/v1/docs` trae el esquema y la instrucción precisa del JSON de clase. El creador baja ese JSON y copia la documentación para pegarla en un chat. | El agente lee el contrato vivo, y el adulto saca la clase o el texto sin armarlo a mano. |
| web | El panel principal del creador v2 queda sin padding. El texto de título, párrafo y pregunta conserva el tamaño de la fila, hace wrap y se oculta al pasar el alto del recuadro. | Al acercar la hoja el padding recortaba el zoom, y el texto se salía de la caja. |
| web | La actividad inmersiva de clases v2 pinta el par pregunta y respuesta con las mismas cajas y proporciones del editor. | El enunciado se reacomodaba fuera del recuadro y el fragmento no coincidía con la hoja. |
| web | La revisión individual y la global de clases v2 abren el informe con la nota, y el recuadro de puntuación queda en la esquina de la respuesta. El trazo ya no se corta al terminar. | El aviso caía en la cuadrícula de semanas, la nota no se veía en la caja, y al guardar se volvía a pintar la hoja encima del trazo siguiente. |
| web | La comparación de programas incluye Inglés: Chile 3.º básico, España LOMLOE segundo ciclo y la meta local de Homeschool Venezuela. Las clases de Inglés no cambian. | El programa de Inglés no tenía con qué contrastarse, y la clase del día 56 no seguía un sílabo de lengua. |
| web | La hoja v2 de matemática pinta cada ejercicio y su respuesta en el módulo de la cuadrícula. Las hojas de filas llenan de izquierda a derecha y el título queda encima de lo que abre. | La planilla salía en blanco y las preguntas se repartían por las cuatro columnas, lejos de su título. |
| web | Cualquier cuenta con sesión entra a clases v2, al creador, al marketplace y a x-ray, igual que el administrador. Planes sigue en el administrador. | Esas pantallas y el API pedían rol admin, y el resto de las cuentas no podía usar la app v2. |

## Siguiente, en orden

1. **Reconexión de la sala en la web con espera creciente.** Hoy es 1,5 s fijo (`joinInkRoom` / `openInkEvents`). El escritorio ya espera 1 s, ×2, máximo 15 s, y vuelve a 1 s al recibir `hello`.
2. **Vigilar el tamaño de las hojas.**
   - Con eps 0.03 cada trazo guarda más puntos.
   - Si una hoja pasa de 1,5 MB, el `PUT …/answer` la rechaza.
   - El servidor compacta desde 100 KB (`inkCompactTriggerBytes`). Si molesta, sube el eps a 0.05 en la web y en el servidor.
3. **Una sola fuente para las constantes de tinta.** Que el API sirva eps, grosor y distancia mínima, y que la web los lea. Hoy viven copiadas y pueden desalinearse.
4. **Guardar por trazo en vez de la hoja entera.** La red de seguridad manda el SVG completo. Mandar solo los trazos sin `ack` reduce bytes y choques.
5. **Límite de intentos en login y refresh.** El contrato de seguridad lo pide. Verifica si existe; si no, agrégalo por IP y por cuenta.

## Cómo trabajar un punto del roadmap

1. Lee el archivo de `.memory/` que lo explica.
2. Haz el cambio en la web y en el servidor si toca el API. El escritorio y Android ya no están en el repositorio.
3. Sube las versiones (`flujo-de-trabajo.md`).
4. Compila, commit, push y mira el Deploy.
5. Actualiza este archivo: mueve el punto a "Hecho" con su versión y su porqué.
