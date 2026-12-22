package api

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/xraph/forge"
)

// routeGroup registers routes on a Forge router and keeps every error, so a
// handler Forge refuses is reported instead of leaving its route missing.
type routeGroup struct {
	router forge.Router
	prefix string
	errs   []error
}

func newRouteGroup(router forge.Router, prefix, tag string) *routeGroup {
	return &routeGroup{router: router.Group(prefix, forge.WithGroupTags(tag)), prefix: prefix}
}

func (g *routeGroup) add(method, path string, err error) {
	if err != nil {
		g.errs = append(g.errs, fmt.Errorf("register %s %s%s: %w", method, g.prefix, path, err))
	}
}

// err returns every registration error joined into one, or nil.
func (g *routeGroup) err() error { return errors.Join(g.errs...) }

func (g *routeGroup) GET(path string, handler any, opts ...forge.RouteOption) {
	g.add(http.MethodGet, path, g.router.GET(path, handler, opts...))
}

func (g *routeGroup) POST(path string, handler any, opts ...forge.RouteOption) {
	g.add(http.MethodPost, path, g.router.POST(path, handler, opts...))
}

func (g *routeGroup) PUT(path string, handler any, opts ...forge.RouteOption) {
	g.add(http.MethodPut, path, g.router.PUT(path, handler, opts...))
}

func (g *routeGroup) PATCH(path string, handler any, opts ...forge.RouteOption) {
	g.add(http.MethodPatch, path, g.router.PATCH(path, handler, opts...))
}

func (g *routeGroup) DELETE(path string, handler any, opts ...forge.RouteOption) {
	g.add(http.MethodDelete, path, g.router.DELETE(path, handler, opts...))
}

func (g *routeGroup) EventStream(path string, handler forge.SSEHandler, opts ...forge.RouteOption) {
	g.add("event stream", path, g.router.EventStream(path, handler, opts...))
}

// list turns a service's slice into a handler response. Forge only accepts
// handlers that return a pointer, and a nil slice would be sent as null.
func list[T any](items []T) *[]T {
	if items == nil {
		items = []T{}
	}

	return &items
}
