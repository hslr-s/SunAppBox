package model

// Existing table names and column types are part of the upgrade contract.
// Constraints and indexes live in the numbered schema migrations.
type Session struct {
	TokenHash            []byte `gorm:"primaryKey"`
	CSRF                 string
	CreatedAt, ExpiresAt int64
}
type Workspace struct {
	ID, Version int64
	Name        string
	NameKey     string
	Layout      string
}
type EmbedSettings struct {
	ID      int
	Enabled bool
	Origins string
}
type FooterSettings struct {
	ID      int `gorm:"primaryKey;autoIncrement:false"`
	Label   string
	LinkURL string
}
type APIPrincipal struct {
	ID, Name  string
	CreatedAt int64
}
type APIToken struct {
	ID, PrincipalID      string
	SecretHash           []byte
	Scopes               string
	CreatedAt, ExpiresAt int64
	RevokedAt            *int64
}
type APIIdempotency struct {
	PrincipalID          string `gorm:"primaryKey"`
	Method               string `gorm:"primaryKey"`
	Path                 string `gorm:"primaryKey"`
	RequestKey           string `gorm:"primaryKey"`
	Fingerprint          []byte
	Status               string
	StatusCode           int
	Response             *string
	ResourceID           *string
	CreatedAt, ExpiresAt int64
}

func (APIIdempotency) TableName() string { return "api_idempotency" }

type APIIcon struct {
	IconID                string `gorm:"primaryKey"`
	PrincipalID           string
	Digest                []byte
	Width, Height         int
	CreatedAt, RetainedAt int64
}

type PanelSettings struct {
	ID          int `gorm:"primaryKey;autoIncrement:false"`
	InstallKey  string
	APIOrigin   string
	PanelOrigin string
	BoxOrigin   string
	AccessToken string `json:"-"`
}
