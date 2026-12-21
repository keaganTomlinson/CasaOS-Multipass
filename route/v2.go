// Package route is the HTTP API the dashboard and an OS upgrade call.
package route

import (
	"crypto/ecdsa"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/ReCasaOS/CasaOS-Common/external"
	"github.com/ReCasaOS/CasaOS-Common/utils/jwt"
	"github.com/keaganTomlinson/CasaOS-Multipass/pkg/multipass"
	"github.com/keaganTomlinson/CasaOS-Multipass/web"
	echojwt "github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

// The page holds no data. It reads the dashboard token and calls this box only.
var pageHeaders = map[string]string{
	"Content-Type":            "text/html; charset=utf-8",
	"Content-Security-Policy": "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'",
	"X-Content-Type-Options":  "nosniff",
	"Referrer-Policy":         "no-referrer",
	"Cache-Control":           "no-cache",
}

const APIPath = "/v2/multipass"

// Options builds the router. SkipAuth is for tests; the service leaves it false.
type Options struct {
	Client      *multipass.Client
	RuntimePath string
	SkipAuth    bool
}

type answer struct {
	Success int    `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func New(opt Options) http.Handler {
	if opt.Client == nil {
		opt.Client = multipass.Default
	}
	e := echo.New()
	e.HideBanner = true
	e.Use(echo_middleware.CORSWithConfig(echo_middleware.CORSConfig{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{http.MethodGet, http.MethodPost, http.MethodDelete, http.MethodOptions},
		AllowHeaders: []string{echo.HeaderAuthorization, echo.HeaderContentType},
	}))
	e.Use(echojwt.WithConfig(echojwt.Config{
		Skipper: func(c echo.Context) bool {
			if opt.SkipAuth {
				return true
			}
			return external.IsInternalRequest(c.RealIP(), c.Request().Header.Get(echo.HeaderAuthorization), opt.RuntimePath)
		},
		ParseTokenFunc: func(c echo.Context, token string) (interface{}, error) {
			valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) {
				return external.GetPublicKey(opt.RuntimePath)
			})
			if err != nil || !valid {
				return nil, echo.ErrUnauthorized
			}
			c.Request().Header.Set("user_id", strconv.Itoa(claims.ID))
			return claims, nil
		},
		TokenLookupFuncs: []echo_middleware.ValuesExtractor{
			func(c echo.Context) ([]string, error) {
				return []string{jwt.TokenFromAuthorization(c.Request().Header.Get(echo.HeaderAuthorization))}, nil
			},
		},
	}))

	h := &handlers{client: opt.Client}
	g := e.Group(APIPath)
	g.GET("/card", h.card)
	g.GET("/status", h.status)
	g.POST("/install", h.install)
	g.GET("/images", h.images)
	g.GET("/instances", h.instances)
	g.POST("/instances", h.launch)
	g.POST("/instances/:name/:action", h.action)
	g.DELETE("/instances/:name", h.delete)
	g.POST("/maintenance/prepare", h.prepare)
	g.GET("/maintenance/status", h.maintenanceStatus)
	g.POST("/maintenance/resume", h.resume)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			switch r.URL.Path {
			case APIPath:
				http.Redirect(w, r, APIPath+"/", http.StatusMovedPermanently)
				return
			case APIPath + "/":
				for key, value := range pageHeaders {
					w.Header().Set(key, value)
				}
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, web.Page)
				}
				return
			}
		}
		e.ServeHTTP(w, r)
	})
}

func (h *handlers) card(c echo.Context) error {
	status := h.client.Status(c.Request().Context())
	var instances []multipass.Instance
	if status.Ready {
		list, err := h.client.List(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusInternalServerError, answer{Success: http.StatusInternalServerError, Message: err.Error()})
		}
		instances = list
	}
	return c.JSON(http.StatusOK, buildCard(status, instances))
}

type handlers struct {
	client *multipass.Client
}

func (h *handlers) status(c echo.Context) error {
	return ok(c, h.client.Status(c.Request().Context()))
}

func (h *handlers) install(c echo.Context) error {
	status, err := h.client.StartInstall(c.Request().Context())
	return respond(c, status, err)
}

func (h *handlers) images(c echo.Context) error {
	status := h.client.Status(c.Request().Context())
	if !status.Ready {
		return conflict(c, "Multipass is not ready", status)
	}
	images, err := h.client.Images(c.Request().Context())
	return respond(c, map[string]any{"images": images}, err)
}

func (h *handlers) instances(c echo.Context) error {
	status := h.client.Status(c.Request().Context())
	if !status.Ready {
		return conflict(c, "Multipass is not ready", status)
	}
	list, err := h.client.List(c.Request().Context())
	return respond(c, map[string]any{"instances": list}, err)
}

func (h *handlers) launch(c echo.Context) error {
	var req multipass.LaunchRequest
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 4<<10)
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, answer{Success: http.StatusBadRequest, Message: err.Error()})
	}
	status, err := h.client.StartLaunch(c.Request().Context(), req)
	return respond(c, status, err)
}

func (h *handlers) action(c echo.Context) error {
	status := h.client.Status(c.Request().Context())
	if !status.Ready {
		return conflict(c, "Multipass is not ready", status)
	}
	force := c.QueryParam("force") == "true" || c.QueryParam("force") == "1"
	err := h.client.Action(c.Request().Context(), c.Param("name"), c.Param("action"), force)
	return respond(c, nil, err)
}

func (h *handlers) delete(c echo.Context) error {
	status := h.client.Status(c.Request().Context())
	if !status.Ready {
		return conflict(c, "Multipass is not ready", status)
	}
	err := h.client.Delete(c.Request().Context(), c.Param("name"))
	return respond(c, nil, err)
}

func (h *handlers) prepare(c echo.Context) error {
	if err := h.client.PrepareUpgrade(c.Request().Context()); err != nil {
		return c.JSON(http.StatusInternalServerError, answer{Success: http.StatusInternalServerError, Message: err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]string{"state": h.client.UpgradeState()})
}

func (h *handlers) maintenanceStatus(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"state": h.client.UpgradeState()})
}

func (h *handlers) resume(c echo.Context) error {
	if err := h.client.ResumeUpgrade(c.Request().Context()); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"state": "failed"})
	}
	return c.JSON(http.StatusOK, map[string]string{"state": "ready"})
}

func ok(c echo.Context, data any) error {
	return c.JSON(http.StatusOK, answer{Success: http.StatusOK, Message: "ok", Data: data})
}

func conflict(c echo.Context, message string, data any) error {
	return c.JSON(http.StatusConflict, answer{Success: http.StatusConflict, Message: message, Data: data})
}

func respond(c echo.Context, data any, err error) error {
	switch {
	case err == nil:
		return ok(c, data)
	case errors.Is(err, multipass.ErrInvalid):
		return c.JSON(http.StatusBadRequest, answer{Success: http.StatusBadRequest, Message: err.Error()})
	case errors.Is(err, multipass.ErrNotFound):
		return c.JSON(http.StatusNotFound, answer{Success: http.StatusNotFound, Message: err.Error()})
	case errors.Is(err, multipass.ErrBusy), errors.Is(err, multipass.ErrNotInstalled), errors.Is(err, multipass.ErrNoKVM), errors.Is(err, multipass.ErrUnsupported):
		return conflict(c, err.Error(), data)
	default:
		return c.JSON(http.StatusInternalServerError, answer{Success: http.StatusInternalServerError, Message: err.Error()})
	}
}
