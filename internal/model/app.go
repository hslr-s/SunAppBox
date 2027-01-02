package model

type Admin struct {
	ID         int `gorm:"primaryKey;autoIncrement:false" json:"-"`
	User, Hash string
}
type App struct {
	FramePermissions *string `gorm:"type:text" json:"-"`
	NetworkPolicy    string  `gorm:"type:text" json:",omitempty"`
	AppID            *string `gorm:"column:app_id" json:",omitempty"`
	Version          string  `json:",omitempty"`
	PackageSource    string  `json:",omitempty"`
	Revision         string  `json:",omitempty"`
	CompatibleLocal  bool    `json:",omitempty"`

	AddedOrder     int64 `json:",omitempty"`
	ID             string
	Kind           string
	OwnerID        string `json:",omitempty"`
	IconID         string `json:",omitempty"`
	TrustConfirmed bool   `json:",omitempty"`
	Compatible     bool   `json:",omitempty"`
	Website        string `json:",omitempty"`
	Name           string
	Icon           string
	Description    string
	Entry          string
	Warning        bool
}
