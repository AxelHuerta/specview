# specview

Visor local, de solo lectura, para proyectos con Markdown y `openspec/`.
Un único binario de Go con la interfaz (incluidos Mermaid, marked, DOMPurify y highlight.js) embebida.

## Instalación global

Requiere Go (la versión mínima figura en `go.mod`).

1. Desde la carpeta de specview, compila e instala:

   ```sh
   CGO_ENABLED=0 go install -trimpath -ldflags="-s -w" ./cmd/specview
   ```

   El binario queda en `$(go env GOBIN)` o, si está vacío, en `$(go env GOPATH)/bin`.

2. Comprueba que la terminal lo encuentra:

   ```sh
   command -v specview
   ```

   Si no muestra nada, añade esa carpeta al `PATH` en `~/.zshrc` o `~/.bashrc` y abre otra terminal:

   ```sh
   export PATH="$PATH:$(go env GOPATH)/bin"   # o la carpeta de GOBIN
   ```

**Actualizar:** repite el paso 1 tras cambiar el código, también si solo cambia `web/`, porque la interfaz va dentro del binario. Después reinicia specview y recarga la página.

**Desinstalar:** `rm "$(command -v specview)"`.

**Sin instalar:** `make build` deja el binario en `./specview`. Se puede copiar a otro equipo con el mismo sistema operativo y arquitectura, sin necesidad de Go.

## Uso

```sh
cd /ruta/al/proyecto
specview                        # carpeta actual, http://localhost:3100
specview -dir /otro/proyecto    # otra carpeta
specview -port 3200             # otro puerto, para tener varios proyectos abiertos
```

Abre en el navegador la dirección que aparece en la terminal. Para detenerlo, pulsa `Ctrl+C`.

| Opción | Por defecto | Descripción |
|---|---|---|
| `-dir` | `.` | Directorio raíz del proyecto |
| `-port` | `3100` | Puerto HTTP, solo en `127.0.0.1` |

En la interfaz:

- **Kanban:** haz clic en una tarjeta para leer sus archivos; `Esc` cierra el panel.
- **Documentos:** elígelos en el árbol de la izquierda.
- **Diagramas Mermaid:** haz clic para ampliarlos; rueda o `+` / `-` para el zoom, arrastra para moverte, `0` ajusta y `Esc` cierra.
- **Color en el código:** indica el lenguaje en el bloque (por ejemplo, ` ```go `).

## Características

- **Kanban**: cambios de `openspec/changes/` por progreso de `tasks.md`; los de `archive/` van a *Archivado*.
- **Documentos**: árbol de `.md` sin `.git`, `node_modules`, `vendor`, `dist`, `build` ni `.next`.
- **Renderizado**: Catppuccin Mocha, Mermaid, tarjetas para bloques `gherkin` y `#### Scenario:`, y etiquetas ADDED / MODIFIED / REMOVED.
- **Lectura**: texto centrado; tablas, código y diagramas hasta el 90% del ancho; los diagramas se amplían con zoom y arrastre.
- **Recarga en vivo** con fsnotify y SSE.

Solo escucha en `127.0.0.1` y no sirve archivos fuera del directorio del proyecto.

## Desarrollo

`make test` ejecuta `go vet`, las pruebas de Go y las del parser de Gherkin (requiere Node).
La interfaz está en `web/static/`; las librerías de terceros y sus licencias, en `web/static/vendor/`.
En Linux, si el proyecto tiene muchos directorios, puede ser necesario subir `fs.inotify.max_user_watches`.
