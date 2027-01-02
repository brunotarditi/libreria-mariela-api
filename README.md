# 📚 Librería Mariela API

![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)
![Gin Framework](https://img.shields.io/badge/Gin-v1.10.0-008ECF?style=flat-square&logo=gin&logoColor=white)
![GORM](https://img.shields.io/badge/GORM-v1.25.12-7952B3?style=flat-square)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?style=flat-square&logo=postgresql&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-Ready-2496ED?style=flat-square&logo=docker&logoColor=white)

**Librería Mariela API** es el backend RESTful diseñado para gestionar de manera integral las operaciones comerciales y de inventario de una librería y papelería comercial/escolar.

El sistema administra catálogo de productos, control de stock automatizado, registro transaccional de compras y ventas con una estimación de costos basada en compras históricas, listas de precios, presupuestos en PDF, importación/exportación masiva mediante hojas de cálculo Excel, registro de auditoría de peticiones y autenticación OAuth 2.0 delegada con Peak Auth.

---

## 📑 Tabla de Contenidos

- [Características Principales](#-características-principales)
- [Stack Tecnológico](#-stack-tecnológico)
- [Arquitectura del Proyecto](#-arquitectura-del-proyecto)
- [Requisitos Previos](#-requisitos-previos)
- [Variables de Entorno](#-variables-de-entorno)
- [Instalación y Puesta en Marcha](#-instalación-y-puesta-en-marcha)
  - [Opción 1: Desarrollo Local (Go + PostgreSQL)](#opción-1-desarrollo-local-go--postgresql)
  - [Opción 2: Despliegue con Docker Compose](#opción-2-despliegue-con-docker-compose)
- [Referencia de la API (Endpoints)](#-referencia-de-la-api-endpoints)
  - [Autenticación](#autenticación)
  - [Salud del Sistema](#salud-del-sistema)
  - [Dashboard](#dashboard)
  - [Notificaciones](#notificaciones)
  - [Búsqueda Global](#búsqueda-global)
  - [Productos](#productos)
  - [Categorías y Marcas](#categorías-y-marcas)
  - [Clientes y Proveedores](#clientes-y-proveedores)
  - [Compras](#compras)
  - [Listas de reposición](#listas-de-reposición)
  - [Ventas](#ventas)
  - [Stock y Movimientos](#stock-y-movimientos)
  - [Listas de Precios](#listas-de-precios)
  - [Configuración del negocio](#configuración-del-negocio)
  - [Presupuestos (Budgets)](#presupuestos-budgets)
- [Lógica de Negocio Destacada](#-lógica-de-negocio-destacada)
- [Licencia](#-licencia)

---

## ✨ Características Principales

- **Gestión de Catálogo**: Categorías, marcas y productos con código interno, SKU y márgenes de ganancia asignados.
- **Control Transaccional de Stock**:
  - Las compras incrementan el stock e insertan movimientos de entrada (`IN`).
  - Las ventas validan existencias, descuentan el stock e insertan movimientos de salida (`OUT`).
  - Posibilidad de anulación de compras y ventas con reversión automática y consistente de existencias.
- **Costos y listas de precios**:
  - Estimación del costo unitario a partir de las compras históricas del producto.
  - Registro versionado de precios por producto; las ventas usan el precio activo y vigente de la lista.
- **Procesamiento de Archivos Excel (.xlsx)**:
  - Exportación dinámica del catálogo completo de productos con formato estilizado.
  - Importación y actualización masiva de productos desde archivos Excel vía `multipart/form-data`.
- **Generación de Presupuestos en PDF**:
  - Creación de presupuestos comerciales formateados con encabezado, logotipo institucional y tablas utilizando `maroto/v2`.
- **Auditoría Transaccional Automática**:
  - Middleware que registra asíncronamente (vía Goroutines) cada petición procesada: ruta, método HTTP, IP, marca temporal y usuario.
- **Autenticación OAuth 2.0**:
  - Endpoint de intercambio de código de autorización (`code exchange`) contra el servidor de identidad Peak Auth.

---

## 🛠️ Stack Tecnológico

| Componente | Tecnología |
| :--- | :--- |
| **Lenguaje** | [Go (Golang)](https://go.dev/) 1.27+ |
| **Framework Web** | [Gin Gonic](https://gin-gonic.com/) |
| **ORM** | [GORM](https://gorm.io/) |
| **Base de Datos** | [PostgreSQL](https://www.postgresql.org/) 16 |
| **Manipulación Excel** | [Excelize v2](https://github.com/qax-os/excelize) |
| **Generación de PDF** | [Maroto v2](https://github.com/johnfercher/maroto) |
| **Contenerización** | [Docker](https://www.docker.com/) & [Docker Compose](https://docs.docker.com/compose/) |

---

## 📂 Arquitectura del Proyecto

El proyecto sigue un patrón por capas desacoplado con soporte de genéricos en Go para operaciones CRUD comunes:

```text
libreria-mariela-api/
├── app/                  # Contenedor de la aplicación y dependencias globales
├── assets/               # Plantillas, recursos estáticos y logos (PDF/Excel)
│   ├── public/           # Archivos multimedia públicos (logos)
│   └── templates/        # Plantillas de Excel generadas o exportadas
├── common/               # Operaciones y controladores genéricos CRUD (Operations & Handlers)
├── constants/            # Constantes del dominio (tipos de movimientos de stock, etc.)
├── controllers/          # Manejadores HTTP que reciben las peticiones y orquestan servicios
├── db/                   # Inicialización, conexión de base de datos y AutoMigrate de GORM
├── middlewares/          # Middlewares de Gin (CORS, registro de auditoría en BD)
├── models/               # Entidades de la base de datos mapeadas con GORM
├── repositories/         # Capa de acceso a datos y consultas específicas
├── requests/             # DTOs de entrada con reglas de binding y validaciones
├── responses/            # DTOs de salida y estructuras serializables para el cliente
├── services/             # Lógica de negocio (transacciones, cálculo de stock/costos, PDF, Excel)
├── utils/                # Utilidades de cálculo matemático/financiero y renderizado
├── Dockerfile            # Construcción multi-etapa optimizada para producción
├── docker-compose.yml    # Orquestación de API, PostgreSQL 16 y pgAdmin
├── main.go               # Punto de entrada de la aplicación y configuración de middlewares
└── routes.go             # Declaración y mapeo de rutas públicas y privadas
```

---

## 📋 Requisitos Previos

- **Go**: 1.27 o superior instalado en el sistema.
- **PostgreSQL**: 13 o superior (o Docker para ejecutarlo en un contenedor).
- **Docker y Docker Compose** (opcional, para ejecución contenerizada).

---

## ⚙️ Variables de Entorno

Copia el archivo de ejemplo `.env.example` a `.env` en la raíz del proyecto:

```bash
cp .env.example .env
```

Configura las siguientes variables según tu entorno:

En producción `DB_SSLMODE` es obligatorio y no puede ser `disable`. Se recomienda `verify-full` para validar tanto el certificado como el hostname; `require` cifra la conexión, pero no valida la identidad del servidor.

| Variable | Descripción | Ejemplo / Valor por Defecto |
| :--- | :--- | :--- |
| `ENV` | Entorno de ejecución (`development` / `production`) | `development` |
| `DB_HOST` | Host de la base de datos PostgreSQL | `localhost` (o `db` en Docker) |
| `DB_PORT` | Puerto de PostgreSQL | `5432` |
| `DB_USER` | Usuario de la base de datos | `postgres` |
| `DB_PASSWORD` | Contraseña del usuario de la base de datos | `secret` |
| `DB_NAME` | Nombre de la base de datos | `libreria_mariela` |
| `DB_SSLMODE` | Modo TLS de PostgreSQL (`require`, `verify-ca` o `verify-full` en producción) | `disable` solo fuera de producción |
| `ALLOWED_ORIGINS` | Orígenes permitidos para CORS (separados por coma) | `http://localhost:4200,http://localhost:3000` |
| `PEAK_AUTH_URL` | URL base del servidor de autenticación Peak Auth | `http://localhost:9009` |
| `PEAK_AUTH_CLIENT_ID` | Identificador de cliente registrado en Peak Auth | `libreria-mariela` |
| `PEAK_AUTH_CLIENT_SECRET` | Secreto de cliente OAuth registrado en Peak Auth | `tu_client_secret` |
| `AZURE_OPENAI_ENDPOINT` | URL base del recurso Azure OpenAI o URI completa de Chat Completions | Vacío (asistente IA deshabilitado) |
| `AZURE_OPENAI_API_KEY` | Clave de Azure OpenAI | Vacío (asistente IA deshabilitado) |
| `AZURE_OPENAI_DEPLOYMENT` | Deployment de Chat Completions | `gpt-4.1-mini` |
| `AZURE_OPENAI_API_VERSION` | Versión de API de Azure OpenAI | `2025-01-01-preview` |
| `AI_DAILY_LIMIT` | Máximo de análisis IA por día (UTC) | `30` |

---

## 🚀 Instalación y Puesta en Marcha

### Opción 1: Desarrollo Local (Go + PostgreSQL)

1. **Clonar el repositorio:**
   ```bash
   git clone https://github.com/brunotarditi/libreria-mariela-api.git
   cd libreria-mariela-api
   ```

2. **Instalar dependencias de Go:**
   ```bash
   go mod download
   ```

3. **Configurar el archivo `.env`:**
   Asegúrate de que PostgreSQL esté corriendo y la base de datos exista.

4. **Iniciar el servidor:**
   ```bash
   go run main.go routes.go
   ```
   *La API correrá en `http://localhost:8080` y GORM ejecutará automáticamente las migraciones (`AutoMigrate`) de las tablas necesarias.*

---

### Opción 2: Despliegue con Docker Compose

Docker Compose permite construir y ejecutar el contenedor de la API fácilmente sin lidiar con comandos largos:

1. **Asegurar el archivo `.env` configurado.**

2. **Construir y levantar el contenedor de la API:**
   ```bash
   docker compose up --build -d
   ```

3. **Servicio disponible:**
   - **API REST**: `http://localhost:8080`

4. **Detener el servicio:**
   ```bash
   docker compose down
   ```

---

## 📡 Referencia de la API (Endpoints)

El prefijo global de la API es `/api/v1`.

### Autenticación

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `POST` | `/api/v1/auth/exchange` | Canjea un código de autorización OAuth 2.0 por un token de acceso en Peak Auth. |

**Body de ejemplo:**
```json
{
  "code": "codigo_de_autorizacion_oauth"
}
```

---

### Salud del Sistema

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/healthy` | Comprueba la disponibilidad de la API y el estado del servicio. |

---

### Dashboard

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/dashboard` | Retorna contadores generales (total de productos, clientes, proveedores) y registros recientes de auditoría. |

---

### Notificaciones

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/notifications` | Lista notificaciones del usuario/sistema (`?unread=true`, `?limit=20`). Incluye `unread_count`. |
| `PATCH` | `/api/v1/notifications/:id/read` | Marca una notificación específica como leída; el estado de las notificaciones globales es individual por usuario. |
| `PATCH` | `/api/v1/notifications/read-all` | Marca como leídas las notificaciones visibles para el usuario autenticado. |
| `DELETE` | `/api/v1/notifications/:id` | Elimina una notificación personal o descarta una global solo para el usuario autenticado. |
| `DELETE` | `/api/v1/notifications` | Elimina todas las notificaciones personales del usuario autenticado. |

---

### Búsqueda Global

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/search?q={query}` | Búsqueda unificada multientidad para la Command Palette / barra superior (`products`, `brands`, `categories`, `suppliers`, `customers`). |

**Ejemplo de respuesta (`GET /api/v1/search?q=cuaderno`):**
```json
{
  "products": [{ "id": 1, "title": "Cuaderno Rivadavia", "subtitle": "Código: C-102 | SKU: 7791234", "route": "/products/detail/1" }],
  "brands": [{ "id": 4, "title": "Bic", "subtitle": "Marca de librería", "route": "/brands/detail/4" }],
  "categories": [{ "id": 2, "title": "Escolares", "subtitle": "Categoría", "route": "/categories/detail/2" }],
  "suppliers": [{ "id": 3, "title": "Lito Distribuidora", "subtitle": "Contacto: 112345678", "route": "/suppliers/detail/3" }],
  "customers": [{ "id": 8, "title": "Juan Pérez", "subtitle": "Contacto: 119876543", "route": "/customers/detail/8" }]
}
```

---

### Productos

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/products` | Lista todos los productos incluyendo sus categorías y marcas asociadas. |
| `GET` | `/api/v1/products/:id` | Obtiene un producto por su ID. |
| `POST` | `/api/v1/products` | Crea un nuevo producto. |
| `PUT` | `/api/v1/products/:id` | Actualiza un producto existente. |
| `DELETE` | `/api/v1/products/:id` | Elimina lógicamente un producto (soft-delete). |
| `POST` | `/api/v1/products/bulk-delete` | Eliminación en lote por IDs (`{"ids": [1, 2, 5]}`). |
| `GET` | `/api/v1/products/export` | Descarga el catálogo de productos en formato Excel (`.xlsx`). |
| `POST` | `/api/v1/products/import` | Importa productos masivamente desde un archivo Excel (`multipart/form-data`, campo `file`). |
| `POST` | `/api/v1/products/ai-parse` | Analiza un CSV, Excel, imagen o PDF y propone productos/precios; requiere `ADMIN` u `OWNER`. |
| `POST` | `/api/v1/products/ai-commit` | Confirma productos y precios propuestos en una transacción; requiere `ADMIN` u `OWNER`. |

**Body de creación de producto:**
```json
{
  "code": "CUAD-A4-01",
  "sku": "7791234567890",
  "name": "Cuaderno Universitario Rayado 100 Hojas",
  "profit_margin": 35.0,
  "description": "Tapa dura encuadernada",
  "category_id": 1,
  "brand_id": 2
}
```

---

### Categorías y Marcas

#### Categorías (`/api/v1/categories`)
- `GET /` - Listar todas las categorías.
- `GET /:id` - Obtener categoría por ID.
- `GET /export` - Exportar catálogo de categorías a Excel (`.xlsx`).
- `POST /` - Crear una categoría (`{"name": "Escritura"}`).
- `POST /list` - Crear múltiples categorías en lote (`[{"name": "Escritura"}, {"name": "Papelería"}]`).
- `PUT /:id` - Actualizar categoría.
- `DELETE /:id` - Eliminar categoría.
- `POST /bulk-delete` - Eliminación en lote (`{"ids": [1, 2, 5]}`).

#### Marcas (`/api/v1/brands`)
- `GET /` - Listar todas las marcas.
- `GET /:id` - Obtener marca por ID.
- `GET /export` - Exportar catálogo de marcas a Excel (`.xlsx`).
- `POST /` - Crear una marca (`{"name": "Rivadavia"}`).
- `POST /list` - Crear múltiples marcas en lote (`[{"name": "Bic"}, {"name": "Faber-Castell"}]`).
- `PUT /:id` - Actualizar marca.
- `DELETE /:id` - Eliminar marca.
- `POST /bulk-delete` - Eliminación en lote (`{"ids": [1, 2, 5]}`).

---

### Clientes y Proveedores

#### Clientes (`/api/v1/customers`)
- `GET /` - Listar clientes.
- `GET /:id` - Obtener cliente por ID.
- `GET /export` - Exportar catálogo de clientes a Excel (`.xlsx`).
- `POST /` - Registrar cliente:
  ```json
  {
    "name": "Colegio San Martín",
    "contact_info": "compras@colegiosanmartin.edu.ar - Tel: 011-4567-8900"
  }
  ```
- `PUT /:id` - Actualizar datos del cliente.
- `DELETE /:id` - Eliminar cliente.
- `POST /bulk-delete` - Eliminación en lote (`{"ids": [1, 2, 5]}`).

#### Proveedores (`/api/v1/suppliers`)
- `GET /` - Listar proveedores.
- `GET /:id` - Obtener proveedor por ID.
- `GET /export` - Exportar catálogo de proveedores a Excel (`.xlsx`).
- `POST /` - Registrar proveedor:
  ```json
  {
    "name": "Distribuidora Papelera Central",
    "contact_info": "ventas@papeleracentral.com - Tel: 011-4433-2211"
  }
  ```
- `PUT /:id` - Actualizar datos del proveedor.
- `DELETE /:id` - Eliminar proveedor.
- `POST /bulk-delete` - Eliminación en lote (`{"ids": [1, 2, 5]}`).

---

### Compras

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/purchases` | Lista el historial completo de compras realizadas. |
| `GET` | `/api/v1/purchases/:id` | Obtiene el detalle de una compra específica. |
| `POST` | `/api/v1/purchases` | Registra una compra. Aumenta automáticamente el stock del producto e ingresa un movimiento de tipo `IN`. |
| `DELETE` | `/api/v1/purchases/:id` | Anula una compra. Revierte el stock (movimiento `OUT` de devolución de compra). |

**Body de registro de compra:**
```json
{
  "product_id": 1,
  "supplier_id": 2,
  "cost": 1500.50,
  "quantity": 50
}
```

---

### Listas de reposición

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/restock-lists?status=` | Lista pedidos; `status` opcionalmente acepta `open` o `completed`. |
| `GET` | `/api/v1/restock-lists/low-stock` | Devuelve productos con stock igual o menor a 5. |
| `GET` | `/api/v1/restock-lists/:id` | Obtiene una lista con proveedor, ítems y productos. |
| `POST` | `/api/v1/restock-lists` | Crea una lista con productos del catálogo o nombres personalizados. |
| `PUT` | `/api/v1/restock-lists/:id` | Actualiza la cabecera y reemplaza los ítems de la lista. |
| `PATCH` | `/api/v1/restock-lists/:id/items/:item_id/toggle` | Actualiza el estado comprado y opcionalmente cantidad/costo real. |
| `POST` | `/api/v1/restock-lists/:id/convert-to-purchase` | Convierte ítems marcados válidos en una compra, suma stock y completa la lista. |
| `DELETE` | `/api/v1/restock-lists/:id` | Elimina la lista y sus ítems. |

**Body de ejemplo para crear una lista:**
```json
{
  "title": "Pedido de librería",
  "supplier_id": 2,
  "items": [
    { "product_id": 1, "quantity": 5, "estimated_cost": 1200.0 },
    { "custom_name": "Bolsas de regalo", "quantity": 10, "estimated_cost": 150.0 }
  ]
}
```

Para convertir una lista sin proveedor asociado, enviar `supplier_id` en la solicitud. `payment_method` toma `"cash"` por defecto. Los ítems personalizados se omiten de la compra y su cantidad se informa en `skipped_custom_items_count`.

---

### Ventas

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/sells` | Lista el historial de ventas realizadas. |
| `GET` | `/api/v1/sells/:id` | Obtiene el detalle de una venta por ID. |
| `POST` | `/api/v1/sells` | Registra una venta, calcula el costo promedio, descuenta stock y registra un movimiento `OUT`. |
| `DELETE` | `/api/v1/sells/:id` | Anula una venta. Revierte el stock (movimiento `IN` de devolución de venta). |

**Body de registro de venta:**
```json
{
  "product_id": 1,
  "customer_id": 1,
  "quantity": 5
}
```
*Nota: El precio unitario de la venta (`price`) y el costo promedio (`average_cost`) son determinados automáticamente por la API durante la transacción.*

---

### Stock y Movimientos

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/stocks` | Lista todos los movimientos de stock registrados (entradas, salidas y motivos). |
| `GET` | `/api/v1/stocks/:id` | Obtiene el detalle de un movimiento de stock por ID. |

---

### Listas de Precios

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/prices` | Lista los registros de precios. |
| `GET` | `/api/v1/prices/:id` | Obtiene un precio por ID. |
| `POST` | `/api/v1/prices` | Publica una nueva versión de precio para un producto, vigente desde su creación. |

**Body:**
```json
{
  "product_id": 1,
  "price": 2800.00
}
```

Cada publicación conserva el historial. Para ventas y presupuestos se toma el registro activo más reciente cuya fecha `effective_at` ya comenzó. Para cambiar un precio, se publica una nueva versión.

---

### Presupuestos (Budgets)

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/budgets` | Lista todos los presupuestos emitidos (`id`, `client_name`, `description`, `total`, `created_at`). |
| `GET` | `/api/v1/budgets/:id` | Retorna el detalle completo del presupuesto con sus ítems. |
| `POST` | `/api/v1/budgets` | Crea un presupuesto calculando subtotales y total automáticamente. |
| `DELETE` | `/api/v1/budgets/:id` | Elimina un presupuesto registrado. |
| `GET` | `/api/v1/budgets/:id/pdf` | Genera y descarga el documento PDF (`presupuesto_{id}.pdf`) con datos reales usando Maroto. |
| `GET` | `/api/v1/budgets/:id/export` | Alias alternativo para descargar el PDF del presupuesto. |

**Body para crear un presupuesto (`POST /api/v1/budgets`):**
```json
{
  "client_name": "Juan Pérez",
  "description": "Lista de útiles escolares 1er grado",
  "items": [
    { "product_name": "Lapicera Bic", "quantity": 2, "unit_price": 800.0 },
    { "product_name": "Cuaderno Gloria", "quantity": 3, "unit_price": 4500.0 }
  ]
}
```

---

### Configuración del negocio

| Método | Endpoint | Descripción |
| :--- | :--- | :--- |
| `GET` | `/api/v1/settings` | Obtiene la configuración del negocio; inicializa los valores por defecto si aún no existe. |
| `PUT` | `/api/v1/settings` | Actualiza la configuración. Requiere rol `ADMIN` u `OWNER`. |

El umbral de stock configura las alertas automáticas; los días de validez y los datos comerciales se usan en los PDFs de presupuestos.

---

## 💡 Lógica de Negocio Destacada

1. **Precio de venta**:
   Al registrar una compra, la API calcula un precio sugerido con el costo unitario de esa compra y el `profit_margin` del producto: `costo × (1 + margen / 100)`. El usuario puede confirmar su publicación como nueva versión de la lista; la API exige un precio activo y vigente de esa lista al registrar una venta.
2. **Costo asociado a la venta**:
   La API guarda un costo promedio estimado a partir del stock actual y las compras históricas. El cálculo actual recorre compras antiguas hasta cubrir la cantidad en stock, pero no asigna las ventas a lotes de compra; por eso no debe considerarse una implementación contable correcta de PPP ni FIFO.
3. **Consistencia Transaccional (ACID)**:
   Todas las operaciones de compra y venta utilizan transacciones de base de datos (`tx.Begin()`, `tx.Commit()`, `tx.Rollback()`). Si la actualización de stock o el movimiento fallan, toda la operación se descarta de inmediato para prevenir inconsistencias en el inventario.
4. **Auditoría No Bloqueante**:
   Gracias al modelo de concurrencia de Go, el middleware de auditoría delega la inserción de registros en la tabla `audit_logs` a Goroutines (`go db.Create(&audit)`), permitiendo responder a las solicitudes HTTP con mínima latencia.

---

## 📄 Licencia

Este proyecto es de uso privado para el negocio familiar **Librería Mariela**. Todos los derechos reservados.
