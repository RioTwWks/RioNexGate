package db

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"rionexgate/internal/models"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type DB struct {
	*gorm.DB
}

func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	gdb, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return &DB{gdb}, nil
}

func (d *DB) AutoMigrate() error {
	if err := d.migrateLegacyEmailColumns(); err != nil {
		return err
	}
	if err := d.DB.AutoMigrate(
		&models.User{},
		&models.Traffic{},
		&models.Node{},
		&models.Device{},
		&models.Invite{},
		&models.ClientStatsReport{},
		&models.WireGuardPeer{},
		&models.UserExit{},
	); err != nil {
		return err
	}
	if err := d.BackfillSubscriptionTokens(); err != nil {
		return err
	}
	return d.BackfillUserExits()
}

// migrateLegacyEmailColumns renames the legacy users.email column to
// telegram_username (preserving data) and drops the obsolete user_exits.email
// routing column. The Xray client routing key now lives in the per-exit UUID.
func (d *DB) migrateLegacyEmailColumns() error {
	m := d.Migrator()
	if m.HasTable(&models.User{}) && m.HasColumn(&models.User{}, "email") && !m.HasColumn(&models.User{}, "telegram_username") {
		if err := m.RenameColumn(&models.User{}, "email", "telegram_username"); err != nil {
			return err
		}
	}
	if m.HasTable(&models.UserExit{}) && m.HasColumn(&models.UserExit{}, "email") {
		if err := m.DropColumn(&models.UserExit{}, "email"); err != nil {
			return err
		}
	}
	return nil
}

func (d *DB) SeedDefaultNode() error {
	var count int64
	d.Model(&models.Node{}).Count(&count)
	if count > 0 {
		return nil
	}
	return d.Create(&models.Node{
		Name:     "default",
		Address:  "127.0.0.1",
		Port:     443,
		Active:   true,
		Role:     models.NodeRoleEntry,
		Protocol: "vless",
		Priority: 100,
	}).Error
}

func (d *DB) ListUsers() ([]models.User, error) {
	var users []models.User
	err := d.Order("created_at desc").Find(&users).Error
	return users, err
}

