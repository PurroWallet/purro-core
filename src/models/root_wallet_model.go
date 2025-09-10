package models

// RootWallet represents the master wallet that funds trading wallets
type RootWallet struct {
	ID                  string  `gorm:"primaryKey;type:uuid;default:gen_random_uuid()" json:"id"`
	Address             string  `gorm:"type:varchar(42);unique;not null;index" json:"address"`
	EncryptedPrivateKey string  `gorm:"type:text;not null" json:"-"` // Never expose in JSON
	Balance             float64 `gorm:"type:decimal(20,8);default:0" json:"balance"`
	TotalFunded         float64 `gorm:"type:decimal(20,8);default:0" json:"total_funded"` // Total amount sent to trading wallets
	IsActive            bool    `gorm:"default:true" json:"is_active"`
	LastUpdated         int64   `gorm:"autoUpdateTime:milli" json:"last_updated"`
	CreatedAt           int64   `gorm:"autoCreateTime:milli" json:"created_at"`
}

func (RootWallet) TableName() string {
	return "root_wallet"
}
