package server

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/onsi/disco/config"
	"github.com/onsi/disco/lunchtimedisco"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/s3db"
	"github.com/onsi/disco/saturdaydisco"
)

type TemplateData struct {
	Saturday         saturdaydisco.TemplateData
	Lunchtime        lunchtimedisco.TemplateData
	TurnstileSiteKey string
}

type Server struct {
	e              *echo.Echo
	logOutput      io.Writer
	rootPath       string
	config         config.Config
	outbox         mail.OutboxInt
	db             s3db.S3DBInt
	saturdayDisco  *saturdaydisco.SaturdayDisco
	lunchtimeDisco *lunchtimedisco.LunchtimeDisco
}

func NewServer(e *echo.Echo, logOutput io.Writer, rootPath string, conf config.Config, outbox mail.OutboxInt, db s3db.S3DBInt, saturdayDisco *saturdaydisco.SaturdayDisco, lunchtimeDisco *lunchtimedisco.LunchtimeDisco) *Server {
	return &Server{
		e:              e,
		logOutput:      logOutput,
		rootPath:       rootPath,
		config:         conf,
		outbox:         outbox,
		db:             db,
		saturdayDisco:  saturdayDisco,
		lunchtimeDisco: lunchtimeDisco,
	}
}

func (s *Server) Start() error {
	s.Configure()
	return s.e.Start(":" + s.config.Port)
}

func (s *Server) Configure() {
	s.e.Renderer = NewTemplateRenderer(s.rootPath, s.config.IsDev())
	s.e.Logger = slog.New(slog.NewJSONHandler(s.logOutput, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if s.config.IsDev() {
		s.e.HTTPErrorHandler = echo.DefaultHTTPErrorHandler(true)
	}
	s.RegisterRoutes()
}

func (s *Server) RegisterRoutes() {
	s.e.Use(middleware.RequestLogger())
	s.e.Static("/img", "img")
	s.e.GET("/healthz", s.Healthz)
	s.e.GET("/", s.Index)
	s.e.POST("/incoming/"+s.config.IncomingSaturdayEmailGUID, s.IncomingSaturdayEmail)
	s.e.POST("/incoming/"+s.config.IncomingLunchtimeEmailGUID, s.IncomingLunchtimeEmail)
	s.e.POST("/subscribe", s.Subscribe)
	s.e.GET("/lunchtime/:guid", s.Lunchtime)
	s.e.POST("/lunchtime/:guid", s.LunchtimeSubmit)
	s.e.GET("/saturday/:guid", s.Saturday)
	s.e.POST("/saturday/:guid", s.SaturdaySubmit)
}

func (s *Server) Healthz(c *echo.Context) error {
	return c.NoContent(http.StatusOK)
}

func (s *Server) Index(c *echo.Context) error {
	t := TemplateData{TurnstileSiteKey: s.config.TurnstileSiteKey}
	if s.saturdayDisco != nil {
		t.Saturday = s.saturdayDisco.TemplateData()
	}
	if s.lunchtimeDisco != nil {
		t.Lunchtime = s.lunchtimeDisco.TemplateData()
	}
	return c.Render(http.StatusOK, "index", t)
}

func (s *Server) IncomingSaturdayEmail(c *echo.Context) error {
	data, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.NoContent(http.StatusInternalServerError)
	}
	email, err := mail.ParseIncomingEmail(s.db, data, s.logOutput)
	if err != nil {
		s.e.Logger.Error("failed to parse incoming email", "error", err.Error())
		return c.String(http.StatusInternalServerError, err.Error())
	}

	s.saturdayDisco.HandleIncomingEmail(email)
	return c.NoContent(http.StatusOK)
}

func (s *Server) IncomingLunchtimeEmail(c *echo.Context) error {
	data, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.NoContent(http.StatusInternalServerError)
	}
	email, err := mail.ParseIncomingEmail(s.db, data, s.logOutput)
	if err != nil {
		s.e.Logger.Error("failed to parse incoming email", "error", err.Error())
		return c.String(http.StatusInternalServerError, err.Error())
	}
	s.lunchtimeDisco.HandleIncomingEmail(email)
	return c.NoContent(http.StatusOK)
}

func (s *Server) Lunchtime(c *echo.Context) error {
	data := s.lunchtimeDisco.TemplateData()
	guid := c.Param("guid")
	if guid == data.GUID {
		return c.Render(http.StatusOK, "lunchtime_player", TemplateData{
			Lunchtime: data,
		})
	} else if guid == data.BossGUID {
		return c.Render(http.StatusOK, "lunchtime_boss", TemplateData{
			Lunchtime: data,
		})
	}
	return c.String(http.StatusNotFound, "not found - check your inbox for the latest game link")
}

func (s *Server) LunchtimeSubmit(c *echo.Context) error {
	data := s.lunchtimeDisco.TemplateData()
	guid := c.Param("guid")
	if guid == data.GUID {
		var participant lunchtimedisco.LunchtimeParticipant
		if err := c.Bind(&participant); err != nil {
			return c.String(http.StatusBadRequest, err.Error())
		}
		s.lunchtimeDisco.HandleParticipant(participant)
		return c.NoContent(http.StatusOK)
	} else if guid == data.BossGUID {
		var command lunchtimedisco.Command
		if err := c.Bind(&command); err != nil {
			return c.String(http.StatusBadRequest, err.Error())
		}
		s.lunchtimeDisco.HandleCommand(command)
		return c.NoContent(http.StatusOK)
	}
	return c.String(http.StatusNotFound, "not found - check your inbox for the latest game link")
}

func (s *Server) Saturday(c *echo.Context) error {
	data := s.saturdayDisco.TemplateData()
	if c.Param("guid") != data.BossGUID {
		return c.String(http.StatusNotFound, "not found - check your inbox for the latest link")
	}
	return c.Render(http.StatusOK, "saturday_boss", TemplateData{
		Saturday: data,
	})
}

func (s *Server) SaturdaySubmit(c *echo.Context) error {
	if c.Param("guid") != s.saturdayDisco.TemplateData().BossGUID {
		return c.String(http.StatusNotFound, "not found - check your inbox for the latest link")
	}
	var command saturdaydisco.DashboardCommand
	if err := c.Bind(&command); err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	if err := s.saturdayDisco.HandleDashboardCommand(command); err != nil {
		return c.String(http.StatusConflict, err.Error())
	}
	return c.JSONBlob(http.StatusOK, []byte(s.saturdayDisco.TemplateData().JSONForBoss()))
}
