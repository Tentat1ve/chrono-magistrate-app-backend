package ds

// User — пользователь (создатель услуг)
type User struct {
	ID           uint   `gorm:"primaryKey"`
	Login        string `gorm:"type:varchar(50);not null;uniqueIndex"`
	PasswordHash string `gorm:"type:varchar(60);not null;default:''"`
	Role         string `gorm:"size:16;not null;default:creator"`
}
