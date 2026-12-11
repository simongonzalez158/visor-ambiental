# Proyecto Visor Ambiental - Provincia de Salta

El **Visor Ambiental** es una aplicación web para visualizar, registrar y moderar información ambiental de la provincia de Salta. Integra datos geográficos públicos con registros aportados por instituciones y usuarios habilitados.

Esta versión constituye una reimplementación moderna del proyecto original (Desafío 14 / Programa ImpaCT.AR — CONICET, INECOA y Secretaría de Ambiente de Salta).

- **Aplicación desplegada:** `https://visor-ambiental.onrender.com/`
- **Cuentas de prueba habilitadas:**
  - **Administrador (`ADM`):** `admin@demo.com` / `Demo1234!`
  - **Usuario estándar (`USI`):** `usuario@demo.com` / `Demo1234!`

## Funcionalidades principales

- Mapa público basado en **MapLibre GL JS**, con:
  - Capa administrativa de la provincia de Salta.
  - Capa IGN Argenmap.
  - Cinco ecorregiones de Salta.
  - Catorce subcategorías oficiales del catálogo IDERA, agrupadas en cuatro categorías.
- Registro e inicio de sesión con **Supabase Auth**, incluyendo recuperación y restablecimiento de contraseñas gestionados mediante SUpabase Auth.
- Perfiles de usuario con roles `USI` (usuario) y `ADM` (administrador).
- Estados de cuenta `PENDIENTE`, `HABILITADO`, `BLOQUEADO` y `RECHAZADO`.
- Alta, edición, consulta y eliminación de puntos ambientales.
- Avistamientos asociados a cada punto, con fecha, descripción y cantidad de taxones.
- Ciclo de vida de puntos:
  - `PENDIENTE`
  - `APROBADO`
  - `RECHAZADO`
  - `DENUNCIADO`
- Detección automática de la ecorregión y validación territorial mediante consultas espaciales de PostGIS al crear o editar un punto.
- Moderación administrativa de usuarios y puntos.
- Denuncias de puntos aprobados y trazabilidad mediante historial de cambios de estado.

## Arquitectura y tecnologías

- **Backend:** Go con `net/http`.
- **Vistas:** Templ.
- **Interactividad:** HTMX.
- **Estilos:** Tailwind CSS.
- **Mapas:** MapLibre GL JS.
- **Base de datos:** PostgreSQL + PostGIS alojado en Supabase.
- **Autenticación:** Supabase Auth.
- **Despliegue local:** Docker y Docker Compose.
- **Automatización:** Make.

El servidor expone rutas HTTP y APIs GeoJSON. Las operaciones geográficas se realizan en PostgreSQL/PostGIS; Templ renderiza las vistas del servidor y HTMX aporta actualizaciones parciales sin utilizar un framework frontend completo.

## Requisitos

- Docker y Docker Compose.
- Make.
- Go 1.26 o posterior.
- Proyecto PostgreSQL/Supabase con la extensión PostGIS habilitada.
- Credenciales válidas de Supabase Auth.

Para desarrollo sin Docker también se requiere una distribución local de Go compatible y las herramientas habituales del entorno.

## Configuración

La aplicación es *stateless* y se conecta a una instancia externa de PostgreSQL + PostGIS y Supabase Auth mediante variables de entorno.

1. Copiá el archivo de ejemplo:

   ```bash
   cp .env.example .env
   ```

2. Completá .env con las credenciales del proyecto:

   ```bash
    DATABASE_URL=postgresql://usuario:contraseña@host:5432/base
    SUPABASE_URL=https://tu-proyecto.supabase.co
    SUPABASE_PUBLISHABLE_KEY=tu-clave-publicable
    SESSION_SECRET=una-cadena-aleatoria-de-al-menos-32-bytes
    PORT=8080
    ```

`SUPABASE_ANON_KEY` y `SUPABASE_SERVICE_ROLE_KEY` se incluyen en `.env.example` como variables de integración futura. La aplicación actual utiliza `SUPABASE_PUBLISHABLE_KEY` para Supabase Auth. El archivo .env está ignorado por Git y Docker para no exponer credenciales reales.

## Inicialización de la base de datos (solo para entornos nuevos)

**Nota:** Si conectás la aplicación a una base de datos ya existente y poblada (como el entorno de demostración en Supabase), omití este paso y pasá directamente a la ejecución.

Si no, para levantar una instancia limpia desde cero:

1. Creá un proyecto en Supabase (o una base PostgreSQL compatible) y habilitá la extensión postgis.

2. Ejecutá db/schema.sql desde el SQL Editor de Supabase o mediante psql para crear las tablas, los tipos enumerados, índices espaciales y las relaciones correctas.

3. Con DATABASE_URL configurado en .env, cargá los polígonos provinciales (data/salta.json), las ecorregiones (data/ecoregions-min.json) y las 14 subcategorías oficiales IDERA mediante:

```bash
make seed
```

## Ejecución local con Docker Compose

Construir y levantar toda la aplicación:

```
make up
```

La aplicación estará disponible en `http://localhost:8080`.

Otros comandos:

```
make logs      # Sigue los logs del contenedor web
make restart   # Recrea el servicio y aplica cambios de .env
make test      # Ejecuta todos los tests de Go
make seed      # Inicializa datos geográficos y el catálogo
make down      # Detiene y elimina los contenedores
make help      # Lista los comandos disponibles
```

Los mismos objetivos pueden ejecutarse directamente mediante Docker Compose:

```
docker compose up --build -d
docker compose logs -f web
docker compose down
```

## Verificación

Comprobar el estado del servicio y la base de datos:

```
curl http://localhost:8080/health
```

La ruta `/health` confirma si el servidor pudo establecer la conexión con PostgreSQL.

## Alcance actual y Trabajo futuro

El alcance implementado incluye el mapa público, autenticación y recuperación de contraseñas vía Supabase Auth, perfiles y roles, alta y moderación de puntos, avistamientos, denuncias y trazabilidad espacial y administrativa.

La **importación/exportación masiva desde Excel/CSV** y el **servicio de notificaciones por correo (`Mailer`)** quedaron diseñados a nivel de esquema y arquitectura como evolución futura:

- El esquema incluye `cargas_masivas` y la referencia `carga_masiva_id` en puntos para soportar cargas masivas y su asociación con cada registro.
- El flujo futuro deberá validar archivos, filas y geometrías, registrar resultados parciales y vincular correctamente los puntos creados.
- El `Mailer` deberá implementarse como servicio independiente para enviar notificaciones automáticas ante eventos del sistema (como aprobación o rechazo de cuentas y puntos, y registro de denuncias).

Estas capacidades no forman parte de esta entrega.