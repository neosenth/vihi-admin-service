# vihi-admin-service

Backend-for-frontend for the ViHi admin panel: catalog, content moderation, media, home banners, and admin identity.

## Responsibilities

- admin catalog management, including catalog uploads
- content review and moderation operations
- media library and asset management
- home banner configuration for the consumer app
- admin identity and app management
- proxies booking operations to `vihi-booking-service`

## Stack

- Go, HTTP handlers behind the ViHi gateway
- PostgreSQL with migrations
- Deployed as part of the ViHi platform composition (see `vihi-platform`)

## Local Run

1. Copy env and fill secrets: `cp env.example .env`
2. Run migrations: `make migrate-up`
3. Start service: `make run`