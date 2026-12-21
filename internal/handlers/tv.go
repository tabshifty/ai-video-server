package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/response"
)

func (a *API) TVHome(c *gin.Context) {
	userID, okUser := middleware.UserIDFromContext(c)
	if !okUser {
		response.Error(c, 401, "unauthorized")
		return
	}
	page := parsePage(c.Query("page"), 1)
	pageSize := parsePageSize(c.Query("page_size"), 20)
	payload, err := a.appSvc.TVHome(c.Request.Context(), userID, c.Query("q"), page, pageSize, c.Query("kind"))
	if err != nil {
		response.Error(c, 2101, err.Error())
		return
	}
	ok(c, payload)
}

func (a *API) TVSearch(c *gin.Context) {
	userID, okUser := middleware.UserIDFromContext(c)
	if !okUser {
		response.Error(c, 401, "unauthorized")
		return
	}
	_ = userID
	page := parsePage(c.Query("page"), 1)
	pageSize := parsePageSize(c.Query("page_size"), 20)
	payload, err := a.appSvc.TVSearch(c.Request.Context(), c.Query("q"), page, pageSize)
	if err != nil {
		response.Error(c, 2103, err.Error())
		return
	}
	ok(c, payload)
}

func (a *API) TVCatalogWall(c *gin.Context) {
	userID, okUser := middleware.UserIDFromContext(c)
	if !okUser {
		response.Error(c, 401, "unauthorized")
		return
	}
	page := parsePage(c.Query("page"), 1)
	pageSize := parsePageSize(c.Query("page_size"), 24)
	if c.Query("kind") == "av" && c.Query("view") == "cards" {
		a.tvAVCards(c, userID, nil, page, pageSize)
		return
	}
	payload, err := a.appSvc.TVCatalogWall(c.Request.Context(), c.Query("kind"), page, pageSize, c.Query("sort_by"), c.Query("sort_order"))
	if err != nil {
		response.Error(c, 2104, err.Error())
		return
	}
	ok(c, payload)
}

func (a *API) tvAVCards(c *gin.Context, userID uuid.UUID, collection *uuid.UUID, page, pageSize int) {
	payload, err := a.appSvc.TVAVCards(c.Request.Context(), userID, models.TVAVFilter{
		CollectionID: collection, Tab: c.Query("tab"), Query: c.Query("q"), Filter: c.Query("filter"), SortBy: c.Query("sort_by"), SortOrder: c.Query("sort_order"),
	}, page, pageSize)
	if err != nil {
		response.Error(c, 2104, err.Error())
		return
	}
	ok(c, payload)
}
