package models_test

import (
	"testing"

	"github.com/user/vidya-pathsala/internal/database"
	_ "github.com/user/vidya-pathsala/internal/models"
)

func TestModelsRegistered(t *testing.T) {
	models := database.GetRegisteredModels()
	if len(models) < 11 {
		t.Fatalf("expected at least 11 registered models, got %d", len(models))
	}
}
