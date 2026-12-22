package server

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/onsi/disco/lunchtimedisco"
	"github.com/onsi/disco/scoreboard"
)

func (s *Server) Lunchtime(c *echo.Context) error {
	data := s.lunchtimeDisco.TemplateData()
	switch guid := c.Param("guid"); {
	case opens(guid, data.GUID):
		return c.Render(http.StatusOK, "lunchtime_player", TemplateData{
			Lunchtime: data,
		})
	case opens(guid, data.BossGUID):
		return c.Render(http.StatusOK, "lunchtime_boss", TemplateData{
			Lunchtime:    data,
			HasGIFSearch: s.gifs != nil,
		})
	}
	return lunchtimeNotFound(c)
}

func (s *Server) LunchtimeSubmit(c *echo.Context) error {
	data := s.lunchtimeDisco.TemplateData()
	switch guid := c.Param("guid"); {
	case opens(guid, data.GUID):
		var participant lunchtimedisco.LunchtimeParticipant
		if err := c.Bind(&participant); err != nil {
			return c.String(http.StatusBadRequest, err.Error())
		}
		s.lunchtimeDisco.HandleParticipant(participant)
		return c.NoContent(http.StatusOK)
	case opens(guid, data.BossGUID):
		return s.lunchtimeCommand(c)
	}
	return lunchtimeNotFound(c)
}

func (s *Server) lunchtimeCommand(c *echo.Context) error {
	var command lunchtimedisco.BossCommand
	if err := c.Bind(&command); err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	if err := s.lunchtimeDisco.HandleBossCommand(command); err != nil {
		return c.String(http.StatusConflict, err.Error())
	}
	return c.JSONBlob(http.StatusOK, []byte(s.lunchtimeDisco.TemplateData().JSONForBoss()))
}

func (s *Server) LunchtimePreview(c *echo.Context) error {
	data := s.lunchtimeDisco.TemplateData()
	if !opens(c.Param("guid"), data.BossGUID) {
		return lunchtimeNotFound(c)
	}
	var request struct {
		Email lunchtimedisco.EmailName `json:"email"`
		Draft scoreboard.Draft         `json:"draft"`
		lunchtimedisco.GameChoice
	}
	if err := c.Bind(&request); err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	preview, err := data.PreviewDraft(request.Email, request.Draft, request.GameChoice)
	if err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	return c.JSON(http.StatusOK, preview)
}

func (s *Server) LunchtimeGIFs(c *echo.Context) error {
	if !opens(c.Param("guid"), s.lunchtimeDisco.TemplateData().BossGUID) {
		return lunchtimeNotFound(c)
	}
	return s.searchGIFs(c)
}

func lunchtimeNotFound(c *echo.Context) error {
	return c.String(http.StatusNotFound, "not found - check your inbox for the latest game link")
}
