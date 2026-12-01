package ds

import "time"

const (
	DatingDraft     = "draft"
	DatingSubmitted = "submitted"
	DatingApproved  = "approved"
	DatingRejected  = "rejected"
	DatingDeleted   = "deleted"
	RoleModerator   = "moderator"
)

type EventDating struct {
	ID           uint               `gorm:"primaryKey" json:"id"`
	CreatorID    uint               `gorm:"not null;uniqueIndex:idx_event_dating_draft,where:status = 'draft'" json:"-"`
	Creator      User               `gorm:"constraint:OnDelete:RESTRICT" json:"-"`
	ModeratorID  *uint              `json:"-"`
	Moderator    *User              `gorm:"constraint:OnDelete:RESTRICT" json:"-"`
	EventName    string             `gorm:"size:200;not null;default:''" json:"event_name"`
	Chronicle    string             `gorm:"type:text;not null;default:''" json:"chronicle"`
	Status       string             `gorm:"size:16;not null;uniqueIndex:idx_event_dating_draft,where:status = 'draft'" json:"status"`
	CreatedAt    time.Time          `json:"created_at"`
	SubmittedAt  *time.Time         `gorm:"index" json:"submitted_at"`
	ReviewedAt   *time.Time         `json:"reviewed_at"`
	EarliestYear *int               `json:"earliest_year"`
	LatestYear   *int               `json:"latest_year"`
	Mentions     []DignitaryMention `gorm:"foreignKey:EventDatingID" json:"-"`
}

type DignitaryMention struct {
	EventDatingID    uint           `gorm:"primaryKey;autoIncrement:false"`
	EventDating      EventDating    `gorm:"constraint:OnDelete:RESTRICT"`
	DignitarieListID uint           `gorm:"primaryKey;autoIncrement:false"`
	DignitarieList   DignitarieList `gorm:"constraint:OnDelete:RESTRICT"`
	YearOffset       int            `gorm:"not null;default:0"`
}
