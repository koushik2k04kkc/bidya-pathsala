package database

import (
	"sync"

	"gorm.io/gorm"
)

var (
	mu         sync.Mutex
	registered []interface{}
)

// RegisterModel registers one or more models with the migration registry.
// Every model file calls database.RegisterModel(&X{}) in its init() function.
// This allows new features to declare models without modifying shared files.
func RegisterModel(m ...interface{}) {
	mu.Lock()
	defer mu.Unlock()
	registered = append(registered, m...)
}

// Migrate executes AutoMigrate on all registered models.
func Migrate(db *gorm.DB) error {
	mu.Lock()
	defer mu.Unlock()
	if len(registered) == 0 {
		return nil
	}
	return db.AutoMigrate(registered...)
}