func (d *DB) GetUser(id uint) (*models.User, error) {
	var user models.User
	err := d.First(&user, id).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (d *DB) GetUserByUUID(uuidStr string) (*models.User, error) {
	var user models.User
	err := d.Where("uuid = ?", uuidStr).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

type CreateUserInput struct {
	TelegramUsername string
	TelegramID       *int64
	TrafficGB        int64
	ExpireDays       int
}

func (d *DB) CreateUser(in CreateUserInput) (*models.User, error) {
	username := strings.TrimSpace(strings.TrimPrefix(in.TelegramUsername, "@"))
	if username == "" {
		return nil, errors.New("telegram username is required")
	}
	expires := time.Now().AddDate(0, 0, in.ExpireDays)
	if in.ExpireDays <= 0 {
		expires = time.Now().AddDate(0, 0, 30)
	}
	user := &models.User{
		UUID:             uuid.New().String(),
		TelegramUsername: username,
		TelegramID:       in.TelegramID,
		TrafficGB:        in.TrafficGB,
		ExpiresAt:        expires,
		Active:           true,
	}
	subToken, err := generateToken(32)
	if err != nil {
		return nil, err
	}
	user.SubscriptionToken = subToken
	if err := d.Create(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

type UpdateUserInput struct {
	TelegramUsername *string
	TelegramID       *int64
	TrafficGB        *int64
	ExpiresAt        *time.Time
	Active           *bool
	EntryNodeID      *uint
	ExitNodeID       *uint
	ClearChain       bool
}

func (d *DB) UpdateUser(id uint, in UpdateUserInput) (*models.User, error) {
	user, err := d.GetUser(id)
	if err != nil {
		return nil, err
	}
	updates := map[string]interface{}{}
	if in.TelegramUsername != nil {
		username := strings.TrimSpace(strings.TrimPrefix(*in.TelegramUsername, "@"))
		if username == "" {
			return nil, errors.New("telegram username is required")
		}
		updates["telegram_username"] = username
	}
	if in.TelegramID != nil {
		updates["telegram_id"] = *in.TelegramID
	}
	if in.TrafficGB != nil {
		updates["traffic_gb"] = *in.TrafficGB
	}
	if in.ExpiresAt != nil {
		updates["expires_at"] = *in.ExpiresAt
	}
	if in.Active != nil {
		updates["active"] = *in.Active
	}
	if in.ClearChain {
		updates["entry_node_id"] = nil
		updates["exit_node_id"] = nil
	} else {
		if in.EntryNodeID != nil {
			updates["entry_node_id"] = *in.EntryNodeID
		}
		if in.ExitNodeID != nil {
			updates["exit_node_id"] = *in.ExitNodeID
		}
	}
	if len(updates) > 0 {
		if err := d.Model(user).Updates(updates).Error; err != nil {
			return nil, err
		}
	}
	if in.ClearChain {
		_ = d.ClearUserExits(id)
	} else if in.ExitNodeID != nil {
		// Keep junction table in sync when a single exit_node_id is set via legacy API.
		if _, err := d.SetUserExits(id, []uint{*in.ExitNodeID}); err != nil {
			return nil, err
		}
	}
	return d.GetUser(id)
}

func (d *DB) DeleteUser(id uint) error {
	return d.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&models.Traffic{}).Error; err != nil {
			return err
		}
		var devices []models.Device
		if err := tx.Where("user_id = ?", id).Find(&devices).Error; err != nil {
			return err
		}
		for _, dev := range devices {
			if err := tx.Where("device_token = ?", dev.Token).Delete(&models.ClientStatsReport{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("user_id = ?", id).Delete(&models.Device{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&models.WireGuardPeer{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&models.UserExit{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.User{}, id).Error
	})
}

func (d *DB) ListActiveUsers() ([]models.User, error) {
	var users []models.User
	now := time.Now()
	// Include users with zero/null expires_at (no expiry) or future expiry.
	err := d.Where("active = ? AND (expires_at IS NULL OR expires_at <= ? OR expires_at > ?)",
		true, time.Time{}, now).Find(&users).Error
	if err != nil {
		return nil, err
	}
	out := users[:0]
	for _, u := range users {
		if !u.IsQuotaExceeded() {
			out = append(out, u)
		}
	}
	return out, nil
}

func (d *DB) UpdateUserUsedBytes(id uint, usedBytes int64) error {
	return d.Model(&models.User{}).Where("id = ?", id).Update("used_bytes", usedBytes).Error
}

// TouchUserLastActive marks the user as recently using the proxy (any client type).
func (d *DB) TouchUserLastActive(id uint) error {
	now := time.Now()
	return d.Model(&models.User{}).Where("id = ?", id).Update("last_active_at", now).Error
}

// CountActiveClients returns panel users with proxy activity since the given time
// (Xray/subscription traffic or RioNexTunnel device activity).
func (d *DB) CountActiveClients(since time.Time) (int64, error) {
	var count int64
	err := d.Raw(`
		SELECT COUNT(*) FROM (
			SELECT id AS uid FROM users
			WHERE last_active_at IS NOT NULL AND last_active_at >= ?
			UNION
			SELECT user_id AS uid FROM devices
			WHERE last_seen_at IS NOT NULL AND last_seen_at >= ?
			UNION
			SELECT d.user_id AS uid FROM devices d
			INNER JOIN client_stats_reports r ON r.device_token = d.token
			WHERE r.reported_at >= ?
		)
	`, since, since, since).Scan(&count).Error
	return count, err
}

func (d *DB) SetUserActive(id uint, active bool) error {
	return d.Model(&models.User{}).Where("id = ?", id).Update("active", active).Error
}

func (d *DB) RecordTraffic(userID uint, up, down int64) error {
	return d.Create(&models.Traffic{
		UserID:     userID,
		BytesUp:    up,
		BytesDown:  down,
		RecordedAt: time.Now(),
	}).Error
}

func (d *DB) TotalUsedBytes() (int64, error) {
	var total int64
	err := d.Model(&models.User{}).Select("COALESCE(SUM(used_bytes), 0)").Scan(&total).Error
	return total, err
}

func (d *DB) TrafficHistory(since time.Time) ([]models.Traffic, error) {
	var records []models.Traffic
	err := d.Where("recorded_at >= ?", since).Order("recorded_at asc").Find(&records).Error
	return records, err
}

func (d *DB) UserTrafficHistory(userID uint, since time.Time) ([]models.Traffic, error) {
	var records []models.Traffic
	err := d.Where("user_id = ? AND recorded_at >= ?", userID, since).Order("recorded_at asc").Find(&records).Error
	return records, err
}
