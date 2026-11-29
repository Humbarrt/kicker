package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Humbarrt/kicker/server/internal/repos"
)

// repoCode maps the repository errors to codes for the UI.
func repoCode(err error) (int, string) {
	switch {
	case errors.Is(err, repos.ErrNotFound):
		return http.StatusNotFound, "not_found"
	case errors.Is(err, repos.ErrExists):
		return http.StatusConflict, "exists"
	case errors.Is(err, repos.ErrBuiltin):
		return http.StatusConflict, "builtin"
	case errors.Is(err, repos.ErrTooMany):
		return http.StatusConflict, "too_many"
	case errors.Is(err, repos.ErrKeyMismatch):
		return http.StatusConflict, "key_mismatch"
	case errors.Is(err, repos.ErrNoKeyChange):
		return http.StatusConflict, "no_key_change"
	case errors.Is(err, repos.ErrBadSource):
		return http.StatusBadRequest, "bad_source"
	case errors.Is(err, repos.ErrPlainHTTP):
		return http.StatusBadRequest, "plain_http"
	}
	// fetching or verifying failed: the message says what
	return http.StatusBadGateway, "fetch_failed"
}

type repoSourceRequest struct {
	Source string `json:"source" binding:"required"`
	// Fingerprint the admin confirmed in the preview ("" = don't check).
	Fingerprint string `json:"fingerprint"`
}

// repoRoutes: Settings → Repositories (Admin only, spec 11 §7).
func (o Options) repoRoutes(api *gin.RouterGroup) {
	g := api.Group("/repositories", RequireAdmin)
	failRepo := func(c *gin.Context, err error) {
		status, code := repoCode(err)
		fail(c, status, code, err.Error())
	}
	g.GET("", func(c *gin.Context) {
		list, err := o.Repos.List(c.Request.Context())
		if err != nil {
			fail(c, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		c.JSON(http.StatusOK, gin.H{"repositories": list})
	})
	// The schema of a capability (?key=acme.led/strip@1), for the device panel's forms.
	api.GET("/capabilities", RequireAdmin, func(c *gin.Context) {
		snap, err := o.Repos.Snapshot(c.Request.Context())
		if err != nil {
			fail(c, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		_, e, ok := snap.Capability(c.Query("key"))
		if !ok || e.Manifest == nil {
			fail(c, http.StatusNotFound, "not_found", "no repository describes "+c.Query("key"))
			return
		}
		c.JSON(http.StatusOK, gin.H{"key": c.Query("key"), "repo": e.ID, "repo_name": e.Name,
			"schema": e.Manifest.Capabilities[c.Query("key")]})
	})
	g.POST("/preview", func(c *gin.Context) {
		var req repoSourceRequest
		if !bind(c, &req) {
			return
		}
		p, err := o.Repos.Preview(c.Request.Context(), req.Source)
		if err != nil {
			failRepo(c, err)
			return
		}
		c.JSON(http.StatusOK, p)
	})
	g.POST("", func(c *gin.Context) {
		var req repoSourceRequest
		if !bind(c, &req) {
			return
		}
		r, err := o.Repos.Add(c.Request.Context(), req.Source, req.Fingerprint, account(c).Username)
		if err != nil {
			failRepo(c, err)
			return
		}
		o.audit(c, "repository_added", r.Source, r.Name+", key "+r.Fingerprint)
		c.JSON(http.StatusOK, r)
	})
	g.DELETE("/:id", func(c *gin.Context) {
		r, err := o.Repos.Remove(c.Request.Context(), c.Param("id"))
		if err != nil {
			failRepo(c, err)
			return
		}
		o.audit(c, "repository_removed", r.Source, r.Name)
		c.Status(http.StatusNoContent)
	})
	g.POST("/:id/refresh", func(c *gin.Context) {
		// an added repository keeps a failed refresh in its error; kicker's own reports it here
		r, err := o.Repos.Refresh(c.Request.Context(), c.Param("id"))
		if err != nil {
			failRepo(c, err)
			return
		}
		c.JSON(http.StatusOK, r)
	})
	g.POST("/:id/accept-key", func(c *gin.Context) {
		r, old, nw, err := o.Repos.AcceptKey(c.Request.Context(), c.Param("id"))
		if err != nil {
			failRepo(c, err)
			return
		}
		o.audit(c, "repository_key_accepted", r.Source, old+" → "+nw)
		c.JSON(http.StatusOK, r)
	})
}
