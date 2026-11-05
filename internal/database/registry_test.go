package database

import (
	"testing"
)

type DummyModel struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:100"`
}

func TestRegisterModel(t *testing.T) {
	initialCount := len(registered)
	RegisterModel(&DummyModel{})
	if len(registered) != initialCount+1 {
		t.Fatalf("expected registered count to increase by 1, got %d (was %d)", len(registered), initialCount)
	}
}
