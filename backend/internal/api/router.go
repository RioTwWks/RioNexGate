package api

import (
	"net/http"

	"rionexgate/internal/api/middleware"
	"rionexgate/internal/config"
	"rionexgate/internal/core"
	"rionexgate/internal/db"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func NewRouter(cfg *config.Config, database *db.DB, coreMgr core.Manager) http.Handler {
	h := NewHandler(database, coreMgr, cfg)
	r := chi.NewRouter()
	r.Use(middleware.AccessLogger)
	r.Use(chimiddleware.Recoverer)
	r.Use(middleware.APIVersioning)
	r.Use(middleware.MaxBytes(maxJSONBody))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   corsOrigins(cfg),
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-API-Key", "X-Device-Token", "X-Registration-Secret", "X-Invite-Token", "X-API-Version"},
		ExposedHeaders:   []string{"X-API-Version", "X-Config-Cached"},
		AllowCredentials: false,
	}))

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", h.Health)
		if cfg.DocsEnabled() {
			r.Get("/docs", h.SwaggerUI)
			r.Get("/openapi.yaml", h.OpenAPISpec)
		}
		r.Get("/subscription/{token}", h.GetSubscription)

		r.Route("/client", func(r chi.Router) {
			r.With(middleware.ClientRegisterAuth(cfg, database)).Post("/register", h.RegisterClient)
			r.Group(func(r chi.Router) {
				r.Use(middleware.DeviceTokenAuth(database))
				r.Use(middleware.ClientRequestLogger)
				r.Get("/config", h.GetClientConfig)
				r.Post("/stats", h.PostClientStats)
				r.Get("/commands", h.GetClientCommands)
			})
		})

		r.Group(func(r chi.Router) {
			r.Use(middleware.APIKeyAuthDynamic(cfg))
			r.Get("/protocols", h.ListProtocols)
			r.Post("/security/rotate-api-key", h.RotateAPIKey)
			r.Get("/users", h.ListUsers)
			r.Post("/users", h.CreateUser)
			r.Get("/users/{id}", h.GetUser)
			r.Put("/users/{id}", h.UpdateUser)
			r.Delete("/users/{id}", h.DeleteUser)
			r.Get("/users/{id}/link", h.GetUserLink)
			r.Get("/users/{id}/profiles", h.GetUserProfiles)
			r.Get("/users/{id}/qr", h.GetUserQR)
			r.Get("/users/{id}/devices", h.ListUserDevices)
			r.Delete("/users/{id}/devices/{deviceId}", h.RevokeUserDevice)
			r.Get("/users/{id}/invites", h.ListUserInvites)
			r.Post("/users/{id}/invites", h.CreateUserInvite)
			r.Delete("/users/{id}/invites/{inviteId}", h.RevokeUserInvite)
			r.Post("/users/{id}/subscription-link", h.MintUserSubscriptionLink)
			r.Put("/users/{id}/chain", h.UpdateUserChain)
			r.Get("/nodes", h.ListNodes)
			r.Post("/nodes", h.CreateNode)
			r.Get("/nodes/{id}", h.GetNode)
			r.Get("/nodes/{id}/health", h.CheckNodeHealth)
			r.Get("/nodes/{id}/awg-config", h.GetNodeAWGConfig)
			r.Put("/nodes/{id}", h.UpdateNode)
			r.Delete("/nodes/{id}", h.DeleteNode)
			r.Get("/stealth/settings", h.GetStealthSettings)
			r.Put("/stealth/settings", h.UpdateStealthSettings)
			r.Post("/stealth/test-dest", h.TestStealthDest)
			r.Get("/stats/total", h.GetTotalStats)
			r.Get("/stats/user/{id}", h.GetUserStats)
			r.Get("/stats/client", h.GetClientMetrics)
			r.Post("/core/reload", h.ReloadCore)
			r.Get("/core/type", h.GetCoreType)
			r.Put("/core/type", h.SetCoreType)
		})
	})

	return r
}

func corsOrigins(cfg *config.Config) []string {
	if cfg == nil || len(cfg.Server.CORSOrigins) == 0 {
		return []string{
			"http://localhost:8888",
			"http://127.0.0.1:8888",
			"http://localhost:5173",
			"http://127.0.0.1:5173",
		}
	}
	return cfg.Server.CORSOrigins
}
