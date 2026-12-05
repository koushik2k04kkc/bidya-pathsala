package services

// BadgeDefinition describes an achievement badge in code along with rule metadata.
type BadgeDefinition struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Emoji       string `json:"emoji"`
	Description string `json:"description"`
	Rule        string `json:"rule"`
	Target      int    `json:"target,omitempty"`
}

const (
	BadgeStreak7      = "streak_7"
	BadgeStreak30     = "streak_30"
	BadgeStreak100    = "streak_100"
	BadgePerfectMonth = "perfect_month"
	BadgeEarlyBird    = "early_bird"
	BadgeTopImprover  = "top_improver"
	BadgeComeback     = "comeback"
)

// BadgeCatalog returns all ordered achievement badge definitions.
func BadgeCatalog() []BadgeDefinition {
	return []BadgeDefinition{
		{
			Code:        BadgeStreak7,
			Name:        "Week Warrior",
			Emoji:       "🔥",
			Description: "Attended 7 consecutive school days without an absence or missing day.",
			Rule:        "longest_streak >= 7",
			Target:      7,
		},
		{
			Code:        BadgeStreak30,
			Name:        "Monthly Momentum",
			Emoji:       "⚡",
			Description: "Built an unbroken 30-school-day attendance streak.",
			Rule:        "longest_streak >= 30",
			Target:      30,
		},
		{
			Code:        BadgeStreak100,
			Name:        "Century Scholar",
			Emoji:       "👑",
			Description: "Reached an extraordinary 100-school-day attendance streak.",
			Rule:        "longest_streak >= 100",
			Target:      100,
		},
		{
			Code:        BadgePerfectMonth,
			Name:        "Perfect Month",
			Emoji:       "🌟",
			Description: "Attended 100% of school days in a closed month (>= 15 school days).",
			Rule:        "all school days attended in closed month (>= 15 days)",
			Target:      15,
		},
		{
			Code:        BadgeEarlyBird,
			Name:        "Early Bird",
			Emoji:       "🐦",
			Description: "Scanned QR gate check-in before 08:00 AM on 10+ days in a month.",
			Rule:        ">= 10 QR arrivals before EARLY_BIRD_BEFORE in a month",
			Target:      10,
		},
		{
			Code:        BadgeTopImprover,
			Name:        "Top Improver",
			Emoji:       "🚀",
			Description: "Ranked top 3 in class percentage improvement between the last two completed exams.",
			Rule:        "top 3 class gain across last 2 exams (ties included, >0%)",
			Target:      1,
		},
		{
			Code:        BadgeComeback,
			Name:        "Comeback Kid",
			Emoji:       "💪",
			Description: "Lifted last-30-day attendance to >= 90% after < 75% in the prior 30 days.",
			Rule:        "recent 30d >= 90% after prior 30d < 75%",
			Target:      90,
		},
	}
}
