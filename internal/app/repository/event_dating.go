package repository

import (
	"context"
	"errors"
	"time"

	"awesomeProject/internal/app/ds"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrDatingState     = errors.New("операция недоступна для текущего статуса")
	ErrDatingRequired  = errors.New("укажите название события, источник и хотя бы одного сановника")
	ErrDatingNoOverlap = errors.New("периоды пребывания в должности не пересекаются")
)

func (r *Repository) EventDatingCart(ctx context.Context, creatorID uint) (*uint, int, error) {
	var cart struct {
		ID    uint
		Count int
	}
	result := r.db.WithContext(ctx).Table("event_datings").
		Select("event_datings.id, count(dignitary_mentions.dignitarie_list_id) AS count").
		Joins("left join dignitary_mentions on dignitary_mentions.event_dating_id = event_datings.id").
		Where("creator_id = ? AND status = ?", creatorID, ds.DatingDraft).Group("event_datings.id").Scan(&cart)
	if cart.ID == 0 {
		return nil, 0, result.Error
	}
	return &cart.ID, cart.Count, result.Error
}

func (r *Repository) AddDignitaryMention(ctx context.Context, creatorID, dignitaryID uint) (uint, error) {
	var dating ds.EventDating
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user ds.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&user, creatorID).Error; err != nil {
			return wrapNotFound(err)
		}
		var dignitary ds.DignitarieList
		if err := tx.Where("status = ?", ds.StatusPublished).First(&dignitary, dignitaryID).Error; err != nil {
			return wrapNotFound(err)
		}
		dating = ds.EventDating{CreatorID: creatorID, Status: ds.DatingDraft}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("creator_id = ? AND status = ?", creatorID, ds.DatingDraft).FirstOrCreate(&dating).Error; err != nil {
			return err
		}
		mention := ds.DignitaryMention{EventDatingID: dating.ID, DignitarieListID: dignitaryID}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&mention).Error
	})
	return dating.ID, err
}

func (r *Repository) GetEventDating(ctx context.Context, user ds.User, id uint) (ds.EventDating, error) {
	var dating ds.EventDating
	query := r.db.WithContext(ctx).Where("status <> ?", ds.DatingDeleted)
	if user.Role != ds.RoleModerator {
		query = query.Where("creator_id = ?", user.ID)
	} else {
		query = query.Where("creator_id = ? OR status <> ?", user.ID, ds.DatingDraft)
	}
	err := query.Preload("Creator").Preload("Moderator").Preload("Mentions", func(db *gorm.DB) *gorm.DB {
		return db.Order("dignitarie_list_id")
	}).Preload("Mentions.DignitarieList").First(&dating, id).Error
	return dating, wrapNotFound(err)
}

func (r *Repository) ListEventDatings(ctx context.Context, user ds.User, from, until *time.Time, status string) ([]ds.EventDating, error) {
	query := r.db.WithContext(ctx).Where("status IN ?", []string{ds.DatingSubmitted, ds.DatingApproved, ds.DatingRejected})
	if user.Role != ds.RoleModerator {
		query = query.Where("creator_id = ?", user.ID)
	}
	if from != nil {
		query = query.Where("submitted_at >= ?", *from)
	}
	if until != nil {
		query = query.Where("submitted_at < ?", *until)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	var datings []ds.EventDating
	err := query.Preload("Creator").Preload("Moderator").Order("submitted_at DESC, id DESC").Find(&datings).Error
	return datings, err
}

func (r *Repository) editEventDating(ctx context.Context, creatorID, id uint, edit func(*gorm.DB, ds.EventDating) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var dating ds.EventDating
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("creator_id = ? AND status <> ?", creatorID, ds.DatingDeleted).First(&dating, id).Error
		if err != nil {
			return wrapNotFound(err)
		}
		if dating.Status != ds.DatingDraft {
			return ErrDatingState
		}
		return edit(tx, dating)
	})
}

func (r *Repository) UpdateEventDating(ctx context.Context, creatorID, id uint, name, chronicle string) error {
	return r.editEventDating(ctx, creatorID, id, func(tx *gorm.DB, dating ds.EventDating) error {
		return tx.Model(&dating).Updates(map[string]any{"event_name": name, "chronicle": chronicle}).Error
	})
}

func (r *Repository) DeleteEventDating(ctx context.Context, creatorID, id uint) error {
	return r.editEventDating(ctx, creatorID, id, func(tx *gorm.DB, dating ds.EventDating) error {
		return tx.Model(&dating).Update("status", ds.DatingDeleted).Error
	})
}

func (r *Repository) ChangeDignitaryMention(ctx context.Context, creatorID, id, dignitaryID uint, offset *int) error {
	return r.editEventDating(ctx, creatorID, id, func(tx *gorm.DB, dating ds.EventDating) error {
		query := tx.Where("event_dating_id = ? AND dignitarie_list_id = ?", dating.ID, dignitaryID)
		var result *gorm.DB
		if offset == nil {
			result = query.Delete(&ds.DignitaryMention{})
		} else {
			result = query.Model(&ds.DignitaryMention{}).Update("year_offset", *offset)
		}
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *Repository) SubmitEventDating(ctx context.Context, creatorID, id uint) error {
	return r.editEventDating(ctx, creatorID, id, func(tx *gorm.DB, dating ds.EventDating) error {
		var mentions []ds.DignitaryMention
		if err := tx.Where("event_dating_id = ?", dating.ID).Preload("DignitarieList").Find(&mentions).Error; err != nil {
			return err
		}
		if dating.EventName == "" || dating.Chronicle == "" || len(mentions) == 0 {
			return ErrDatingRequired
		}
		var start, end time.Time
		for _, mention := range mentions {
			d := mention.DignitarieList
			if d.StartDate == nil || d.EndDate == nil || d.Status != ds.StatusPublished {
				return ErrDatingRequired
			}
			left := d.StartDate.AddDate(mention.YearOffset, 0, 0)
			right := d.EndDate.AddDate(mention.YearOffset, 0, 0)
			if start.IsZero() || left.After(start) {
				start = left
			}
			if end.IsZero() || right.Before(end) {
				end = right
			}
		}
		if start.After(end) {
			return ErrDatingNoOverlap
		}
		return tx.Model(&dating).Updates(map[string]any{
			"status": ds.DatingSubmitted, "submitted_at": time.Now(),
			"earliest_year": start.Year(), "latest_year": end.Year(),
		}).Error
	})
}

func (r *Repository) ReviewEventDating(ctx context.Context, moderatorID, id uint, status string) error {
	result := r.db.WithContext(ctx).Model(&ds.EventDating{}).Where("id = ? AND status = ?", id, ds.DatingSubmitted).
		Updates(map[string]any{"status": status, "moderator_id": moderatorID, "reviewed_at": time.Now()})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrDatingState
	}
	return nil
}
