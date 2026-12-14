package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/maps"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", maps.Index).Name("maps.index")
	route.Post("/maps", maps.Store).Name("maps.store")
	route.Get("/maps/{map}", maps.Show).Name("maps.show")
	route.Delete("/maps/{map}", maps.Destroy).Name("maps.destroy")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
