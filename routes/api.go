package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/categories"
	"app/handlers/chunks"
	"app/handlers/climates"
	"app/handlers/cloudsyncs"
	"app/handlers/compactions"
	"app/handlers/edges"
	"app/handlers/elevations"
	"app/handlers/exportplans"
	"app/handlers/exports"
	"app/handlers/hillshades"
	"app/handlers/hydrologies"
	"app/handlers/layers"
	"app/handlers/paths"
	"app/handlers/points"
	"app/handlers/simulations"
	"app/handlers/symbols"
	"app/handlers/vertices"
	"app/handlers/views"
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

	route.Post("/maps/{map}/views", views.Store)
	route.Patch("/maps/{map}/views/{view}", views.Update)
	route.Delete("/maps/{map}/views/{view}", views.Destroy)

	route.Get("/maps/{map}/edges", edges.Index)
	route.Post("/maps/{map}/edges", edges.Store)
	route.Patch("/maps/{map}/edges/{edge}", edges.Update)
	route.Delete("/maps/{map}/edges/{edge}", edges.Destroy)

	route.Get("/maps/{map}/vertices", vertices.Index)
	route.Post("/maps/{map}/vertices", vertices.Store)
	route.Delete("/maps/{map}/vertices/{vertex}", vertices.Destroy)

	route.Get("/maps/{map}/points", points.Index)
	route.Post("/maps/{map}/points", points.Store)
	route.Patch("/maps/{map}/points/{point}", points.Update)
	route.Delete("/maps/{map}/points/{point}", points.Destroy)

	route.Get("/maps/{map}/paths", paths.Index)
	route.Post("/maps/{map}/paths", paths.Store)
	route.Patch("/maps/{map}/paths/{path}", paths.Update)
	route.Delete("/maps/{map}/paths/{path}", paths.Destroy)

	route.Get("/maps/{map}/symbols", symbols.Index)
	route.Post("/maps/{map}/symbols", symbols.Store)
	route.Delete("/maps/{map}/symbols/{symbol}", symbols.Destroy)

	route.Post("/maps/{map}/compact", compactions.Store)
	route.Post("/maps/{map}/cloud-sync", cloudsyncs.Store)
	route.Post("/maps/{map}/elevations", elevations.Store)
	route.Post("/maps/{map}/hillshades", hillshades.Store)
	route.Post("/maps/{map}/hydrology", hydrologies.Store)
	route.Post("/maps/{map}/climate", climates.Store)
	route.Get("/maps/{map}/simulations/{simulation}", simulations.Show)
	route.Post("/maps/{map}/exports/plan", exportplans.Store)
	route.Post("/maps/{map}/exports", exports.Store)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
