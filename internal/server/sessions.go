package server

import (
	"crypto/sha256"
	"sun-appbox/internal/library"
	"sun-appbox/internal/model"
	"sun-appbox/internal/repository"
	"time"
)

const sessionTTL = 12 * time.Hour

type sessionDB struct{ *repository.Database }

func openSessions(root string) (*sessionDB, error) {
	return connectSessions(root, "")
}
func connectSessions(root, dsn string) (*sessionDB, error) {
	open := library.OpenDatabase
	if dsn != "" {
		open = func(dir string) (*repository.Database, error) { return library.OpenMySQL(dir, dsn) }
	}
	db, err := open(root)
	if err != nil {
		return nil, err
	}
	if _, err = db.Exec("DELETE FROM sessions WHERE expires_at<=?", time.Now().Unix()); err != nil {
		db.Close()
		return nil, err
	}
	return &sessionDB{db}, nil
}

type digest = [sha256.Size]byte

func tokenHash(s string) digest { return sha256.Sum256([]byte(s)) }

func (db *sessionDB) issue(now time.Time) (string, *session, error) {
	sid := token()
	hash := tokenHash(sid)
	s := &session{token(), now.Add(sessionTTL), map[string]string{}}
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
