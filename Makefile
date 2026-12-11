.DEFAULT_GOAL := help
.PHONY: help up down restart logs test seed build

# Muestra los comandos disponibles
help:
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*##/ {printf "  %-10s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

# Reconstruye la imagen y levanta toda la aplicación en segundo plano
up: ## Reconstruir y levantar
	docker compose up --build -d

# Apaga los contenedores y elimina los contenedores creados
down: ## Detener la aplicación
	docker compose down

# Recrea el contenedor para aplicar cambios en variables o configuración
restart: ## Recrear el servicio sin reconstruir
	docker compose up -d --force-recreate --no-build web

# Muestra los logs del servidor en tiempo real (Ctrl+C para salir)
logs: ## Ver logs del servidor
	docker compose logs -f web

# Corre todos los tests unitarios
test: ## Ejecutar tests
	go test ./...

# Ejecuta el seed del catálogo IDERA con el entorno local
seed: ## Cargar datos iniciales
	go run ./cmd/seed

# Construye únicamente la imagen de Docker
build: ## Construir la imagen
	docker compose build