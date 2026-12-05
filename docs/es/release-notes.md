# Notas de la próxima versión

- En Windows, gitbox funciona con raíces de clones, clones y archivos de workspace bajo una junction de directorio, la forma habitual de llevar una carpeta a otro disco sin cambiar su ruta. El descubrimiento, la adopción, el estado, el borrado y los workspaces fallaban allí con "the folder cannot be inspected" o "the system cannot find the path specified".
