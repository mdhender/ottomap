package bootstrap

import (
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			if raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); raw != "" {
				for _, p := range strings.Split(raw, ",") {
					if trimmed := strings.TrimSpace(p); trimmed != "" {
						m.Proxies = append(m.Proxies, trimmed)
					}
				}
			}

			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:          share,
				ErrorPage:      "Error",
				EncryptHistory: true,
			})

			for _, mw := range m.Web {
				switch mw.(type) {
				case middleware.EncryptCookies, middleware.StartSession:
					m.API.Append(mw)
				}
			}
			m.API.Append(auth.Session[models.User]{})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	svc := services.From(r)
	return inertia.Props{
		"name":      config.From(r).App.Name,
		"status":    r.Session().Get("status"),
		"hosted":    svc.Hosted,
		"accounts":  svc.Accounts,
		"cloudDisk": svc.DiskName(r),
		"auth": map[string]any{
			"user": models.CurrentUser(r),
		},
	}, nil
}
