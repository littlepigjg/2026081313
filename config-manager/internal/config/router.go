package config

import (
	"log"
	"net/http"
	"strings"
)

type Router struct {
	handler    *Handler
	mux        *http.ServeMux
	middleware []func(http.Handler) http.Handler
	logger     *log.Logger
}

func NewRouter(handler *Handler) *Router {
	r := &Router{
		handler: handler,
		mux:     http.NewServeMux(),
		logger:  log.New(log.Writer(), "[router] ", log.LstdFlags),
	}
	r.setupRoutes()
	return r
}

func NewRouterWithMiddleware(handler *Handler, middleware ...func(http.Handler) http.Handler) *Router {
	r := &Router{
		handler:    handler,
		mux:        http.NewServeMux(),
		middleware: middleware,
		logger:     log.New(log.Writer(), "[router] ", log.LstdFlags),
	}
	r.setupRoutes()
	return r
}

func (r *Router) setupRoutes() {
	r.mux.HandleFunc("/config", r.handleConfig)
	r.mux.HandleFunc("/config/", r.handleConfigWithKey)
	r.mux.HandleFunc("/configs", r.handleConfigs)
	r.mux.HandleFunc("/snapshot/save", r.handleSnapshotSave)
	r.mux.HandleFunc("/snapshot/load", r.handleSnapshotLoad)
	r.mux.HandleFunc("/snapshot/info", r.handleSnapshotInfo)
	r.mux.HandleFunc("/health", r.handleHealth)
	r.mux.HandleFunc("/stats", r.handleStats)
	r.mux.HandleFunc("/admin/trim", r.handleTrimVersions)
	r.mux.HandleFunc("/admin/batch-delete", r.handleBatchDelete)
	r.mux.HandleFunc("/", r.handleNotFound)
}

func (r *Router) handleConfig(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodPost {
		r.handler.HandleConfigPost(w, req)
		return
	}
	if req.Method == http.MethodGet {
		r.handler.HandleConfigsList(w, req)
		return
	}
	writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
}

func (r *Router) handleConfigWithKey(w http.ResponseWriter, req *http.Request) {
	path := req.URL.Path

	if strings.HasSuffix(path, "/history") {
		if req.Method == http.MethodGet {
			r.handler.HandleConfigHistory(w, req)
			return
		}
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	if req.Method == http.MethodGet {
		r.handler.HandleConfigGet(w, req)
		return
	}
	if req.Method == http.MethodPut {
		r.handler.HandleConfigUpdate(w, req)
		return
	}
	if req.Method == http.MethodDelete {
		r.handler.HandleConfigDelete(w, req)
		return
	}
	writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
}

func (r *Router) handleConfigs(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodGet {
		r.handler.HandleConfigsList(w, req)
		return
	}
	writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
}

func (r *Router) handleSnapshotSave(w http.ResponseWriter, req *http.Request) {
	r.handler.HandleSnapshotSave(w, req)
}

func (r *Router) handleSnapshotLoad(w http.ResponseWriter, req *http.Request) {
	r.handler.HandleSnapshotLoad(w, req)
}

func (r *Router) handleSnapshotInfo(w http.ResponseWriter, req *http.Request) {
	r.handler.HandleSnapshotInfo(w, req)
}

func (r *Router) handleHealth(w http.ResponseWriter, req *http.Request) {
	r.handler.HandleHealthCheck(w, req)
}

func (r *Router) handleStats(w http.ResponseWriter, req *http.Request) {
	r.handler.HandleStats(w, req)
}

func (r *Router) handleTrimVersions(w http.ResponseWriter, req *http.Request) {
	r.handler.HandleTrimVersions(w, req)
}

func (r *Router) handleBatchDelete(w http.ResponseWriter, req *http.Request) {
	r.handler.HandleBatchDelete(w, req)
}

func (r *Router) handleNotFound(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path != "/" {
		writeError(w, http.StatusNotFound, NewNotFoundError("route: "+req.URL.Path))
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service":   "config-manager",
		"version":   "1.0.0",
		"endpoints": []string{
			"POST   /config",
			"GET    /config/{key}",
			"GET    /config/{key}/history",
			"DELETE /config/{key}",
			"GET    /configs",
			"GET    /health",
			"GET    /stats",
			"POST   /snapshot/save",
			"POST   /snapshot/load",
			"GET    /snapshot/info",
			"POST   /admin/trim",
			"DELETE /admin/batch-delete",
		},
	})
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	var handler http.Handler = r.mux

	for i := len(r.middleware) - 1; i >= 0; i-- {
		handler = r.middleware[i](handler)
	}

	handler.ServeHTTP(w, req)
}

func (r *Router) Use(middleware func(http.Handler) http.Handler) {
	r.middleware = append(r.middleware, middleware)
}

func (r *Router) AddRoute(path string, handler http.HandlerFunc, method string) {
	r.mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
		if method != "" && req.Method != method {
			writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
			return
		}
		handler(w, req)
	})
}

func (r *Router) Group(prefix string) *RouterGroup {
	return &RouterGroup{
		router: r,
		prefix: prefix,
	}
}

type RouterGroup struct {
	router *Router
	prefix string
}

func (g *RouterGroup) HandleFunc(path string, handler http.HandlerFunc) {
	fullPath := g.prefix + path
	g.router.mux.HandleFunc(fullPath, handler)
}

func (g *RouterGroup) Get(path string, handler http.HandlerFunc) {
	g.router.AddRoute(g.prefix+path, handler, http.MethodGet)
}

func (g *RouterGroup) Post(path string, handler http.HandlerFunc) {
	g.router.AddRoute(g.prefix+path, handler, http.MethodPost)
}

func (g *RouterGroup) Put(path string, handler http.HandlerFunc) {
	g.router.AddRoute(g.prefix+path, handler, http.MethodPut)
}

func (g *RouterGroup) Delete(path string, handler http.HandlerFunc) {
	g.router.AddRoute(g.prefix+path, handler, http.MethodDelete)
}

func (r *Router) Handler() http.Handler {
	return r
}

func (r *Router) Mux() *http.ServeMux {
	return r.mux
}

func (r *Router) Logger() *log.Logger {
	return r.logger
}

func (r *Router) PrintRoutes() {
	r.logger.Println("Config Manager Routes:")
	r.logger.Println("  POST   /config           - Create or update config")
	r.logger.Println("  GET    /config/{key}     - Get latest config")
	r.logger.Println("  PUT    /config/{key}     - Update config")
	r.logger.Println("  DELETE /config/{key}     - Delete config")
	r.logger.Println("  GET    /config/{key}/history - Get config history")
	r.logger.Println("  GET    /configs          - List all configs")
	r.logger.Println("  GET    /health           - Health check")
	r.logger.Println("  GET    /stats            - Service stats")
	r.logger.Println("  POST   /snapshot/save    - Save snapshot")
	r.logger.Println("  POST   /snapshot/load    - Load snapshot")
	r.logger.Println("  GET    /snapshot/info    - Snapshot info")
	r.logger.Println("  POST   /admin/trim       - Trim old versions")
	r.logger.Println("  DELETE /admin/batch-delete - Batch delete configs")
}
