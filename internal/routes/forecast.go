package routes

import (
	"reflect"
	"unsafe"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterForecastRoutes registers Grade Forecaster (What-If GPA Simulator) endpoints.
//
// Endpoints:
// GET  /api/forecast          - Get current GPA and marks breakdown
// POST /api/forecast/simulate - Run what-if GPA simulation scenarios with expected marks
// GET  /api/forecast/target   - Calculate required final exam marks for target GPA
// GET  /api/forecast/students - Search students for picker dropdown (admin/teacher only)
// GET  /forecast              - HTML view for Grade Forecaster
func RegisterForecastRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	repo := services.NewGORMForecastRepository(db)
	svc := services.NewForecastService(repo)
	handler := handlers.NewForecastHandler(svc)

	// API endpoints (under /api with AuthRequired)
	rg.GET("/forecast", handler.GetForecast)
	rg.POST("/forecast/simulate", handler.Simulate)
	rg.GET("/forecast/target", handler.RequiredMarksForTarget)
	rg.GET("/forecast/students", handler.GetStudents)

	// Web page endpoint GET /forecast
	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/forecast", handler.ServeForecastPage)
	}
}

// getEngine safely extracts the root *gin.Engine from a *gin.RouterGroup.
func getEngine(rg *gin.RouterGroup) *gin.Engine {
	val := reflect.ValueOf(rg).Elem()
	f := val.FieldByName("engine")
	if !f.IsValid() {
		return nil
	}
	return reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem().Interface().(*gin.Engine)
}
