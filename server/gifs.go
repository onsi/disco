package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/onsi/disco/giphy"
)

// searchGIFs answers for any boss page: the caller has already checked that this is the boss.
func (s *Server) searchGIFs(c *echo.Context) error {
	if s.gifs == nil {
		return c.String(http.StatusNotFound, "GIF search isn't set up. You can still paste a GIF's address.")
	}
	query := strings.TrimSpace(c.QueryParam("q"))
	if query == "" {
		return c.String(http.StatusBadRequest, "Type something to search for.")
	}
	gifs, err := s.gifs.Search(c.Request().Context(), query)
	if errors.Is(err, giphy.ErrRateLimited) {
		return c.String(http.StatusTooManyRequests, "That's all the GIF searches GIPHY allows for now. Try again in an hour, or paste a GIF's address.")
	}
	if err != nil {
		s.e.Logger.Error("GIF search failed", "error", err.Error())
		return c.String(http.StatusBadGateway, "GIF search isn't working right now. Try again, or paste a GIF's address.")
	}
	return c.JSON(http.StatusOK, gifs)
}
