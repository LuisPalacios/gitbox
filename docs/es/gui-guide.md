# Usar Gitbox

> Para el uso diario: cómo mantener los clones al día, leer el historial de un clon, cambiar de rama, guardar y publicar versiones, y qué hacer cuando una fila requiere atención.

Esta guía continúa donde termina [Primeros pasos](getting-started.md). Las preferencias, los terminales, los workspaces y las actualizaciones están en [Personalizar Gitbox](customizing.md).

Gitbox habla primero con palabras sencillas. Con **Términos git** activado, muestra al lado la palabra de Git, y esta guía también lo hace la primera vez: una versión guardada es un commit, publicar es un push.

## La ventana principal

![La ventana principal con llamadas numeradas sobre la barra del logo, las pestañas de sesión, la barra lateral, una tarjeta de cuenta, una fila de clon y la barra de estado](../../assets/es/annotated-window.png)

La ventana muestra cada cuenta y cada clon, y lo que necesita cada uno. Los números coinciden con las llamadas de la imagen:

1. La barra del logo. El logo **GitBox** pliega la barra lateral. A la derecha están **Pull de todo**, **Fetch de todo**, **Modo borrar** (el icono de la papelera), el botón del tema y **Preferencias** (el icono del engranaje). El botón del tema alterna entre Sistema, Claro y Oscuro. Preferencias se abre en lugar de la lista de clones, y también sus [gestor de terminales](customizing.md#el-gestor-de-terminales) y [gestor de herramientas de IA](customizing.md#el-gestor-de-herramientas-de-ia). En la pestaña de un host remoto, la cabecera de las preferencias toma el color del host y su título dice **Preferencias de {host}**. Una [píldora de actualización](customizing.md#actualizaciones-y-vuelta-atrás) aparece junto al título cuando hay una versión nueva.
2. Las pestañas de sesión. **Este ordenador** va primero, y después cada host remoto que la ventana tiene abierto. El siguiente arranque vuelve a abrir esos hosts. [Modo remoto](remote-mode.md) cubre los hosts, las pestañas y el color del host. Todo lo de esta guía funciona igual en la pestaña de un host.
3. La barra lateral, que elige la vista de su derecha. Una franja fina corona la barra lateral y la vista: gris en este ordenador, el color del host en un host remoto.
4. La tarjeta de cuenta, con la salud de la cuenta y sus botones.
5. Una fila de clon, con su estado y sus botones.
6. La barra de estado. Su primera línea muestra el mensaje más urgente: una sesión bloqueada, después los errores, la pull request seleccionada, los avisos, el progreso y la información. Su segunda línea muestra los recuentos de clones en vivo y deja sitio a un segundo mensaje urgente. **+N avisos** muestra los demás mensajes.

En macOS la ventana no tiene fila de título. Los controles de la ventana están en la barra del logo. Arrastra la barra del logo, o el espacio alrededor de las pestañas, para mover la ventana. Un doble clic ahí sigue el ajuste de barra de título del sistema. Windows y Linux mantienen el marco del sistema.

La ventana se abre con 1040 px de ancho y se reduce hasta 640 × 480. Crece tanto como la pantalla, y el contenido la ocupa. Recuerda su tamaño y su posición. Una posición que queda fuera de la pantalla, por ejemplo tras desconectar un monitor, vuelve a la pantalla principal.

**Esc**, o un clic en la ventana atenuada, cierra un diálogo, salvo que esté ocupado o espere una elección. Las filas, los nombres de cuenta y las insignias responden a **Intro** y **Espacio** cuando se llega a ellos con **Tab**. Los enlaces se abren en el navegador: `https` al momento, `http` después de un diálogo que muestra la dirección completa. Los demás enlaces se rechazan.

### La barra lateral

![La vista Requiere atención: un grupo Credenciales con una cuenta que falla y Arreglar credencial, y después los clones agrupados en Requiere atención, Trabajo local y Por detrás · listo para pull](../../assets/es/screenshot-attention.png)

La barra lateral me lleva primero a lo que me necesita:

- **Requiere atención** muestra solo lo que necesita una acción. Primero van las cuentas cuya credencial necesita un arreglo, en **Credenciales**. Después van los clones, en **Requiere atención**, **Trabajo local**, **Por detrás · listo para pull** y **No clonado**, con una cabecera por cuenta. Una fila sale de la vista en cuanto queda bien.
- **Todos los repos** muestra todos los clones, por cuenta.
- **Cuentas** muestra cada cuenta con su logo, su salud y cuántos de sus clones requieren atención. Selecciona una para abrir su vista.
- **Más** contiene **Añadir cuenta**. También contiene **Encontrados en disco** cuando Gitbox encontró clones que no pudo ubicar.

Un clon anidado en la carpeta de otra cuenta muestra una etiqueta "en *padre*".

El logo, **⌘B** en macOS o **Ctrl+B** en los demás sistemas, pliega la barra lateral a un riel de logos de proveedor. Pasa el ratón por un logo para ver los detalles y haz clic para cambiar. Por debajo de 780 px de ancho la barra lateral siempre es un riel. El atajo no hace nada mientras escribo, durante la configuración inicial ni en la pantalla de recuperación de la configuración. Gitbox recuerda la vista y el plegado entre reinicios, por sesión.

### La tarjeta de cuenta

La vista de una cuenta empieza con una tarjeta. Me dice si la cuenta funciona y qué puedo hacer con ella:

1. La marca de salud y el nombre, que abre la página de la cuenta en **Ajustes** ([Editar una cuenta](#editar-una-cuenta)). Después el proveedor y el menú ⋯.
2. La salud en palabras: **La credencial funciona**, **Funciona, con un aviso**, **Sin conexión · no se llega al servidor**, **La credencial ha fallado** o **Sin credencial configurada**. El botón de al lado arregla el problema: **Reintentar**, **Arreglar credencial** o **Configurar credencial**.
3. Los recuentos, y después **Buscar** para añadir proyectos del proveedor, **Crear** para crear uno y **Pull** para actualizar los clones de esta cuenta.

**Revisar cuenta…** en el menú ⋯ abre la página de la cuenta en **Revisión**: su salud y dónde están sus clones ([Revisar cuenta](#revisar-cuenta)).

**Buscar** y **Crear** necesitan una credencial que llegue a la API del proveedor, así que una cuenta SSH necesita un token complementario ([Credenciales](credentials.md)). Pasa el ratón por un botón desactivado para ver por qué lo está.

Cuando un token de GitHub o GitLab caduca en 14 días o menos, la salud indica **El token caduca en N días** en naranja, y aparece **Cambiar token**. Gitea, Forgejo y Bitbucket no informan de la caducidad. Una credencial rota tiñe la tarjeta de rojo, y un aviso de naranja.

### Plegar y desplegar

Haz clic en la cabecera de una cuenta en **Todos los repos** o **Requiere atención** para plegar sus clones. La cabecera sigue mostrando los recuentos, así que un plegado nunca oculta un problema. Un clon con clones dentro muestra un chevron ▾ en lugar de su punto de estado. Haz clic en el chevron para plegarlos. Gitbox guarda los plegados en `global.collapsed` ([Referencia de configuración](config-reference.md)).

## Ver qué clones me necesitan

![Filas de clones en los estados habituales (por detrás, al día, no clonado, cambios locales, rama local, por delante y divergido), con una anotación sobre un segmento de estado](../../assets/es/annotated-statuses.png)

Cada fila termina en un bloque junto a su borde derecho: las insignias de pull requests, un segmento de estado, **Pull** o **Clonar**, y los botones que abren el clon. El segmento se lee como el prompt de una shell, por ejemplo `(main ↓3)`, así que un vistazo basta para ver la rama y su estado. La página del clon, más abajo, usa palabras sencillas para los mismos estados.

El segmento contiene, en este orden:

- El logo del proveedor, cuando la rama sigue a una rama del servidor (su upstream).
- La rama en la que está el clon, incluida la predeterminada. Un nombre de más de 25 caracteres termina en `…`. Una sola versión en lugar de una rama (un HEAD desacoplado) muestra su id de commit corto, por ejemplo `1a2b3c4`.
- `↑N` para las versiones guardadas aún sin publicar (push), `↓N` para las versiones nuevas (commits) del servidor, o `≡` cuando ambos lados coinciden.
- Un lápiz con `~N` archivos cambiados y `?N` archivos nuevos (sin seguimiento), cuando el clon tiene cambios locales. Gitbox nunca los toca.

Todo el segmento toma un solo color, del primer estado que se cumple:

- Naranja: cambios locales.
- Rojo: divergido, ambos lados tienen versiones nuevas.
- Morado: por detrás. **Pull** trae las versiones nuevas.
- Azul: por delante.
- Verde: al día.
- Gris: nada en el servidor con lo que comparar. Al pasar el ratón por el segmento se nombra el caso:
  - **Rama local**: una rama que solo existe en este ordenador, lo normal para un trabajo nuevo. Un clon sin `origin/HEAD`, `main` ni `master` no tiene una rama predeterminada que Gitbox pueda nombrar, así que sus ramas también aparecen aquí.
  - **No upstream**: la rama predeterminada no sigue a ninguna rama del servidor y requiere atención.
  - **HEAD desacoplado**: el clon está en una sola versión, no en una rama. Aparece en **Trabajo local**.

Algunos estados necesitan palabras junto al segmento, o en su lugar:

- **Conflicto**, **Upstream eliminado**, **Error** (rojo): algo necesita una mirada más atenta. Haz clic en el nombre para ver los detalles.
  - Un clon en **Error** dice por qué en cuatro sitios: el texto emergente de la palabra **Error**, un mensaje rojo en la barra de estado con un botón **Ver** que abre el clon, la parte superior de cada una de sus pestañas (**Historial**, **Cambios** y **Configuración git**), y el siguiente paso de **Historial**, que dice **Este clon tiene un problema** en lugar de **Todo al día**.
  - Un clon que descargó su historial pero no tiene ninguno de sus archivos también muestra **Error**, y sus detalles dicen **Los archivos no están en este ordenador**. En Windows suele ocurrir porque el proyecto contiene nombres que el sistema no admite, como una carpeta que acaba en un espacio o en un punto, o un archivo con `|` o `:` en el nombre; entonces la causa dice **Algunos nombres de este proyecto no son válidos en Windows**. Gitbox no renombra archivos: los renombro en el proyecto desde macOS o Linux, borro la carpeta y vuelvo a clonar.
- **No clonado** (gris): el proyecto aún no está en este ordenador. **Clonar**, en el borde derecho, lo descarga.
- **Raíz no disponible** (gris): falta la carpeta de los clones, por ejemplo en una unidad desconectada.

Al pasar el ratón por el segmento, una insignia de pull requests o **Pull**, aparece una breve tarjeta de ayuda tras una pequeña pausa, y lo mismo al enfocarlos con el teclado. La tarjeta del segmento dice con palabras sencillas qué difiere del servidor, por qué Gitbox omitió un pull y qué significa cada símbolo de la fila. Cuando algunas filas necesitan una acción, el estado y los botones de las demás se atenúan un poco; todos los nombres conservan su intensidad.

Cuando la lista se estrecha, cada fila compacta su bloque derecho paso a paso, justo cuando ese bloque está a punto de tocar el nombre de un clon, para que los nombres conserven su texto. Primero se reducen los espacios. Después las insignias de pull requests conservan solo su emoji, y **Pull** se convierte en una flecha. Después el segmento deja la rama y conserva sus símbolos y cuentas. Después conserva un único símbolo en el color del estado. Por último, los botones se juntan y se estrechan un poco. Los cinco botones que abren el clon se quedan siempre, y las tarjetas de ayuda siguen dando las cuentas, la rama y el estado completo. Las filas de worktree siguen los mismos pasos: primero desaparecen las palabras de su estado, que conservan las cuentas, después la rama, y por último sus botones se juntan. Su ruta se queda en su propia línea bajo el nombre. Al pasar sobre la fila se siguen viendo la ruta completa, la rama y el estado. Cuando ya no queda nada que compactar, el nombre más largo pierde unos pocos caracteres, y la lista deja de estrecharse ahí.

## Mantener los clones al día

### Pull de todo

**Pull de todo** pone al día cada clon limpio que va por detrás, y después descarga los proyectos cuya carpeta falta. Ejecuta `git pull --ff-only --no-autostash --prune`, que solo hace avanzar una rama. **Pull** en la tarjeta de una cuenta hace lo mismo para una cuenta. El **Pull** de una fila lo hace para un clon. Su tarjeta de ayuda explica el avance rápido (fast-forward) y muestra el `git pull --ff-only` que ejecuta.

Justo antes de cada pull, Gitbox vuelve a comprobar el clon. Omite un clon con cambios locales, conflictos o una operación en curso. Nunca aparta los cambios (stash). Si un editor escribe durante el pull y Git lo rechaza, la fila informa del nuevo trabajo local. Pasa el ratón por el segmento de estado para ver por qué Gitbox omitió un clon. El pull de un solo clon también lo dice en un aviso. Mientras se ejecuta un pull, los demás botones de pull están desactivados. También siguen desactivados hasta que termina el primer fetch tras el arranque, y mientras se ejecuta **Fetch de todo**, para que un pull nunca parta de recuentos desfasados.

Con **Mostrar plan antes de Pull de todo** activado (empieza desactivado), **Pull de todo** primero muestra cada proyecto y lo que hará. Avisa cuando la última comprobación puede estar desfasada. **Cancelar** cierra el plan. **Continuar** vuelve a comprobar cada actualización y la ejecuta. El resultado cuenta los proyectos omitidos desde que se abrió el plan.

### Fetch de todo

**Fetch de todo** busca versiones nuevas en cada clon sin cambiar ninguno (fetch). Gitbox pregunta primero a cada servidor qué ha cambiado. Las cuentas de GitHub y GitLab con token responden en lotes; las demás, con un `ls-remote` por clon. Después Gitbox hace fetch de los clones que cambiaron, de los que no puede verificar y de los que llevan un día sin fetch. También poda las ramas borradas en el servidor. El **Fetch** de una fila siempre hace fetch.

La barra de estado muestra el progreso y después el resultado. Cuenta los clones con fetch, con pull, clonados, ahora por detrás, omitidos o fallidos, y dice si los cambios locales quedaron intactos. Los errores se quedan hasta que los descarto o los arreglo.

### Comprobaciones automáticas

Tres ajustes por sesión, en **Preferencias → Este ordenador → Actualizaciones**, mantienen los clones al día:

- **Comprobación rápida** (No, 1, 5, 15 o 30 minutos; 5 por defecto) hace fetch solo de los clones cuya rama cambió en el servidor. Vuelve a comprobar las credenciales y las pull requests como mucho cada 5 minutos.
- **Antigüedad máxima del fetch** (1, 6, 12 o 24 horas; 24 por defecto) da un fetch completo a un clon más antiguo.
- **Barrido en reposo** hace un fetch completo de cada clon, de uno en uno, mientras Gitbox está oculto, minimizado, sin foco o sin tocar durante 5 minutos. Omite los clones con fetch en la última hora, o en los últimos 30 minutos con una antigüedad máxima de 1 hora. También omite los clones con un archivo de bloqueo de Git, y deja de iniciar fetches cuando vuelvo.

**No** desactiva todas las comprobaciones automáticas de red, y **Fetch de todo** sigue funcionando. Las versiones anteriores guardaban No como un valor vacío que ahora se lee como 5 minutos, así que elige No de nuevo si hace falta.

Una cuenta de GitHub o GitLab sin token hace fetch en cada comprobación. También lo hace un clon con un refspec de fetch personalizado. Un fetch desde un terminal también reinicia el reloj de antigüedad máxima. Si Gitbox no puede restaurar la identidad, el origin o el aislamiento de credenciales de un clon, avisa y omite el fetch de ese clon.

### Cuando la red no funciona

Antes del trabajo de red, Gitbox hace una conexión corta por servidor para ver si responde. El trabajo para un servidor que no responde espera. Durante el trabajo, Gitbox prueba cada servidor cada 3 segundos y detiene el trabajo contra un servidor que se cae. La barra de estado nombra los servidores y ofrece **Reintentar**. Gitbox también reintenta en silencio cada 30 segundos más o menos. Los demás servidores siguen funcionando.

### Abrir Gitbox de nuevo

Cuando vuelvo a abrir Gitbox dentro del intervalo de la comprobación rápida y la configuración no ha cambiado, Gitbox muestra el último estado al momento. Ese intervalo es de al menos 5 minutos, o 15 con la comprobación desactivada. Gitbox actualiza el estado a medida que informan las comprobaciones. Lo guarda en `status-snapshot.json`, que solo puede leer su propietario y que no contiene texto de errores, URL ni tokens.

### Archivos de bloqueo y trabajo interrumpido

Las comprobaciones en segundo plano nunca toman el bloqueo del índice de Git, y siguen funcionando mientras existe un `index.lock`. Gitbox nunca borra un archivo de bloqueo. Deja un pull o un clonado interrumpido tal como lo dejó Git. Un clon detenido antes de terminar aparece como incompleto: borra su carpeta y clónalo de nuevo.

## Abrir un clon

![Un clon abierto junto a la lista, con llamadas numeradas sobre su fila marcada, el botón Volver, el selector de disposición y las tres pestañas](../../assets/es/annotated-clone-page.png)

Haz clic en el nombre de un clon para abrir su página. Las llamadas de la imagen muestran lo que contiene:

1. La fila del clon sigue marcada en la lista, con su estado y sus botones.
2. **Volver**, o **Esc**, regresa a la lista en la misma posición de desplazamiento, con el foco en la fila de ese clon.
3. El selector de disposición mueve la página a otro sitio y mantiene el clon abierto.
4. Las tres pestañas: **Cambios**, **Historial** y **Configuración git**. Un clon siempre se abre en **Historial**.

En la pestaña de un host, la página del clon muestra los datos de ese host.

### Dónde se abre el clon

**Preferencias → Apariencia → Clon abierto** elige dónde se muestra la página, y también el selector de disposición. **Preferencias → Apariencia → Detalle de versión** coloca el detalle de una versión junto al grafo del historial o debajo, o bajo la lista y el historial, como explica [Abrir el detalle de una versión](#abrir-el-detalle-de-una-versión).

![Disposición Dividida: la página del clon junto a la lista, con la pestaña Historial abierta](../../assets/es/screenshot-clone-split.png)

**Dividida**, la predeterminada, muestra el clon junto a la lista. Su fila sigue en la lista con su estado y sus acciones, así que la cabecera de la página muestra solo **Volver** y el nombre.

En **Dividida**, arrastro el divisor entre la lista y el clon para dar más espacio a cualquiera de los dos lados. La lista conserva el ancho que necesitan sus filas, nunca menos de 300 px, y el clon conserva 380 px. Cuando la ventana es demasiado estrecha para los dos, el clon cubre la lista como en **Página**, y la división vuelve cuando la ventana se ensancha de nuevo. Gitbox mantiene la proporción cuando la ventana cambia de tamaño y tras reiniciar. Al pasar por encima, el divisor se resalta, y un doble clic lo devuelve al 42 % predeterminado. Con el teclado, enfoco el divisor con **Tab** y lo muevo un 2 % cada vez con **←** y **→**.

![Disposición Página: la página del clon sobre la lista, con una cabecera que repite el estado y los botones de la fila](../../assets/es/screenshot-clone-page.png)

**Página** muestra el clon sobre la lista. La cabecera repite todas las acciones de la fila: los lanzadores, **Fetch**, **Pull**, el menú **⋯** y las acciones de reparación.

![Disposición En línea: la página del clon abierta bajo su fila, dentro de la lista](../../assets/es/screenshot-clone-inline.png)

**En línea** abre el clon bajo su fila, con el selector de disposición a la derecha de sus pestañas.

En **Dividida** y **En línea**, **↑** y **↓** abren el clon de arriba o de abajo, en el orden que muestra la lista. Se detienen en cada extremo.

En **Dividida** y **En línea**, **Tab** lleva el teclado de la lista de clones al historial, y del historial de vuelta a la lista. **Mayús+Tab** va en sentido contrario. Mientras el historial tiene el teclado, **↑** y **↓** recorren sus versiones y el clon abierto no cambia. El clon abierto y la versión abierta conservan cada uno un marcador azul, sólido en el panel que tiene el teclado y suave en el otro, así que siempre veo en qué clon y en qué versión estoy. Llegar al historial con **Tab** sin ninguna versión abierta abre **Estás aquí**.

### Las tres pestañas

**Cambios** muestra la rama con sus recuentos por delante y por detrás, las versiones entrantes, y los archivos cambiados y nuevos, según la última comprobación. Abrirla nunca hace fetch ni pull. Encima están el formulario completo de **Guardar versión** y **Publicar**, descritos en [Guardar una versión](#guardar-una-versión) y [Publicar una versión](#publicar-una-versión).

**Historial** muestra las versiones del clon como un grafo. [Leer el historial de un clon](#leer-el-historial-de-un-clon) lo explica.

**Configuración git** muestra **Contenido explicado de .git/config**. Enumera cada valor que Git usa para el autor de la versión, la URL de fetch, los helpers de credenciales y el usuario de inicio de sesión, con el origen de cada valor. Un valor que difiere de la cuenta destaca, con el motivo, como un `user.email` en la configuración propia del clon. La pestaña ofrece:

- **Reparar**, que aplica el mantenimiento de clones de Gitbox.
- **Arreglar credencial**, que abre la pantalla de credenciales. También aparece cuando la última comprobación falló o el token caduca en 14 días o menos.
- **Abrir .git/config**, que abre el archivo.
- **Comprobar de nuevo**, que vuelve a leer el archivo.

## Leer el historial de un clon

![La pestaña Historial con llamadas numeradas: la línea del siguiente paso, Términos git, Cambios sin guardar, Estás aquí en main, una versión Sin publicar, una versión Entrante con la etiqueta origin/main del servidor, y una rama del servidor](../../assets/es/annotated-history.png)

Abre un clon para ver su historial. La pestaña **Historial** muestra cada versión del clon como un grafo, de la más nueva a la más antigua, con cada rama local y cada rama del servidor, y dónde se separan y se fusionan. Leerlo nunca cambia el clon, nunca hace fetch y nunca descarga archivos que falten. Eso vale en este ordenador y en los hosts remotos, incluidos los de solo lectura.

Los números coinciden con las llamadas de la imagen:

1. La línea del siguiente paso nombra lo único que toca hacer ahora, como **Todo al día**, **Cambios sin guardar** o **Entrante**, y lo ofrece como botón. **Guardar versión…** abre el formulario de guardado dentro de la línea, **Publicar** se ejecuta allí mismo y **Pull** ejecuta el pull de la fila, con la misma tarjeta de ayuda. La línea siempre reserva sitio para dos líneas, así que el grafo no se mueve cuando cambian el clon o la rama.
2. **Términos git**, activado por defecto, muestra la palabra de Git junto a cada etiqueta sencilla (`HEAD`, `working tree`, `ahead`, `behind`) y el hash corto de cada versión. Al desactivarlo se ocultan en todas las páginas de clon.
3. **Cambios sin guardar** (working tree) va arriba, sobre un punto discontinuo, cuando hay archivos cambiados desde la última versión guardada.
4. **Estás aquí** (HEAD) marca la versión en la que está el clon, con el nombre de la rama, como `main`. Un halo en su punto y una franja teñida en su fila la hacen fácil de ver, en los dos temas.
5. **Sin publicar** (ahead) marca, con un anillo azul hueco, una versión que guardé y que el servidor aún no tiene.
6. **Entrante** (behind) marca, con un punto discontinuo y una flecha hacia abajo, una versión que tiene el servidor y le falta a mi clon. La nube de la etiqueta `origin/main` muestra hasta dónde llega mi rama en el servidor.
7. Una etiqueta gris nombra una rama del servidor, como `origin/feature/export`.

Los nombres de rama son etiquetas. La copia de mi rama en el servidor toma un tono más suave de **Estás aquí**. Una casa marca la rama predeterminada y su copia en el servidor. Mientras estoy en otra rama, la etiqueta de la rama predeterminada se vuelve azul claro y su copia en el servidor un azul aún más claro, así que las sigo viendo.

El nombre de cada autor toma uno de dos colores, y el color cambia cuando el autor cambia respecto a la fila de arriba. Un cambio de persona también dibuja una línea fina en el color del nuevo autor a lo largo de la fila. Un nombre repetido de la fila de arriba se muestra con un trazo más fino, así que los nombres que destacan son los cambios.

Cada fila muestra la fecha y la hora de la versión, en horas y minutos y en el idioma de la aplicación, así que dos versiones del mismo día se distinguen.

Cada refresco vuelve a leer el historial y conserva las versiones anteriores ya cargadas. Una rama creada o borrada en un terminal aparece tras el siguiente refresco. Con el movimiento reducido activado en el sistema, cada movimiento se convierte en un fundido breve.

### Encontrar Estás aquí

En una rama antigua, **Estás aquí** puede quedar muy abajo en un historial largo. Mientras su fila no está a la vista, un pequeño control al pie del grafo la señala con una flecha, hacia arriba o hacia abajo, y el nombre de la rama. Al pulsarlo, la lista se desplaza hasta la fila y su franja brilla un momento. Una vez allí, el mismo control ofrece **Lo más reciente**, que vuelve arriba.

Cuando **Estás aquí** está en historial aún no leído, al pulsar el control se lee historial anterior hasta que aparece la fila. Una marca fina en el borde derecho del grafo muestra dónde está la fila en toda la lista. Con el movimiento reducido activado en el sistema, la lista salta en lugar de deslizarse.

### Cargar historial anterior

![El final de un historial largo: las últimas versiones cargadas, el control que apunta hacia arriba a Estás aquí, y el botón Cargar historial anterior debajo](../../assets/es/screenshot-load-older.png)

La pestaña lee primero las últimas 200 versiones. Al final del grafo, **Cargar historial anterior** lee las 200 siguientes, hasta las últimas 10.000. Solo se dibujan las filas visibles, así que los historiales largos se desplazan con fluidez. El ancho del grafo sigue a las ramas de las filas visibles.

## Abrir el detalle de una versión

![El detalle de una unión abierto a la derecha del grafo de Historial: Publicada y Unión con su id corto, Copiar y Ver en GitHub, su título, Quién y cuándo con un aviso de que el correo del autor difiere del del clon, Dónde está con las ramas que la contienen, Qué cambió con un archivo, y Viene de con las dos versiones que une](../../assets/es/screenshot-version-detail.png)

Un clic en una versión de **Historial** abre su detalle, y su fila queda resaltada. Un clic en otra fila muestra esa versión. El clic derecho sigue abriendo el menú de la versión, la etiqueta de una rama sigue abriendo el menú de la rama, y un clic en **Cambios sin guardar** abre el formulario de guardar, no el detalle. Como el grafo, el detalle solo lee: nunca cambia el clon, nunca hace fetch y nunca descarga archivos que faltan.

El detalle muestra, de arriba abajo:

- Una parte superior que sigue a la vista mientras el detalle se desplaza. Su primera línea tiene el estado de la versión (**Estás aquí**, **Sin publicar**, **En el proveedor** o **Publicada**, más **Unión** en una unión), su identificador corto con **Copiar**, **Ver en** el proveedor cuando la versión está publicada, y **⋯**, que abre el menú de la versión. Su segunda línea tiene el título de la versión en negrita.
- El resto del mensaje.
- **Quién y cuándo**: el nombre, el correo y la fecha exacta del autor, y quién la guardó cuando lo hizo otra persona, como hace el editor web de un proveedor. Una versión hecha con la identidad del propio clon muestra una marca con la cuenta. Una versión de otra persona dice **Otra persona del proyecto**. Una versión con mi nombre pero otro correo muestra un aviso que nombra los dos correos, con **Abrir Configuración git**. Gitbox nunca ofrece reescribirla. La firma solo aparece cuando la versión lleva una, y Gitbox no la verifica.
- **Dónde está**: **Solo en este ordenador**, **Solo en el proveedor** o **En este ordenador y en el proveedor**; a qué distancia está de **Estás aquí**; y las ramas y etiquetas que la contienen.
- **Qué cambió**: cada archivo con su tipo de cambio y sus líneas añadidas y eliminadas, los archivos binarios marcados, con los totales y una barra por archivo. Cuando la versión está publicada, un clic en un archivo abre la página del proveedor en ese archivo. Una unión lista lo que trajo a la rama en la que se unió. En un clon parcial al que le falta el contenido de los archivos, este bloque dice que los archivos no están disponibles aquí, y el resto del detalle se sigue mostrando.
- **Viene de**: la versión o las versiones de las que viene. Un clic abre cualquiera de ellas en el mismo sitio. Una unión nombra las dos líneas que une.
- **Cambiar a** una rama cuya etiqueta está en la versión, con las mismas comprobaciones que el menú. Cuando ninguna rama apunta a la versión, el detalle dice que cambiar a una versión suelta se queda en la terminal.

Un clic en una fila da el teclado al historial. **↑** y **↓**, en la cabecera del detalle o con el teclado, pasan a la versión cargada más reciente o anterior. Sin ninguna versión abierta, abren **Estás aquí**. **Esc** o **×** cierran el detalle, y el grafo vuelve a ocupar todo su tamaño. Con **Términos git** activado, cada bloque muestra su término de Git: `commit`, `author`, `committer`, `branch --contains`, `diff --stat` y `parent`.

Con el detalle abierto, abrir otro clon lo mantiene abierto. Ese clon muestra la versión que abrí en él la última vez, o su versión más reciente la primera vez. Gitbox recuerda esa versión para cada clon hasta que se cierra, así que al volver a un clon muestra dónde lo dejé. Después de cerrar el detalle, el siguiente clon se abre sin él.

### Colocar el detalle junto al grafo, debajo o a lo ancho de la ventana

El detalle se abre a la derecha del grafo o debajo. Un selector en la cabecera del detalle lo mueve de un sitio a otro al instante, y **Preferencias → Apariencia → Detalle de versión** ofrece la misma elección como **A la derecha**, **Debajo** y **Ancho completo**. Los dos van a la par, y Gitbox conserva la elección tras reiniciar. En **Dividida**, el lado derecho forma tres columnas: la lista, el historial y el detalle.

En **Dividida**, el selector ofrece un tercer sitio, **Debajo de la lista y del historial**: la lista y el historial comparten la parte de arriba de la ventana, y el detalle ocupa todo su ancho bajo ambos, debajo de un divisor horizontal. Una ventana alta, como un monitor en vertical, le deja mucho espacio. En **Página** y **En línea** no hay tercer sitio, y un **Ancho completo** guardado muestra el detalle debajo del grafo.

Todos los divisores se mueven. Junto al grafo, arrastro el divisor entre el historial y el detalle: el historial conserva al menos 300 px y el detalle al menos 300 px, y el detalle puede ocupar el resto. Debajo del grafo, arrastro el divisor entre el grafo y el detalle: el grafo conserva al menos 120 px y el detalle 200 px. Gitbox mantiene los tamaños cuando la ventana cambia de tamaño y tras reiniciar. Bajo la lista y el historial, arrastro el divisor horizontal: la lista y el historial conservan al menos 300 px y el detalle 200 px. Un doble clic devuelve un divisor a su valor predeterminado, 380 px al lado, 232 px debajo y 320 px a lo ancho de la ventana. Con el teclado, enfoco un divisor con **Tab** y lo muevo con las flechas.

Cuando la ventana es demasiado estrecha para el detalle junto al historial, el detalle se abre debajo, mientras el selector sigue mostrando el lado derecho. Al ensanchar la ventana, vuelve a la derecha. Cuando la ventana es demasiado baja para la lista y el historial sobre el detalle a lo ancho, el detalle se abre debajo del grafo de la misma forma, y vuelve al crecer la ventana.

## Cambiar a otra rama

![El menú de una rama del servidor en la pestaña Historial: Acciones de origin/feature/rate-limit, con Cambiar a esta rama, que crea una rama local que la sigue](../../assets/es/screenshot-switch-branch.png)

Para trabajar en otra rama:

1. Abre la pestaña **Historial** del clon.
2. Haz clic en la etiqueta de la rama, o clic derecho. Con el teclado, enfoca la etiqueta y pulsa la tecla de menú o Mayús+F10.
3. Elige **Cambiar a esta rama**.

Gitbox lleva el clon a esa rama con `git switch`. **Estás aquí** se desliza a su nueva fila. La barra de estado dice cuántos archivos cambiaron en la carpeta, y ofrece **Volver** para regresar a la rama anterior.

En una rama del servidor, como `origin/feature`, el cambio crea una rama local `feature` que la sigue. Haz clic derecho en una versión para abrir el menú de esa versión.

El menú pregunta antes al clon qué acciones aplican. Una acción que no puede ejecutarse muestra un candado y una frase que dice por qué, como **Guarda antes tus 3 cambios.** El cambio queda bloqueado:

- mientras el clon tiene cambios sin guardar, un conflicto, o un merge o rebase en curso. El cambio nunca hace fetch ni pide una contraseña.
- cuando ya existe una rama local con el mismo nombre que sigue a otra cosa.
- en una rama que tiene abierta otra carpeta del mismo clon (un worktree enlazado). La frase nombra esa carpeta.
- en los clones parciales y en los clones con archivos de Git LFS, porque cambiar de rama podría descargar archivos. Cámbialos en un terminal.
- en una sola versión: **Cambiar a esta versión** queda bloqueada, y ese cambio pertenece a un terminal.

Un cambio rechazado deja su motivo en la barra de estado hasta que lo descarto. En la pestaña de un host, el cambio se ejecuta en ese host. Un host de solo lectura lo muestra bloqueado.

## Guardar una versión

![La pestaña Cambios con Se guarda como e Identidad de la cuenta, Archivos que guardar con un archivo cambiado elegido y uno nuevo sin elegir, la descripción de la versión, las comprobaciones y el botón Guardar versión](../../assets/es/screenshot-save-version.png)

Guardar una versión (commit) conserva una instantánea de los archivos que elijo, con el nombre de la cuenta. Para guardar una:

1. Abre la pestaña **Cambios** del clon, o elige **Guardar versión…** en la línea del siguiente paso de **Historial**.
2. En **Archivos que guardar**, elige los archivos. Los archivos cambiados empiezan elegidos y los nuevos sin elegir.
3. Describe la versión en **Describe esta versión**.
4. Elige **Guardar versión**, o pulsa Cmd+Enter en macOS y Ctrl+Enter en el resto.

**Se guarda como** muestra el nombre y el correo de la cuenta. Gitbox escribe cada versión como la cuenta, diga lo que diga la configuración propia del clon. Solo lo rechaza cuando no puede confirmar esa identidad, por una sobrescritura o un `.git/config` ilegible. Una credencial que no se ha comprobado hace poco sigue guardando, porque no cambia a quién nombra la versión.

El mensaje llega a Git sin cambios y los hooks se ejecutan. Gitbox nunca guarda parte de un archivo, nunca reescribe una versión guardada (amend) y nunca se salta un hook.

El formulario enumera cada comprobación que hace. Cuando una falla, muestra un candado y una frase, nunca un error en rojo. Lo rechaza en una sola versión en lugar de una rama, con conflictos, durante un merge o un rebase, con un archivo preparado a medias, con una clave de firma que necesita una contraseña o un toque, o cuando el clon cambió desde que lo abrí. Esos casos pertenecen a un terminal o a un editor.

## Publicar una versión

![La pestaña Cambios de un clon con una versión por delante: Publicar en origin/main, Versiones que publicar y la nota de que publicar solo añade versiones](../../assets/es/screenshot-publish.png)

Publicar (push) envía mis versiones guardadas al servidor. Elige **Publicar** en la pestaña **Cambios** o en la línea del siguiente paso. Al pasar el puntero por encima, dibuja la nube adonde van las versiones.

Gitbox hace fetch antes y solo publica cuando mi clon ya tiene todas las versiones del servidor. Así, publicar solo añade versiones y nunca sobrescribe ninguna. Ejecuta un `git push` sencillo de la rama actual.

Una rama sin copia en el servidor pregunta antes. **Crear y publicar** la crea en el servidor y la sigue desde entonces.

Cuando los dos lados tienen versiones nuevas, **Publicar** muestra un candado y **Abrir terminal**, porque combinarlas es un merge o un rebase. La [imagen del formulario de guardado](#guardar-una-versión) muestra ese caso.

Un hook que lo rechaza, un fallo de firma, una rama protegida, un push que el servidor rechaza o una cuenta sin permiso de escritura tienen cada uno su explicación. Cada uno pasa el siguiente paso a la terminal o a la pantalla de credenciales. Los [scopes del token](credentials.md#scopes-del-token-por-capacidad) indican lo que necesita cada proveedor. Un host remoto de solo lectura atenúa **Guardar versión** y **Publicar** y dice por qué.

### Traer actualizaciones

![La pestaña Cambios de un clon con 3 versiones por detrás: Pull con Versiones nuevas en el servidor: 3, y las tres versiones entrantes debajo](../../assets/es/screenshot-bring-in.png)

Cuando el servidor tiene versiones nuevas y mi clon no tiene nada que publicar, **Pull** ocupa el lugar de **Publicar**. Ejecuta el pull de la fila, que solo hace avanzar la rama (avance rápido), y lleva la misma tarjeta de ayuda. Las versiones entrantes aparecen debajo. El clon sigue abierto durante el pull y muestra el resultado cuando termina.

## Worktrees enlazados

![Los clones de una cuenta en Todos los repos, con un worktree enlazado en su propia fila bajo acme-corp/web-portal, que muestra su carpeta, su rama y sin cambios locales](../../assets/es/screenshot-worktree.png)

Un worktree enlazado es otra carpeta del mismo clon, con su propia rama abierta. Gitbox muestra cada uno en su propia fila bajo su clon, en **Todos los repos** y en la vista de la cuenta, ordenados por nombre de carpeta.

La fila muestra el nombre de la carpeta con su ruta debajo, desde `~/` dentro de mi carpeta personal, y la rama o **HEAD desacoplado**. Una etiqueta **bloqueado** indica que `git worktree lock` lo protege. **cambios locales** muestra los recuentos de cambiados, nuevos y en conflicto, y **sin cambios locales** indica una carpeta limpia. **cambios sin comprobar** significa que Gitbox se quedó sin tiempo al leerlo; la próxima comprobación lo completa.

La fila tiene los tres botones de lanzamiento del clon y un menú ⋯ con **Mostrar en Finder** (o en el Explorador, o en el gestor de archivos), **Copiar ruta** y **Abrir con**. Abren o copian la carpeta del worktree como la cuenta del clon. Un worktree cuya carpeta ya no existe muestra **falta la carpeta** y solo su ruta. Git guarda su registro hasta que se poda en un terminal. Por encima de 32 worktrees, una línea indica **y N worktrees enlazados más**.

Los agentes de programación como Claude Code, Codex, Cursor o Gemini CLI crean un worktree temporal para cada sesión. Gitbox los reconoce por la carpeta que los contiene (`.claude/worktrees`, `.codex/worktrees`, `.cursor/worktrees`, `.gemini/worktrees`, `conductor/workspaces`, `.superset/worktrees`, `.claude-squad/worktrees` o `.vibe-kanban-workspaces`) y los oculta. Solo se muestran mientras tengo su clon abierto, después de mis propios worktrees, en marrón claro y con una pequeña pastilla **IA** cuya ayuda flotante nombra al agente. Al abrir otro clon se vuelven a ocultar. Mis propios worktrees se muestran siempre.

Gitbox solo enumera los worktrees. Crearlos, quitarlos y podarlos sigue siendo cosa de Git. Una carpeta de worktree encontrada en una carpeta de clones nunca se une a una cuenta como clon.

## Insignias de pull requests

Con **PR / revisiones** activado, las filas muestran un icono de documento con las pull requests abiertas de las que la cuenta es autora, y un icono de ojo con las que esperan su revisión. Al pasar el ratón por una insignia se ve cuántas hay. Un clic abre un pequeño panel bajo la insignia que las lista, con cada título y su marca de borrador. Un clic en una la abre en el proveedor, y la última línea del panel abre todas las pull requests en el proveedor. **Esc**, un clic en otro sitio o la propia insignia lo cierran. "La lista puede estar incompleta." significa que el proveedor devolvió una lista parcial.

## Añadir otra cuenta

Para tener una cuenta de trabajo junto a una personal, añade cada una como su propia cuenta. Elige **Añadir cuenta** en **Más**, en la barra lateral. El formulario pide:

- **Clave de cuenta**: un nombre corto con solo letras, números y guiones, como `github-alexdev`. También es el nombre de la carpeta de la cuenta en disco.
- **Proveedor**: GitHub, GitLab, Gitea, Forgejo o Bitbucket.
- **URL**: la dirección del servidor, como `https://github.com`.
- **Usuario de Git**: el nombre de inicio de sesión en el proveedor, para Git y para la API del proveedor. Para Bitbucket, el campo se llama **Workspace de Bitbucket** y recibe el workspace cuyos proyectos enumera Gitbox.
- **Identidad de autor de los commits de Git**: el **Nombre** y el **Email** que se usan solo como autor de las versiones guardadas con esta cuenta, nunca para iniciar sesión.
- **Tipo de credencial**: **GCM**, **SSH** o **Token**. [Qué tipo usar](credentials.md#qué-tipo-usar) ayuda a elegir.

**Añadir cuenta** crea la cuenta y abre **Configuración de la credencial**:

- **GCM**: **Autenticar con GCM** abre el navegador para iniciar sesión.
- **Token**: abre el enlace, crea un token con los **Permisos requeridos** que se indican, pégalo y elige **Guardar token**.
- **SSH**: **Generar clave SSH** crea un par de claves. Elige **Copiar al portapapeles**, añade la clave pública en los ajustes del proveedor mediante el enlace que se muestra y después elige **Verificar conexión**.

Cuando la credencial funciona, elige **Hecho**. La entrada de la cuenta en la barra lateral y su tarjeta muestran **La credencial funciona** junto a una marca verde.

## Añadir proyectos de una cuenta

![El diálogo Buscar proyectos con distintivos de propietario, el campo Filtrar proyectos..., la casilla Seleccionar todo, una lista de proyectos donde los ya añadidos aparecen atenuados y el botón Añadir y Pull](../../assets/es/screenshot-find.png)

Para descargar más proyectos, selecciona la cuenta en la barra lateral y elige **Buscar** en su tarjeta, o **Buscar proyectos** en el menú ⋯ de la cuenta. Gitbox pide al proveedor todos los proyectos que la cuenta puede ver y los enumera de la A a la Z.

- Los distintivos de propietario, uno por usuario u organización con su recuento, muestran u ocultan los proyectos de ese propietario. Su casilla selecciona todos los proyectos mostrados de ese propietario.
- **Filtrar proyectos...** acota la lista a medida que escribo.
- **Ocultar forks** y **Ocultar archivados** sacan esos proyectos de la lista. Solo aparecen cuando la lista contiene alguno, empiezan desactivados cada vez y nunca se guardan. Activar uno también quita de la selección los proyectos que oculta.
- **Seleccionar todo** selecciona todos los proyectos mostrados, después del filtro y de los dos interruptores.
- Los proyectos ya añadidos muestran **añadido** y no se pueden volver a seleccionar. Los proyectos archivados y los forks llevan una etiqueta.

Elige **Añadir y Pull**. Gitbox guarda la selección y descarga cada proyecto en la carpeta de la cuenta. Con dos o más raíces de clonado, primero pregunta adónde van: elige una y elige **Clonar aquí**. Buscar proyectos solo los añade; nunca quita ninguno.

En una cuenta SSH sin token de API, **Buscar** abre en su lugar un diálogo **Token de descubrimiento**, porque una clave SSH no llega a la API del proveedor. Pega allí un token y elige **Guardar y descubrir**. **Buscar** sigue desactivado mientras la cuenta no tiene una credencial que funcione.

Cuando el proveedor no conoce el usuario o el workspace de la cuenta, el diálogo lo dice y no ofrece **Abrir ajustes de credenciales**, porque la credencial funcionó. Comprueba el usuario, o el workspace de Bitbucket, en **Editar cuenta…**.

## Clones encontrados en disco

Gitbox revisa las raíces de clonado al arrancar, cuando la ventana recibe el foco, después de **Fetch de todo** y cuando cambian las raíces. Un clon que reconoce se une a su cuenta donde está. Un clon movido conserva su entrada, uno borrado muestra **No clonado** y uno bajo una raíz que falta muestra **Raíz no disponible**. Gitbox nunca mueve un clon.

Gitbox reconoce un clon cuando una cuenta de su servidor puntúa por encima de todas las demás y por encima de una simple coincidencia de servidor. Los puntos salen de cuatro señales:

- el propietario de la URL es igual al usuario (+3);
- el clon está en la carpeta de la cuenta (+5);
- la URL HTTPS contiene el usuario (+10);
- `credential.<url>.username` lo nombra (+10).

Un clon adoptado recibe aislamiento de credenciales, la identidad de la cuenta y una URL remota que coincide.

![El diálogo Clones sin ubicar: un aviso de carpetas omitidas con Mostrar carpetas y después tres clones con sus motivos (sin remoto, ninguna cuenta en este servidor, coinciden varias cuentas), un selector Cuenta con Adoptar, Añadir cuenta, botones de carpeta y de terminal, e Ignorar](../../assets/es/screenshot-found-on-disk.png)

El resto espera en **Clones sin ubicar**, que se abre desde **Encontrados en disco**, cada uno con un motivo:

- **solo coincide el servidor** o **coinciden varias cuentas**: elige la cuenta.
- **ninguna cuenta en este servidor**: elige **Añadir cuenta** y después **Adoptar**.
- **sin remoto**: ejecuta `git remote add origin <url>` en un terminal.
- **ya gestionado en otra ruta**: ignora la copia extra.
- **un worktree de git de otro clon**: adopta en su lugar el clon principal.
- **Este clon cambió durante el escaneo.**: elige **Volver a escanear**.

**Adoptar** coloca el clon en la cuenta elegida. **Ignorar** lo oculta, y **Mostrar ignorados** muestra los clones ocultos con **Dejar de ignorar**. Cada fila tiene botones de carpeta y de terminal para mirar antes el clon.

La lista también agrupa las carpetas que el escaneo omitió. Gitbox mira ocho niveles dentro de las raíces, y dentro de los contenedores tan hondo como su propio ajuste. **Escanear N niveles** mira un nivel más. **Mostrar carpetas** las muestra. Las carpetas ilegibles necesitan que se revisen sus permisos.

Si Gitbox no puede reparar la configuración de un clon adoptado, **Requiere atención** explica por qué. Corrige la causa y elige **Reintentar reparación**.

## Acciones del clon

Una fila clonada tiene tres botones de lanzamiento: el harness de IA predeterminado ([gestor de herramientas de IA](customizing.md#el-gestor-de-herramientas-de-ia)), el primer editor y el perfil de terminal predeterminado. El botón de IA y las entradas de **Abrir con** incluyen las [apps de escritorio de IA](customizing.md#apps-de-escritorio-de-ia): una que no puede recibir una carpeta se abre o pasa al frente, y un aviso dice que la carpeta no se ha pasado. Su menú ⋯ contiene:

1. **Abrir**: **Ir al repo**, **Mostrar en Finder** (**Mostrar en el Explorador** en Windows, **Mostrar en el gestor de archivos** en Linux) y **Copiar ruta**, que pone la ruta completa del clon en el portapapeles y lo confirma en la barra de estado. En un host remoto copia la ruta en ese host. Una fila que aún no está clonada no tiene **Copiar ruta**.
2. **Abrir con**: todos los harnesses y editores, el perfil de terminal predeterminado y los preferidos. La herramienta del botón de la fila lleva la etiqueta **predeterminado**. En una fila que aún no está clonada, estas entradas indican que primero hay que clonar.
3. **Mantenimiento**: **Limpiar ramas**, **Marcar como contenedor multi-repo** o **Desmarcar como contenedor multi-repo**, **Elegir workspace…** y **Volver a buscar clones anidados** ([Personalizar Gitbox](customizing.md#workspaces-de-vs-code-y-contenedores-multi-repo)). Un clon fuera de la carpeta de su cuenta muestra también **Mover a la carpeta de la cuenta…** ([Ordenar clones en la carpeta de la cuenta](#ordenar-clones-en-la-carpeta-de-la-cuenta)).
4. **Dejar de mostrar este proyecto** y **Eliminar carpeta del clon…**.

![El menú ⋯ de un clon con las secciones Abrir, Abrir con y Mantenimiento, Dejar de mostrar este proyecto y Eliminar carpeta del clon…](../../assets/es/screenshot-menu.png)

**Limpiar ramas** enumera las ramas viejas como **Upstream eliminado**, **Fusionadas** y **Squashed**. Borra solo las fusionadas, después de comprobar de nuevo cada una. Las ramas abiertas en otro worktree, en un rebase o un bisect, o que son la predeterminada, se quedan. Revisa los demás grupos con **Abrir en una terminal**.

## Acciones de la cuenta

El menú ⋯ de la cuenta, en su tarjeta y en su cabecera de **Todos los repos**, actúa sobre la carpeta de la cuenta: **Ir a la cuenta**, **Mostrar en Finder** (o en el Explorador, o en el gestor de archivos), **Abrir con**, **Buscar proyectos**, **Crear repo**, **Editar cuenta…**, **Revisar cuenta…**, **Cambiar credencial…** y **Eliminar cuenta**. La carpeta existe en cuanto hay un clon dentro.

### Crear repositorios

**Crear** o **Crear repo** pide:

- el **Propietario**;
- un **Nombre**, con letras, dígitos, `.`, `_` y `-`, donde los espacios se convierten en guiones;
- una **Descripción**;
- **Privado**, activado por defecto;
- **Clonar después de crear**, activado por defecto, que convierte el botón en **Crear y clonar**.

Con varias raíces, **Raíz de clonado** elige adónde va el clon.

### Editar una cuenta

**Editar cuenta…** abre la página de la cuenta en el área de contenido, en **Ajustes**. La cabecera de la página tiene **Volver**, que regresa a los clones de la cuenta, la clave de la cuenta y la sesión a la que pertenece: **Este ordenador** o el host remoto, cuya cabecera toma el tinte del host. El índice de la izquierda cambia entre **Ajustes** y **Revisión** ([Revisar cuenta](#revisar-cuenta)).

**Ajustes** cambia la **Clave de cuenta**, el proveedor, la URL, el usuario, el nombre, el correo, la rama predeterminada y **Fetches a la vez**. **Guardar** y **Cancelar** regresan a los clones de la cuenta.

- **Carpeta de la cuenta** muestra dónde van los clones nuevos de la cuenta. La carpeta lleva la clave de la cuenta, salvo que la configuración nombre otra carpeta. Mientras escribo una clave nueva, la fila muestra adónde va la carpeta.
- Una clave nueva renombra la carpeta de la cuenta en cada raíz de clones donde existe, y mueve las credenciales. Antes de cambiar nada, un aviso breve enumera lo que Gitbox actualiza y lo que no puede: editores, terminales o agentes abiertos en esa carpeta, y rutas que escribí en otros sitios, como espacios de trabajo del editor o scripts. **Renombrar** sigue adelante; **Cancelar** no cambia nada. Si falla un paso, **Reintentar** lo termina.
- El cambio de nombre rechaza una clave nueva cuya carpeta ya existe o pertenece a otra cuenta, y una carpeta en otro volumen. Primero libero el nombre o muevo la carpeta.
- **Predeterminado (2)** evita que un servidor lento retrase a los demás. Las cuentas de un mismo servidor comparten sus huecos y gana el valor más bajo, con 8 fetches como máximo en total.
- **Carpetas de los harnesses de IA** da a un harness su propia carpeta para esta cuenta ([Personalizar Gitbox](customizing.md#carpetas-de-harness-por-cuenta)). Una carpeta que falta o no es válida señala la tarjeta de cuenta.

**Cambiar credencial…** comprueba y guarda una credencial nueva antes de actualizar los clones y quitar la anterior. **Eliminar la credencial {type} actual** borra el secreto. Consulta [Credenciales](credentials.md).

### Revisar cuenta

**Revisar cuenta…**, en el menú ⋯ de la cuenta, abre la página de la cuenta en **Revisión**. **Revisión** es una sola lista: primero lo que me necesita, cada cosa con la acción que la arregla, después lo que funciona con un ✓, y después lo que solo informa. **Volver a comprobar** vuelve a verificar la credencial y a leer las carpetas.

- La credencial y su tipo, con **Arreglar credencial** o **Reintentar** cuando falla, y si la API del proveedor responde para que **Buscar** y **Crear** funcionen.
- El nombre y el correo de la cuenta, con **Ajustes** cuando falta alguno, y la carpeta de la cuenta en cada raíz de clones.
- Los clones que me necesitan, con **Mostrar**, que regresa a los clones de la cuenta.
- Los clones en la carpeta de la cuenta, los que están fuera y se pueden mover dentro y los que no se pueden mover ahora, con **Ordenar…** ([Ordenar clones en la carpeta de la cuenta](#ordenar-clones-en-la-carpeta-de-la-cuenta)), que dice por qué, los contenedores y sus clones anidados que se quedan donde están, y los clones que no están en disco.
- Nada cambia hasta que elijo una acción. Un clon que dejo fuera de la carpeta a propósito solo aparece aquí y en su propio menú.

### Ordenar clones en la carpeta de la cuenta

Un clon que adopté desde otro sitio conserva su ruta en la configuración, fuera de la carpeta de la cuenta. **Ordenar…** en [Revisar cuenta](#revisar-cuenta) lo mueve a su sitio estándar: `<raíz>/<carpeta de la cuenta>/<propietario>/<repo>`, dentro de la raíz del propio clon. **Mover a la carpeta de la cuenta…** en el menú ⋯ del clon abre **Revisión** con el panel solo para ese clon.

- **Ordenar…** abre un panel bajo su fila de **Revisión**, no una ventana. El panel enumera cada clon con su ruta actual → su destino, marcado por defecto. **Mover** mueve los marcados. El panel enumera después los clones que se movieron y, bajo **No movidos**, el resto, cada uno con su motivo. Un clon que no se movió sigue fuera, así que **Ordenar…** lo ofrece otra vez.
- Un clon que no se puede mover muestra por qué y no se puede marcar: ya hay algo en el destino, el destino está en otro volumen, o Gitbox no puede examinar el clon. Un clon que una operación de Git de Gitbox está usando cuando hago clic en **Mover** pasa a **No movidos**.
- Gitbox detiene primero su propio trabajo de Git en el clon; después mueve la carpeta, reconecta sus worktrees enlazados y guarda la configuración sin la ruta antigua. Borra las carpetas que el movimiento deja vacías y conserva las que todavía contienen algo.
- Los editores, terminales o agentes abiertos en el clon conservan la ruta antigua, así que los cierro antes. Las rutas que escribí en otros sitios, como espacios de trabajo del editor o scripts, no cambian.
- Los contenedores y los clones anidados en ellos no se mueven, ni tampoco un clon cuya raíz está desconectada.

### Mover un repositorio a otra cuenta

Gitbox no transfiere proyectos; usa la transferencia del proveedor. Para copiar uno a otro proveedor, ejecuta `git clone --bare <source-url>`. Después ejecuta `git push --all <destination-url>` y `git push --tags <destination-url>` hacia un destino vacío. Después añádelo con **Buscar**.

## Quitar proyectos y cuentas

**Dejar de mostrar este proyecto** quita la entrada y conserva la carpeta. **Mostrar ignorados** en **Clones sin ubicar** la recupera.

**Eliminar carpeta del clon…** borra la carpeta y la entrada después de **Sí, eliminar para siempre**. Cuando la rama del servidor ya no existe, el clon puede ser la única copia que queda. Sus versiones sin publicar y sus cambios locales se pierden entonces para siempre. Un clon que contiene otro proyecto o worktrees enlazados necesita un tratamiento aparte. Antes de quitar nada, Gitbox detiene su propio trabajo de Git en ese clon, como una lectura de Historial. Quita los archivos de trabajo antes que `.git`. Si la carpeta no se puede quitar, la entrada se queda y **Eliminar carpeta del clon…** puede intentarlo otra vez, también sobre la carpeta vacía que deja un borrado detenido mientras Gitbox sigue abierto.

**Eliminar cuenta** pide el nombre de la cuenta. Después quita la cuenta, su token y su clave SSH con su entrada `Host`. Las carpetas de los clones se quedan salvo que se seleccione **Eliminar también del disco las carpetas de los clones gestionados**. Si una carpeta no se puede quitar, la cuenta se queda para reintentarlo.

El icono de la papelera activa el modo borrar. Cada fila recibe una ✕ que pregunta antes de quitar, y la barra de estado ofrece **Salir**. En la pestaña de un host, todo esto actúa sobre el host.

## Qué significan los mensajes

| Mensaje | Qué hacer |
| --- | --- |
| No se puede conectar con el servidor, La operación de Git agotó el tiempo de espera, El servidor tardó demasiado en responder | Comprueba la conexión y haz clic en **Reintentar**. |
| Debes iniciar sesión | Haz clic en **Arreglar credencial**. |
| Al token le faltan permisos | Haz clic en **Abrir página de tokens** y crea un token con los permisos indicados. |
| Acceso denegado, El servidor no encontró el recurso, No se encuentra el repositorio en línea | Comprueba que el elemento existe y que la cuenta tiene acceso. |
| Servidor ocupado, inténtalo más tarde, El servidor ha devuelto un error | Espera y después **Reintentar**. |
| Cambios en el clon | **Abrir en el editor**: Gitbox solo actualiza clones limpios. |
| Las ramas necesitan una fusión, Hay conflictos pendientes, No hay rama de seguimiento | **Abrir terminal** y arréglalo con una herramienta de Git. |
| El repositorio está ocupado | Otro proceso de Git lo tiene bloqueado. Espera y después **Reintentar**. |
| Se canceló la operación de Git | Iníciala de nuevo. |
| Repositorio Git no disponible | Comprueba que la carpeta configurada contiene el clon. |
| No se encuentra la copia en línea | Comprueba el acceso. **Volver a añadir el repositorio en línea…** crea un repositorio en línea vacío, y el historial del clon se publica aparte con una herramienta de Git. **Dejar de mostrar este proyecto** conserva la carpeta. |
| Unidad desconectada | Vuelve a conectar la unidad o monta la carpeta. |
| Gitbox ha pausado este clon por seguridad | La configuración propia del clon fija `core.hooksPath` fuera del clon, `core.fsmonitor` a un programa, o una regla `url.*.insteadOf` que envía el origin a otro sitio. Abre **Cómo arreglarlo**, ejecuta el primer comando para encontrar el ajuste, quítalo si nadie lo añadió a propósito y vuelve a hacer fetch. La configuración global y de sistema de Git nunca pausa un clon. |
| Algo ha fallado | **Mostrar detalles** cuando esté disponible. |

## Editar gitbox.json a mano

Gitbox vuelve a cargar `gitbox.json` cuando su ventana recupera el foco. Cuando una edición externa y un guardado de Gitbox tocan el mismo ajuste, Gitbox conserva la edición externa y ofrece **Reintentar**. Consulta la [Referencia de configuración](config-reference.md).
