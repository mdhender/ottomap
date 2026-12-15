package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/mapdownloads"
	"app/handlers/mapimports"
	"app/handlers/maps"
	"app/handlers/registrations"
	"app/handlers/sessions"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
		route.Get("/register", registrations.Create).Name("register")
		route.Post("/register", registrations.Store)
	})

	route.Post("/logout", sessions.Destroy).Middleware(auth.Authenticate{}).Name("logout")

	route.Get("/", maps.Index).Name("maps.index")
	route.Post("/maps", maps.Store).Name("maps.store")
	route.Post("/map-imports", mapimports.Store).
		Limits(web.Limits{Uploads: 100 << 20}).
		Name("map-imports.store")
	route.Get("/maps/{map}", maps.Show).Name("maps.show")
	route.Get("/maps/{map}/download", mapdownloads.Show).Name("maps.download")
	route.Delete("/maps/{map}", maps.Destroy).Name("maps.destroy")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
