package services

const (
	FillStrategyBalanced   = "balanced"
	FillStrategySequential = "sequential"

	DefaultFillStrategy = FillStrategyBalanced
	AvoidFrontBack      = true

	PlanStatusGenerated = "generated"
	PlanStatusPublished = "published"
)

// SeatingConfig holds configurable parameters for the allocation algorithm.
type SeatingConfig struct {
	FillStrategy    string `json:"fill_strategy"`    // "balanced" | "sequential"
	AvoidFrontBack  bool   `json:"avoid_front_back"` // also check front/back neighbors for same-class conflict
	AlternateSingle bool   `json:"alternate_single"` // skip alternate columns for single class if capacity permits
}

// DefaultSeatingConfig returns the default seating configuration.
func DefaultSeatingConfig() SeatingConfig {
	return SeatingConfig{
		FillStrategy:    DefaultFillStrategy,
		AvoidFrontBack:  AvoidFrontBack,
		AlternateSingle: true,
	}
}
