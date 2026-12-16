package main

import (
	"net/http"
)

// The retired editor, interpreter,
// tutorials and execution endpoints are intentionally absent from the server.
func (a *app) registerBRecipeRoutes(_ *http.ServeMux) func() {
	return func() {}
}
