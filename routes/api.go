package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/categories"
	"app/handlers/chunks"
	"app/handlers/compactions"
	"app/handlers/layers"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)
	route.Get("/maps/{map}/layers/{layer}/chunks", chunks.Index)
	route.Put("/maps/{map}/layers/{layer}/chunks", chunks.Update)

	route.Post("/maps/{map}/layers", layers.Store)
	route.Patch("/maps/{map}/layers/{layer}", layers.Update)
	route.Delete("/maps/{map}/layers/{layer}", layers.Destroy)

	route.Post("/maps/{map}/layers/{layer}/categories", categories.Store)
	route.Patch("/maps/{map}/layers/{layer}/categories/{code}", categories.Update)
	route.Delete("/maps/{map}/layers/{layer}/categories/{code}", categories.Destroy)

	route.Post("/maps/{map}/compact", compactions.Store)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
