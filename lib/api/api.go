/*
 * Copyright 2019 InfAI (CC SES)
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"reflect"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/SENERGY-Platform/device-repository/v3/lib/api/util"
	"github.com/SENERGY-Platform/device-repository/v3/lib/configuration"
	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/gin-middleware/otelx"
	"github.com/SENERGY-Platform/permissions-v2/pkg/client"
	permmodel "github.com/SENERGY-Platform/permissions-v2/pkg/model"
	"github.com/SENERGY-Platform/service-commons/pkg/accesslog"
	"github.com/google/uuid"
)

type EndpointMethod = func(config configuration.Config, router *http.ServeMux, ctrl Controller)

var endpoints = []interface{}{} //list of objects with EndpointMethod

func Start(ctx context.Context, config configuration.Config, control Controller) (err error) {
	config.GetLogger().Info("start api")
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(fmt.Sprint(r))
		}
	}()
	router := GetRouter(config, control)
	server := &http.Server{Addr: ":" + config.ServerPort, Handler: router}
	// bind synchronously: once Start returns, connections are accepted
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		config.GetLogger().Error("fatal error while starting api", "error", err)
		return err
	}
	go func() {
		config.GetLogger().Info("listening on " + server.Addr)
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			debug.PrintStack()
			config.GetLogger().Error("fatal error while starting api", "error", err)
			log.Fatal("FATAL:", err)
		}
	}()
	go func() {
		<-ctx.Done()
		config.GetLogger().Info("api shutdown", "shutdown_return", server.Shutdown(context.Background()))
	}()
	return
}

// GetRouter doc
// @title         Device-Repository API
// @version       0.1
// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html
// @BasePath  /
// @securityDefinitions.apikey Bearer
// @in header
// @name Authorization
// @description Type "Bearer" followed by a space and JWT token.
func GetRouter(config configuration.Config, control Controller) http.Handler {
	handler := GetRouterWithoutMiddleware(config, control)
	config.GetLogger().Info("add permissions endpoints")
	permForward := client.EmbedPermissionsClientIntoRouter(client.New(config.PermissionsV2Url), handler, "/permissions/", func(method string, path string) bool {
		if method == http.MethodDelete {
			return false
		}
		if strings.Contains(path, "admin") {
			return false
		}
		if strings.Contains(path, "import") {
			return false
		}
		if strings.Contains(path, "export") {
			return false
		}
		return true
	})
	config.GetLogger().Info("add cors")
	// the cache middleware is inside cors, so that a 304 carries Access-Control-Allow-Origin
	var timestamps util.CacheTimestamps
	if reporter, ok := control.(CacheTimestampReporter); ok {
		timestamps = reporter.GetCacheTimestamps
	}
	corsHandler := util.NewCors(util.NewCache(permForward, timestamps))
	config.GetLogger().Info("add logging")
	var result http.Handler = accesslog.New(corsHandler)
	if config.AsMgwMirror {
		result = util.NewMirrorMiddleware(result, config, control)
	}
	return withHealth(config, control, withTracing(config, withoutCancel(withRequestId(result))))
}

// MirrorHealthReporter is implemented by the controller; it is not part of Controller because that
// interface is also the client interface.
type MirrorHealthReporter interface {
	MirrorHealth() (healthy bool, report string)
}

// CacheTimestampReporter is implemented by the controller; it is not part of Controller because that
// interface is also the client interface. A controller that does not implement it gets no cache headers
// on the endpoints whose ETag is derived from the last-update timestamps; the other endpoints are not affected.
type CacheTimestampReporter interface {
	// GetCacheTimestamps needs no token: it returns only the fixed set of collections without owner
	GetCacheTimestamps(ctx context.Context) ([]model.LastUpdateTimestamp, error)
}

// withHealth answers GET /health before access log, permissions and mirror middleware:
// Docker calls it every few seconds and it needs no token. A platform instance is always healthy,
// a mirror is not while a collection has not been synced for too long.
func withHealth(config configuration.Config, control Controller, handler http.Handler) http.Handler {
	mirror, _ := control.(MirrorHealthReporter)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != "/health" {
			handler.ServeHTTP(writer, request)
			return
		}
		healthy, report := true, "ok"
		if config.AsMgwMirror && mirror != nil {
			healthy, report = mirror.MirrorHealth()
		}
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if !healthy {
			writer.WriteHeader(http.StatusServiceUnavailable)
		}
		_, _ = writer.Write([]byte(report + "\n"))
	})
}

// withTracing starts a span per request and exports it to config.OtelEndpoint; with
// configuration.OtelEndpointOff no exporter is started and the handler stays as it is
func withTracing(config configuration.Config, handler http.Handler) http.Handler {
	if config.OtelEndpoint == configuration.OtelEndpointOff {
		config.GetLogger().Info("tracing off")
		return handler
	}
	config.GetLogger().Info("add tracing")
	traced, err := otelx.HTTPOpenTelemetry(context.Background(), config.OtelEndpoint, "device-repository", handler)
	if err != nil {
		config.GetLogger().Warn("unable to add tracing", "error", err)
		return handler
	}
	return traced
}

// withoutCancel keeps the trace of a request but not its cancellation:
// a client that disconnects must not abort a write halfway between database, permissions and kafka.
func withoutCancel(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		handler.ServeHTTP(writer, request.WithContext(context.WithoutCancel(request.Context())))
	})
}

var requestIdPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// withRequestId puts the id of the request into its context: the value of the header X-Request-Id if it is a valid id,
// otherwise a new one. The audit entries of the changes the request causes carry it, and the permissions client
// forwards it, so that all effects of one request can be correlated.
func withRequestId(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		id := request.Header.Get("X-Request-Id")
		if !requestIdPattern.MatchString(id) {
			id = uuid.NewString()
		}
		ctx := permmodel.ContextWithRequestId(model.WithRequestId(request.Context(), id), id)
		handler.ServeHTTP(writer, request.WithContext(ctx))
	})
}

func GetRouterWithoutMiddleware(config configuration.Config, command Controller) http.Handler {
	router := http.NewServeMux()
	config.GetLogger().Info("add heart beat endpoint")
	router.HandleFunc("GET /{$}", func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})
	for _, e := range endpoints {
		for name, call := range getEndpointMethods(e) {
			config.GetLogger().Info("add endpoint " + name)
			call(config, router, command)
		}
	}
	return router
}

func getEndpointMethods(e interface{}) map[string]func(config configuration.Config, router *http.ServeMux, ctrl Controller) {
	result := map[string]EndpointMethod{}
	objRef := reflect.ValueOf(e)
	methodCount := objRef.NumMethod()
	for i := 0; i < methodCount; i++ {
		m := objRef.Method(i)
		f, ok := m.Interface().(EndpointMethod)
		if ok {
			name := getTypeName(objRef.Type()) + "::" + objRef.Type().Method(i).Name
			result[name] = f
		}
	}
	return result
}

func getTypeName(t reflect.Type) (res string) {
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	return t.Name()
}
