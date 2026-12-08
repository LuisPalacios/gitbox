# Notas de la próxima versión

- Un clon en **Error** ahora dice por qué donde miro: un mensaje rojo en la barra de estado nombra el clon y la causa, con **Ver** para abrirlo, y la causa aparece arriba en sus pestañas **Historial**, **Cambios** y **Configuración git**. **Historial** ya no dice **Todo al día** para él, y el texto emergente de **Error** nombra la causa.
- En Windows, un clon que falla porque el proyecto contiene nombres que Windows no admite, como una carpeta que acaba en un espacio o un archivo con `|` o `:` en el nombre, dice **Algunos nombres de este proyecto no son válidos en Windows** y cómo arreglarlos, en lugar de un fallo genérico de checkout.
