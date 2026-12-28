package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

type GeocodeHandler struct{ Service service.GeocodeService }

// Search proxies forward geocoding so clients never call Nominatim directly.
// Going through the API keeps the 1 req/s usage policy enforced in one place
// and keeps the identifying User-Agent correct, which a browser cannot set.
func (h GeocodeHandler) Search(c *gin.Context) {

	query := c.Query("q")
	if query == "" {
		refuse(c, http.StatusBadRequest, "q is required")
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "5"))

	// Optional proximity bias. Both must parse, or the hint is simply ignored --
	// a malformed coordinate should not fail an otherwise valid search.
	var near *service.Coords
	lat, latErr := strconv.ParseFloat(c.Query("lat"), 64)
	lng, lngErr := strconv.ParseFloat(c.Query("lng"), 64)
	if latErr == nil && lngErr == nil {
		near = &service.Coords{Lat: lat, Lng: lng}
	}

	results, err := h.Service.Search(c.Request.Context(), query, limit, near)
	if results == nil {
		results = []service.PlaceResult{}
	}
	answer(c, http.StatusOK, results, err, http.StatusBadGateway)
}
