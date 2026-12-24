package referral

import (
	"errors"
	"fmt"
	"time"
)

// Статусы приглашения.
const (
	StatusPending   = "pending"
	StatusActivated = "activated"
	StatusExpired   = "expired"
)

// Способ активации приглашения.
const (
	ActivatedByTraffic = "traffic"
)

// Роли получателя награды.
const (
	RoleInvitee = "invitee"
	RoleInviter = "inviter"
)

// Статусы начисления.
const (
	RewardPending = "pending"
	RewardApplied = "applied"
	RewardFailed  = "failed"
)

const (
	// DefaultInviteeDays сколько дней добавляется приглашённому по умолчанию.
	DefaultInviteeDays = 30
	// DefaultInviterDays сколько дней добавляется пригласившему по умолчанию.
	DefaultInviterDays = 90
)

var (
	ErrSelfInvite   = errors.New("нельзя пригласить самого себя")
	ErrUserNotFound = errors.New("пользователь не найден в панели")
)

// Referral связь пригласившего и приглашённого и состояние активации.
type Referral struct {
	InviteeID          int64
	InviterID          int64
	InviteeUsername    string
	InviteeName        string
	Status             string
	ActivatedBy        string
	ThresholdBytes     int64
	ActivationDeadline time.Time
	LastTrafficBytes   int64
	LastCheckedAt      time.Time
	RegisteredAt       time.Time
	ActivatedAt        time.Time
	LastError          string
	CreatedAt          time.Time
}

// Reward обязательство начислить дни получателю.
type Reward struct {
	ID             int64
	InviteeID      int64
	RecipientID    int64
	Role           string
	Days           int
	Status         string
	TargetExpireAt time.Time
	AppliedAt      time.Time
	Attempts       int
	NextAttemptAt  time.Time
	LastError      string
	CreatedAt      time.Time
}

// InviteeView строка списка приглашённых для экрана в Telegram.
type InviteeView struct {
	InviteeID    int64
	Username     string
	Name         string
	Status       string
	ActivatedAt  time.Time
	RewardStatus string
}

// Stats сводка по пригласившему.
type Stats struct {
	Total     int
	Activated int
	Days      int
}

// FormatMegabytes человекочитаемый порог для меню.
func FormatMegabytes(mb int64) string {
	switch {
	case mb >= 1024 && mb%1024 == 0:
		return fmt.Sprintf("%d ГБ", mb/1024)
	case mb >= 1024:
		return fmt.Sprintf("%.1f ГБ", float64(mb)/1024)
	default:
		return fmt.Sprintf("%d МБ", mb)
	}
}
