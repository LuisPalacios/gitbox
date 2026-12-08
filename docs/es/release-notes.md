# Notas de la próxima versión

- Un clon cuyos archivos Git no pudo escribir en este ordenador muestra **Error** con **Los archivos no están en este ordenador**, en lugar de listar cada archivo como un cambio local. En Windows ocurre cuando el proyecto contiene nombres que el sistema no admite, como una carpeta que acaba en un espacio o un archivo con `|` o `:` en el nombre. El aviso del clon fallido dice lo mismo, y Pull all lo omite.
