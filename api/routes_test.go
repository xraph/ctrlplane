package api

import (
	"strings"
	"testing"

	"github.com/xraph/forge"

	"github.com/xraph/ctrlplane/app"
	"github.com/xraph/ctrlplane/store/memory"
)

func newTestAPI(t *testing.T, router forge.Router) *API {
	t.Helper()

	cp, err := app.New(app.WithStore(memory.New()))
	if err != nil {
		t.Fatal(err)
	}

	return New(cp, router)
}

// sliceRouter swaps the providers handler for one that returns a bare slice,
// the signature Forge refuses.
type sliceRouter struct{ forge.Router }

func (r sliceRouter) Group(prefix string, opts ...forge.GroupOption) forge.Router {
	return sliceRouter{r.Router.Group(prefix, opts...)}
}

func (r sliceRouter) GET(path string, handler any, opts ...forge.RouteOption) error {
	if path == "/providers" {
		handler = func(forge.Context, *EmptyRequest) ([]string, error) { return nil, nil }
	}

	return r.Router.GET(path, handler, opts...)
}

func TestRegisterRoutesReportsRefusedHandlers(t *testing.T) {
	router := forge.NewRouter()

	if err := newTestAPI(t, nil).RegisterRoutes(router); err != nil {
		t.Fatalf("every route should register: %v", err)
	}

	err := newTestAPI(t, nil).RegisterRoutes(sliceRouter{forge.NewRouter()})
	if err == nil || !strings.Contains(err.Error(), "GET /v1/admin/providers") || !strings.Contains(err.Error(), "unsupported handler signature") {
		t.Fatalf("got %v, want an error naming the refused route", err)
	}
}

func TestHandlerPanicsOnRefusedHandler(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Handler served an API with a route missing")
		}
	}()

	newTestAPI(t, sliceRouter{forge.NewRouter()}).Handler()
}

// Handler registers the routes the first time only, whether or not the caller
// already put them on the same router.
func TestHandlerCanBeCalledAgain(t *testing.T) {
	router := forge.NewRouter()
	a := newTestAPI(t, router)

	if err := a.RegisterRoutes(router); err != nil {
		t.Fatal(err)
	}

	a.Handler()
	a.Handler()

	standalone := newTestAPI(t, nil)
	standalone.Handler()
	standalone.Handler()
}
