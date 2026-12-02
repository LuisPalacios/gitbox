# Primeros pasos

> Para usuarios nuevos: cómo pasar del primer arranque de Gitbox al primer clon y cómo leer después la ventana principal.

El primer arranque abre una configuración guiada de tres pasos: elegir una carpeta de proyectos, conectar una cuenta y obtener un primer proyecto. Esta página la recorre y después explica cómo añadir más cuentas, elegir un tipo de credencial y traer más proyectos.

Instala Gitbox primero, como explica el [README](../../readme.md#install). El inicio de sesión con el navegador necesita Git Credential Manager (GCM); un token o una clave SSH funcionan sin él.

## Paso 1: elegir la carpeta de proyectos

![La pantalla Bienvenido a gitbox en el paso 1 de 3, que pide la carpeta de proyectos, con un campo de carpeta, un botón Examinar, una vista previa de la estructura de carpetas y el botón Configuración guiada](../../assets/screenshot-onboarding.png)

La pantalla **Bienvenido a gitbox** pregunta dónde viven los proyectos. Escribe una carpeta o elige una con **Examinar**, como `~/00.git` o `C:\repos`. Esta carpeta es la primera raíz de clones: Gitbox guarda dentro de ella cada proyecto que descarga.

Debajo del campo, una vista previa muestra la ruta completa, la estructura `carpeta de la cuenta / organización / proyecto` y cuántos proyectos existentes ha encontrado allí. Los clones existentes nunca se mueven. La carpeta debe admitir escritura.

Elige **Configuración guiada** para conectar una cuenta y obtener un primer proyecto, u **Omitir y abrir gitbox** para ir directamente a la ventana principal. Las dos opciones guardan la carpeta. Más adelante se pueden añadir más raíces de clones en [Preferencias](customizing.md).

## Paso 2: conectar una cuenta

El segundo paso pregunta dónde están guardados los proyectos y a quién pertenece la cuenta:

1. Elige un recuadro: **GitHub**, **GitLab**, **Bitbucket**, o el recuadro de **Forgejo** y **Gitea**. En este último, elige cuál de los dos y escribe la **Dirección del servidor**.
2. Escribe el usuario en ese servicio y después el nombre y el **Email**. Para Bitbucket, el campo pide en su lugar el workspace: el `<workspace>` de `bitbucket.org/<workspace>/<repo>`, que puede no coincidir con el usuario de Bitbucket. Gitbox rellena los dos a partir de la identidad global de Git cuando existe, y los muestra como autor de los commits hechos con esta cuenta.
3. Revisa el **Nombre de la carpeta de la cuenta** que propone Gitbox, como `github-alexdev`. Elige **Editar nombre de carpeta** para cambiarlo, con letras, números y guiones.

### Iniciar sesión con el navegador o con un token

**Iniciar sesión con el navegador** abre la página de inicio de sesión del proveedor a través de GCM. Inicia sesión allí; Gitbox espera y pasa al paso 3 en cuanto el inicio de sesión funciona.

Para usar un token de acceso personal en su lugar, elige **Usar un token** y después **Continuar con un token**. Gitbox muestra un enlace **Crear un token** que abre la página de tokens del proveedor y enumera los permisos que necesita el token. Créalo, pégalo en **Token** y elige **Conectar**.

Cuando falta GCM, el paso lo indica, muestra el comando de instalación para este sistema y ofrece **Volver a comprobar** después de instalarlo. **Usar un token** funciona sin GCM.

Cuando el inicio de sesión falla, Gitbox explica por qué y ofrece **Reintentar**, **Usar un token** o **Cambiar los datos** para volver al formulario.

En un host remoto la configuración pide un token, porque el inicio de sesión con el navegador no puede guardar contraseñas allí. Consulta [Modo remoto](remote-mode.md).

## Paso 3: elegir el primer proyecto

El último paso confirma el proveedor, el servidor y el usuario que se han conectado, y ofrece dos caminos:

- **Descargar un proyecto** enumera los repositorios que la cuenta puede ver en el proveedor.
- **Usar un proyecto existente** enumera los clones que ya están bajo la raíz de clones y pertenecen a esta cuenta. El paso empieza aquí cuando la raíz contiene clones así.

Elige un proyecto. Aparece un filtro cuando la lista es larga. **Carpeta del proyecto** muestra adónde va el proyecto o dónde está ya. Elige **Descargar** o **Usar** seguido del nombre del proyecto y espera a que el proyecto esté listo. **Hecho** abre la ventana principal.

Cuando la descarga falla, el paso nombra la causa y ofrece su arreglo: un inicio de sesión de Git fallido muestra **Debes iniciar sesión** y ofrece **Arreglar credencial**, que vuelve a la credencial.

**Omitir por ahora** en los pasos 2 y 3 sale de la configuración y abre la ventana principal. Salir después del paso 1 tiene el mismo efecto: el siguiente arranque abre la ventana principal. Mientras no existe ninguna cuenta, la vista **Requiere atención** ofrece **Añadir cuenta**.

En los arranques posteriores, Gitbox muestra de inmediato los clones de la última ejecución y marca con un indicador giratorio cada clon que todavía está comprobando.

## Añadir más cuentas

Elige **Añadir cuenta** en **Más**, en la barra lateral. El formulario pide:

- **Clave de cuenta**: un nombre corto con solo letras, números y guiones, como `github-alexdev`. También se convierte en el nombre de la carpeta de la cuenta en disco.
- **Proveedor**: GitHub, GitLab, Gitea, Forgejo o Bitbucket.
- **URL**: la dirección del servidor, como `https://github.com`.
- **Usuario de Git**: el nombre de inicio de sesión en el proveedor, que se usa para las operaciones de Git y de la API. Para Bitbucket, el campo se llama **Workspace de Bitbucket** y recibe el workspace cuyos repositorios lista Gitbox.
- **Identidad de autor de los commits de Git**: el **Nombre** y el **Email** que se usan solo como autor de los commits hechos con esta cuenta, nunca para autenticarse.
- **Tipo de credencial**: **GCM**, **SSH** o **Token**.

**Añadir cuenta** crea la cuenta y abre **Configuración de la credencial**:

- **GCM**: **Autenticar con GCM** abre el navegador para iniciar sesión.
- **Token**: abre el enlace, crea un token con los **Permisos requeridos** que se indican, pégalo y elige **Guardar token**.
- **SSH**: **Generar clave SSH** crea un par de claves. Elige **Copiar al portapapeles**, añade la clave pública en los ajustes del proveedor mediante el enlace que se muestra y después elige **Verificar conexión**.

Cuando la credencial funciona, elige **Hecho**. La entrada de la cuenta en la barra lateral y su tarjeta muestran **La credencial funciona** junto a una marca verde.

## Elegir un tipo de credencial

![Un diagrama de decisión: GCM para iniciar sesión en escritorio con GitHub o GitLab, un token para hosts remotos, Gitea, Forgejo y uso sin interfaz gráfica, y SSH para claves SSH más un token de API complementario](../diagrams/credential-choice.png)

Cada cuenta tiene un tipo de credencial:

- **GCM** inicia sesión a través del navegador y guarda el secreto en el almacén de credenciales del sistema operativo. Encaja con el uso en escritorio con GitHub y GitLab, donde el mismo inicio de sesión cubre también buscar y crear repositorios. Gitea, Forgejo y Bitbucket pueden rechazar una contraseña en su API: pega un token cuando GCM pida la contraseña o guarda un token de API complementario. GCM no está disponible en hosts remotos.
- **Token** guarda un token de acceso personal en `~/.config/gitbox/credentials/`. Funciona en todas las plataformas y con todos los proveedores, y en hosts remotos.
- **SSH** genera un par de claves para Git sobre SSH. Buscar y crear repositorios sigue necesitando un token de API complementario.

El tipo se puede cambiar más adelante; Gitbox verifica la nueva credencial y actualiza los clones. [Credenciales](credentials.md) explica los scopes de los tokens, dónde viven los secretos, cómo cambiar de tipo y cómo resolver problemas.

## Buscar proyectos y traerlos

![El diálogo Buscar proyectos con distintivos de propietario, el campo Filtrar proyectos..., la casilla Seleccionar todo, una lista de repositorios donde los ya añadidos aparecen atenuados y el botón Añadir y Pull](../../assets/screenshot-find.png)

Selecciona la cuenta en la barra lateral y elige **Buscar** en su tarjeta, o **Buscar proyectos** en el menú ⋯ de la cuenta. Gitbox pide al proveedor todos los repositorios que la cuenta puede ver y los enumera de la A a la Z:

- Los distintivos de propietario, uno por usuario u organización con su recuento, muestran u ocultan los repositorios de ese propietario. Su casilla selecciona todos los repositorios mostrados de ese propietario.
- **Filtrar proyectos...** acota la lista a medida que se escribe.
- **Ocultar forks** y **Ocultar archivados**, visibles cuando la lista contiene alguno, sacan esos repositorios de la lista. Ambos empiezan desactivados cada vez que se abre el diálogo y nunca se guardan. Activar uno también quita de la selección los repositorios que oculta.
- **Seleccionar todo** selecciona todos los repositorios mostrados y respeta el filtro y ambos interruptores.
- Los repositorios que ya están en la configuración muestran **añadido** y no se pueden volver a seleccionar. Los repositorios archivados y los forks llevan una etiqueta.

Elige **Añadir y Pull**. Gitbox guarda la selección y clona cada repositorio en la raíz de clones de la cuenta. Con dos o más raíces de clones, primero pregunta adónde van: elige una y elige **Clonar aquí**. Buscar proyectos solo añade repositorios; nunca quita ninguno.

En una cuenta SSH sin token de API, **Buscar** abre en su lugar un diálogo **Token de descubrimiento**, porque las credenciales SSH no pueden llegar a la API del proveedor. Pega allí un token y elige **Guardar y descubrir**. **Buscar** sigue desactivado mientras la cuenta no tiene una credencial que funcione.

Cuando el proveedor no conoce el usuario o el workspace de la cuenta, el diálogo lo dice y no ofrece **Abrir ajustes de credenciales**, porque la credencial funcionó. Comprueba el usuario, o el workspace de Bitbucket, en **Editar cuenta…**.

## Leer la ventana

![La ventana principal con llamadas numeradas sobre la barra del logo, las pestañas de sesión, la barra lateral, una tarjeta de cuenta, una fila de clon y la barra de estado](../../assets/annotated-window.png)

Los números coinciden con las llamadas de la imagen:

1. **Barra del logo.** El logo de GitBox pliega la barra lateral (⌘B en macOS, Ctrl+B en el resto). Junto al título aparece una píldora de actualización cuando sale una release. A la derecha están **Pull de todo**, **Fetch de todo**, **Modo borrar**, el botón del tema y **Preferencias**.
2. **Pestañas de sesión.** **Este ordenador** va primero, seguido de una pestaña por cada host remoto conectado.
3. **Barra lateral.** **Requiere atención** enumera solo lo que necesita una acción, **Todos los repos** enumera todos los clones, y a continuación va cada cuenta con su marca de salud. **Más** contiene **Añadir cuenta** y **Encontrados en disco**.
4. **Tarjeta de cuenta.** La salud de la cuenta en palabras, como **La credencial funciona** o **La credencial ha fallado**, con un botón para arreglarla cuando hace falta. **Buscar** descubre proyectos, **Crear** crea un repositorio en el proveedor y **Pull** actualiza los clones de esta cuenta.
5. **Fila del clon.** El estado, como **Al día**, **3 por detrás**, **2 cambios locales** o **No clonado**, y después el distintivo de la rama y los botones para abrir el clon en un harness de IA, un editor o una terminal. El menú ⋯ contiene el resto de acciones.
6. **Barra de estado.** La primera línea muestra el progreso, los avisos y los errores; la segunda muestra los recuentos de clones en directo.

**Pull de todo** hace fast-forward de cada clon que va por detrás y clona los que faltan. Se salta cualquier clon con cambios locales, conflictos o una operación en curso. Haz clic en una fila para ver sus cambios y su configuración de Git.

## Adónde ir después

- [Usar Gitbox](gui-guide.md): cada parte de la ventana, estados, mensajes y acciones de clon.
- [Personalizar Gitbox](customizing.md): preferencias, raíces de clones, editores, terminales, harnesses de IA y actualizaciones.
- [Credenciales](credentials.md): GCM, tokens y SSH en profundidad, con resolución de problemas.
- [Modo remoto](remote-mode.md): gestiona los clones de otra máquina por SSH.
