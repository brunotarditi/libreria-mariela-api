package repositories

import (
	"errors"
	"libreria/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type NotificationRepository interface {
	FindAll(userID *uint, unreadOnly bool, limit int) ([]models.Notification, error)
	CountUnread(userID *uint) (int64, error)
	FindByID(id uint) (models.Notification, error)
	MarkAsRead(id uint, userID *uint) error
	MarkAllAsRead(userID *uint) (int64, error)
	Delete(id uint, userID *uint) error
	DeleteAll(userID *uint) (int64, error)
	Create(notification *models.Notification) error
	ExistsUnreadByRoute(route string) (bool, error)
	ExistsWelcome(userID uint) (bool, error)
}

type notificationRepository struct {
	db *gorm.DB
}

var errNotificationUserIDRequired = errors.New("user ID required")

func NewNotificationRepository(db *gorm.DB) NotificationRepository {
	return &notificationRepository{db: db}
}

func (r *notificationRepository) FindAll(userID *uint, unreadOnly bool, limit int) ([]models.Notification, error) {
	var notifications []models.Notification
	query := r.db.Table("notifications AS n")
	if userID != nil {
		query = query.
			Select("n.id, n.user_id, n.title, n.message, n.type, n.icon, n.route, CASE WHEN n.user_id IS NULL THEN COALESCE(nus.is_read, n.is_read) ELSE n.is_read END AS is_read, n.created_at, n.updated_at").
			Joins("LEFT JOIN notification_user_states AS nus ON nus.notification_id = n.id AND nus.user_id = ?", *userID).
			Where("(n.user_id IS NULL AND COALESCE(nus.is_deleted, false) = false) OR n.user_id = ?", *userID)
		if unreadOnly {
			query = query.Where("((n.user_id IS NULL AND COALESCE(nus.is_read, n.is_read) = false) OR (n.user_id = ? AND n.is_read = false))", *userID)
		}
	} else {
		query = query.Select("n.*").Where("n.user_id IS NULL")
		if unreadOnly {
			query = query.Where("n.is_read = ?", false)
		}
	}

	query = query.Order("n.created_at DESC")

	if limit <= 0 || limit > 100 {
		limit = 20
	}
	query = query.Limit(limit)

	err := query.Find(&notifications).Error
	return notifications, err
}

func (r *notificationRepository) CountUnread(userID *uint) (int64, error) {
	var count int64
	query := r.db.Table("notifications AS n")
	if userID != nil {
		query = query.
			Joins("LEFT JOIN notification_user_states AS nus ON nus.notification_id = n.id AND nus.user_id = ?", *userID).
			Where("(n.user_id IS NULL AND COALESCE(nus.is_deleted, false) = false AND COALESCE(nus.is_read, n.is_read) = false) OR (n.user_id = ? AND n.is_read = false)", *userID)
	} else {
		query = query.Where("n.user_id IS NULL AND n.is_read = ?", false)
	}

	err := query.Count(&count).Error
	return count, err
}

func (r *notificationRepository) FindByID(id uint) (models.Notification, error) {
	var notification models.Notification
	err := r.db.First(&notification, id).Error
	return notification, err
}

func (r *notificationRepository) MarkAsRead(id uint, userID *uint) error {
	if userID == nil {
		return errNotificationUserIDRequired
	}

	result := r.db.Model(&models.Notification{}).
		Where("id = ? AND user_id = ?", id, *userID).
		Update("is_read", true)
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}

	var globalCount int64
	if err := r.db.Model(&models.Notification{}).Where("id = ? AND user_id IS NULL", id).Count(&globalCount).Error; err != nil {
		return err
	}
	if globalCount == 0 {
		return nil
	}

	return r.upsertUserState(models.NotificationUserState{
		NotificationID: id,
		UserID:         *userID,
		IsRead:         true,
	}, "is_read")
}

func (r *notificationRepository) MarkAllAsRead(userID *uint) (int64, error) {
	if userID == nil {
		return 0, errNotificationUserIDRequired
	}

	var updated int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		personalResult := tx.Model(&models.Notification{}).
			Where("user_id = ? AND is_read = ?", *userID, false).
			Update("is_read", true)
		if personalResult.Error != nil {
			return personalResult.Error
		}
		updated = personalResult.RowsAffected

		var globalIDs []uint
		err := tx.Table("notifications AS n").
			Select("n.id").
			Joins("LEFT JOIN notification_user_states AS nus ON nus.notification_id = n.id AND nus.user_id = ?", *userID).
			Where("n.user_id IS NULL AND COALESCE(nus.is_read, n.is_read) = false AND COALESCE(nus.is_deleted, false) = false").
			Pluck("n.id", &globalIDs).Error
		if err != nil {
			return err
		}
		if len(globalIDs) == 0 {
			return nil
		}

		states := make([]models.NotificationUserState, 0, len(globalIDs))
		for _, notificationID := range globalIDs {
			states = append(states, models.NotificationUserState{
				NotificationID: notificationID,
				UserID:         *userID,
				IsRead:         true,
			})
		}
		if err := tx.Clauses(userStateConflict("is_read")).Create(&states).Error; err != nil {
			return err
		}
		updated += int64(len(globalIDs))
		return nil
	})
	return updated, err
}

func (r *notificationRepository) Delete(id uint, userID *uint) error {
	if userID == nil {
		return errNotificationUserIDRequired
	}

	result := r.db.Where("id = ? AND user_id = ?", id, *userID).Delete(&models.Notification{})
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}

	var globalCount int64
	if err := r.db.Model(&models.Notification{}).Where("id = ? AND user_id IS NULL", id).Count(&globalCount).Error; err != nil {
		return err
	}
	if globalCount == 0 {
		return nil
	}

	return r.upsertUserState(models.NotificationUserState{
		NotificationID: id,
		UserID:         *userID,
		IsDeleted:      true,
	}, "is_deleted")
}

func (r *notificationRepository) DeleteAll(userID *uint) (int64, error) {
	if userID == nil {
		return 0, errNotificationUserIDRequired
	}
	res := r.db.Where("user_id = ?", *userID).Delete(&models.Notification{})
	return res.RowsAffected, res.Error
}

func (r *notificationRepository) upsertUserState(state models.NotificationUserState, updateColumn string) error {
	return r.db.Clauses(userStateConflict(updateColumn)).Create(&state).Error
}

func userStateConflict(updateColumn string) clause.OnConflict {
	return clause.OnConflict{
		Columns:   []clause.Column{{Name: "notification_id"}, {Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{updateColumn}),
	}
}

func (r *notificationRepository) Create(notification *models.Notification) error {
	return r.db.Create(notification).Error
}

func (r *notificationRepository) ExistsUnreadByRoute(route string) (bool, error) {
	var count int64
	err := r.db.Model(&models.Notification{}).
		Where("route = ? AND is_read = ?", route, false).
		Count(&count).Error
	return count > 0, err
}

func (r *notificationRepository) ExistsWelcome(userID uint) (bool, error) {
	var count int64
	err := r.db.Model(&models.Notification{}).
		Where("user_id = ? AND icon = 'store'", userID).
		Count(&count).Error
	return count > 0, err
}
