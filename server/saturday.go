package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/onsi/disco/saturdaydisco"
	"github.com/onsi/disco/scoreboard"
)

const playerCookieName = "saturday_player"
const playerCookieLifetime = 400 * 24 * time.Hour

func (s *Server) Saturday(c *echo.Context) error {
	data := s.saturdayDisco.TemplateData()
	switch guid := c.Param("guid"); {
	case opens(guid, data.BossGUID):
		return c.Render(http.StatusOK, "saturday_boss", TemplateData{
			Saturday:     data,
			HasGIFSearch: s.gifs != nil,
		})
	case opens(guid, data.PlayerGUID):
		// Nothing is signed up here: mail scanners follow links.
		noStore(c)
		return c.Render(http.StatusOK, "saturday_player", TemplateData{
			SaturdayPlayerJSON: data.JSONForPlayer(rememberedPlayer(c)),
		})
	}
	return saturdayNotFound(c)
}

func (s *Server) SaturdaySubmit(c *echo.Context) error {
	data := s.saturdayDisco.TemplateData()
	switch guid := c.Param("guid"); {
	case opens(guid, data.BossGUID):
		return s.saturdayCommand(c)
	case opens(guid, data.PlayerGUID):
		return s.saturdaySignUp(c)
	}
	return saturdayNotFound(c)
}

func (s *Server) saturdayCommand(c *echo.Context) error {
	var command saturdaydisco.DashboardCommand
	if err := c.Bind(&command); err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	if err := s.saturdayDisco.HandleDashboardCommand(command); err != nil {
		return c.String(http.StatusConflict, err.Error())
	}
	return c.JSONBlob(http.StatusOK, []byte(s.saturdayDisco.TemplateData().JSONForBoss()))
}

func (s *Server) SaturdayPreview(c *echo.Context) error {
	data := s.saturdayDisco.TemplateData()
	if !opens(c.Param("guid"), data.BossGUID) {
		return saturdayNotFound(c)
	}
	var request struct {
		Email saturdaydisco.EmailName `json:"email"`
		Draft scoreboard.Draft        `json:"draft"`
	}
	if err := c.Bind(&request); err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	preview, err := data.PreviewDraft(request.Email, request.Draft)
	if err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	return c.JSON(http.StatusOK, preview)
}

func (s *Server) SaturdayGIFs(c *echo.Context) error {
	if !opens(c.Param("guid"), s.saturdayDisco.TemplateData().BossGUID) {
		return saturdayNotFound(c)
	}
	return s.searchGIFs(c)
}

func (s *Server) saturdaySignUp(c *echo.Context) error {
	noStore(c)
	var signUp struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Count *int   `json:"count"`
	}
	if err := c.Bind(&signUp); err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	// A missing count must not read as "can't make it".
	if signUp.Count == nil {
		return c.String(http.StatusBadRequest, "a count is required")
	}
	player, data, err := s.saturdayDisco.HandlePlayerSignUp(signUp.Name, signUp.Email, *signUp.Count)
	if err != nil {
		return c.String(http.StatusConflict, err.Error())
	}
	c.SetCookie(s.playerCookie(player))
	return c.JSONBlob(http.StatusOK, []byte(data.JSONForPlayer(&player)))
}

func opens(guid string, linkGUID string) bool {
	return guid != "" && guid == linkGUID
}

func noStore(c *echo.Context) {
	c.Response().Header().Set("Cache-Control", "no-store")
}

func saturdayNotFound(c *echo.Context) error {
	return c.String(http.StatusNotFound, "not found - check your inbox for the latest link")
}

// A server-set cookie, not localStorage: Safari can evict script-written storage after about a week.
func (s *Server) playerCookie(player saturdaydisco.Player) *http.Cookie {
	value, _ := json.Marshal(player)
	return &http.Cookie{
		Name:     playerCookieName,
		Value:    base64.RawURLEncoding.EncodeToString(value),
		Path:     "/saturday",
		MaxAge:   int(playerCookieLifetime.Seconds()),
		HttpOnly: true,
		Secure:   s.config.IsPROD(),
		// Lax, not Strict: the cookie has to come along on a click from webmail.
		SameSite: http.SameSiteLaxMode,
	}
}

func rememberedPlayer(c *echo.Context) *saturdaydisco.Player {
	cookie, err := c.Cookie(playerCookieName)
	if err != nil {
		return nil
	}
	value, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return nil
	}
	var stored saturdaydisco.Player
	if err := json.Unmarshal(value, &stored); err != nil {
		return nil
	}
	player, err := saturdaydisco.NewPlayer(stored.Name, stored.Email)
	if err != nil {
		return nil
	}
	return &player
}
