package server

import (
	"crypto/sha256"
	"path/filepath"
	"sun-appbox/internal/config"
	"sun-appbox/internal/library"
	"sun-appbox/internal/model"
	"sun-appbox/internal/repository"
	"time"
)

type sessionDB struct {
	*repository.Database
	ttl time.Duration
}

func openSessions(root string) (*sessionDB, error) {
	var cfg config.Config
	cfg.Storage.DataDir = root
	cfg.Database.Driver = "sqlite"
	cfg.Database.SQLitePath = filepath.Join(root, "auth.sqlite")
	cfg.Auth.SessionHours = config.DefaultSessionHours
	return connectSessions(cfg)
}
func connectSessions(cfg config.Config) (*sessionDB, error) {
	var db *repository.Database
	var err error
	if cfg.Database.Driver == "mysql" {
		db, err = library.OpenMySQL(cfg.Storage.DataDir, cfg.Database.MySQLDSN)
	} else {
		db, err = library.OpenDatabaseFile(cfg.Storage.DataDir, cfg.Database.SQLitePath)
	}
	if err != nil {
		return nil, err
	}
	if _, err = db.Exec("DELETE FROM sessions WHERE expires_at<=?", time.Now().Unix()); err != nil {
		db.Close()
		return nil, err
	}
	return &sessionDB{db, time.Duration(cfg.Auth.SessionHours) * time.Hour}, nil
}

type digest = [sha256.Size]byte

func tokenHash(s string) digest { return sha256.Sum256([]byte(s)) }

func (db *sessionDB) issue(now time.Time) (string, *session, error) {
	sid := token()
	hash := tokenHash(sid)
	s := &session{token(), now.Add(db.ttl), map[string]string{}}
	err := db.Issue(model.Session{TokenHash: hash[:], CSRF: s.csrf, CreatedAt: now.Unix(), ExpiresAt: s.expires.Unix()})
	if err != nil {
		return "", nil, err
	}
	return sid, s, nil
}

func (db *sessionDB) lookup(hash digest) (*session, error) {
	row, err := db.Session(hash[:])
	if err != nil || row == nil {
		return nil, err
	}
	if row.ExpiresAt <= time.Now().Unix() || len(row.CSRF) != 64 {
		return nil, db.revoke(hash)
	}
	return &session{row.CSRF, time.Unix(row.ExpiresAt, 0), nil}, nil
}
func (db *sessionDB) revoke(hash digest) error { return db.Revoke(hash[:]) }

// renewalInterval bounds how often an active session writes to the database.
// Since every issue/renew sets expires_at = now + ttl, comparing the remaining
// lifetime against this interval makes renewal stateless and restart-safe.
func (db *sessionDB) renewalInterval() time.Duration {
	interval := db.ttl / 2
	if interval > time.Minute {
		interval = time.Minute
	}
	if interval < time.Second {
		interval = time.Second
	}
	return interval
}

// renew slides the session expiry forward for active users without changing the
// schema. It returns the effective expiry timestamp, or 0 if the session was
// revoked or expired before the update.
func (db *sessionDB) renew(hash digest, expires int64, now time.Time) (int64, error) {
	if expires <= now.Unix() {
		return 0, nil
	}
	if expires > now.Unix()+int64(db.ttl.Seconds())-int64(db.renewalInterval().Seconds()) {
		return expires, nil
	}
	next := now.Add(db.ttl).Unix()
	ok, err := db.Renew(hash[:], now.Unix(), next)
	if err != nil || !ok {
		return 0, err
	}
	return next, nil
}
