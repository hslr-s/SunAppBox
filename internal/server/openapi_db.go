package server

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sun-appbox/internal/library"
	"sun-appbox/internal/model"
)

const (
	scopeCreate        = "app:create"
	scopeUpdate        = "app:update"
	scopeRead          = "app:read"
	scopePackage       = "app:package:update"
	scopeNetwork       = "app:network:configure"
	scopeCompatibility = "app:compatibility:configure"
	scopeDelete        = "app:delete"
	scopeIconUpload    = "icon:upload"
)

var validScopes = map[string]bool{
	scopeCreate:        true,
	scopeUpdate:        true,
	scopeRead:          true,
	scopePackage:       true,
	scopeNetwork:       true,
	scopeCompatibility: true,
	scopeDelete:        true,
	scopeIconUpload:    true,
}

const (
	idempotencyTTL      = 24 * time.Hour
	inProgressMaxAge    = 5 * time.Minute
	iconRetention       = 24 * time.Hour
	defaultTokenTTLDays = 30
	maxTokenTTLDays     = 365
)

type tokenInfo struct {
	ID          string
	PrincipalID string
	Scopes      []string
	ExpiresAt   int64
}

type adminToken struct {
	ID        string   `json:"id"`
	Scopes    []string `json:"scopes"`
	CreatedAt int64    `json:"createdAt"`
	ExpiresAt int64    `json:"expiresAt"`
	RevokedAt int64    `json:"revokedAt,omitempty"`
}

type adminPrincipal struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	CreatedAt int64        `json:"createdAt"`
	Tokens    []adminToken `json:"tokens"`
}

type idempotentResult struct {
	StatusCode int
	Body       []byte
}

type iconRecord struct {
	ID          string
	PrincipalID string
	Digest      [32]byte
	Width       int
	Height      int
	CreatedAt   int64
	RetainedAt  int64
}

type openapiDB struct{ *sessionDB }

func initOpenAPI(db *sessionDB) (*openapiDB, error) {
	o := &openapiDB{db}
	return o, o.reconcile(time.Now())
}

// Reconcile unfinished idempotency slots left by a previous process. Their
// temporary directories are removed at mount; the slots are cleared so clients
// may retry safely with the original key and payload.
func (o *openapiDB) reconcile(now time.Time) error {
	_, err := o.Exec("DELETE FROM api_idempotency WHERE expires_at<=? OR (status='in_progress' AND created_at<?)", now.Unix(), now.Add(-inProgressMaxAge).Unix())
	return err
}

func (o *openapiDB) createPrincipal(name string, scopes []string, ttlDays int) (adminPrincipal, string, error) {
	id, err := library.NewID()
	if err != nil {
		return adminPrincipal{}, "", err
	}
	now := time.Now().Unix()
	tokenRow, secret, err := makeToken(id, scopes, ttlDays, now)
	if err != nil {
		return adminPrincipal{}, "", err
	}
	if err = o.AddPrincipal(model.APIPrincipal{ID: id, Name: name, CreatedAt: now}, tokenRow); err != nil {
		return adminPrincipal{}, "", err
	}
	tokenID := tokenRow.ID
	principal := adminPrincipal{ID: id, Name: name, CreatedAt: now, Tokens: []adminToken{{ID: tokenID, Scopes: scopes, CreatedAt: now, ExpiresAt: now + int64(ttlDays)*86400}}}
	return principal, tokenID + "." + secret, nil
}

func (o *openapiDB) issueToken(principalID string, scopes []string, ttlDays int) (string, string, error) {
	row, secret, err := makeToken(principalID, scopes, ttlDays, time.Now().Unix())
	if err != nil {
		return "", "", err
	}
	if err = o.AddToken(row); err != nil {
		return "", "", err
	}
	return row.ID, secret, nil
}

func makeToken(principalID string, scopes []string, ttlDays int, now int64) (model.APIToken, string, error) {
	id, err := library.NewID()
	if err != nil {
		return model.APIToken{}, "", err
	}
	secret := token()
	hash := tokenHash(secret)
	raw, _ := json.Marshal(scopes)
	return model.APIToken{ID: id, PrincipalID: principalID, SecretHash: hash[:], Scopes: string(raw), CreatedAt: now, ExpiresAt: now + int64(ttlDays)*86400}, secret, nil
}

func (o *openapiDB) listPrincipals() ([]adminPrincipal, error) {
	rows, err := o.Query("SELECT id,name,created_at FROM api_principals ORDER BY created_at,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []adminPrincipal{}
	for rows.Next() {
		var p adminPrincipal
		if err := rows.Scan(&p.ID, &p.Name, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.Tokens = []adminToken{}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		trows, err := o.Query("SELECT id,scopes,created_at,expires_at,revoked_at FROM api_tokens WHERE principal_id=? ORDER BY created_at,id", out[i].ID)
		if err != nil {
			return nil, err
		}
		for trows.Next() {
			var t adminToken
			var scopes string
			var revoked sql.NullInt64
			if err := trows.Scan(&t.ID, &scopes, &t.CreatedAt, &t.ExpiresAt, &revoked); err != nil {
				trows.Close()
				return nil, err
			}
			_ = json.Unmarshal([]byte(scopes), &t.Scopes)
			if t.Scopes == nil {
				t.Scopes = []string{}
			}
			if revoked.Valid {
				t.RevokedAt = revoked.Int64
			}
			out[i].Tokens = append(out[i].Tokens, t)
		}
		err = trows.Err()
		trows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (o *openapiDB) revokeToken(id string) error {
	res, err := o.Exec("UPDATE api_tokens SET revoked_at=? WHERE id=? AND revoked_at IS NULL", time.Now().Unix(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return sql.ErrNoRows
	}
	return nil
}

func (o *openapiDB) rotateToken(id string) (string, error) {
	tx, err := o.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var principalID, scopes string
	var revoked sql.NullInt64
	err = tx.QueryRow("SELECT principal_id,scopes,revoked_at FROM api_tokens WHERE id=?", id).Scan(&principalID, &scopes, &revoked)
	if err != nil || revoked.Valid {
		return "", sql.ErrNoRows
	}
	newID, err := library.NewID()
	if err != nil {
		return "", err
	}
	secret := token()
	hash := tokenHash(secret)
	now := time.Now().Unix()
	result, err := tx.Exec("UPDATE api_tokens SET revoked_at=? WHERE id=? AND revoked_at IS NULL", now, id)
	if err != nil {
		return "", err
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return "", sql.ErrNoRows
	}
	if _, err = tx.Exec("INSERT INTO api_tokens(id,principal_id,secret_hash,scopes,created_at,expires_at) VALUES(?,?,?,?,?,?)", newID, principalID, hash[:], scopes, now, now+int64(defaultTokenTTLDays)*86400); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return newID + "." + secret, nil
}

func (o *openapiDB) deletePrincipal(id string) error {
	tx, err := o.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM api_tokens WHERE principal_id=?", id); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM api_idempotency WHERE principal_id=?", id); err != nil {
		return err
	}
	res, err := tx.Exec("DELETE FROM api_principals WHERE id=?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (o *openapiDB) lookupToken(raw string) (*tokenInfo, error) {
	id, secret, ok := strings.Cut(raw, ".")
	if !ok || len(id) != 36 || len(secret) != 64 {
		return nil, nil
	}
	var principalID, scopes string
	var hashBlob []byte
	var expires, revoked sql.NullInt64
	err := o.QueryRow("SELECT principal_id,secret_hash,scopes,expires_at,revoked_at FROM api_tokens WHERE id=?", id).Scan(&principalID, &hashBlob, &scopes, &expires, &revoked)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	want := tokenHash(secret)
	if len(hashBlob) != 32 || subtle.ConstantTimeCompare(hashBlob, want[:]) != 1 {
		return nil, nil
	}
	if revoked.Valid || expires.Int64 <= time.Now().Unix() {
		return nil, nil
	}
	var exists int
	if err := o.QueryRow("SELECT 1 FROM api_principals WHERE id=?", principalID).Scan(&exists); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	info := &tokenInfo{ID: id, PrincipalID: principalID, ExpiresAt: expires.Int64}
	if err := json.Unmarshal([]byte(scopes), &info.Scopes); err != nil {
		return nil, err
	}
	return info, nil
}

func (o *openapiDB) hasScope(info *tokenInfo, scope string) bool {
	for _, s := range info.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// beginIdempotency returns a non-nil result when a prior successful attempt
// should be replayed; otherwise it atomically reserves the key or reports a
// conflict.
func (o *openapiDB) beginIdempotency(principalID, method, path, key string, fingerprint [32]byte, now time.Time) (*idempotentResult, string, error) {
	tx, err := o.Begin()
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()
	var status string
	var got, body []byte
	var code int
	var created, expires int64
	err = tx.QueryRow("SELECT status,fingerprint,status_code,response,created_at,expires_at FROM api_idempotency WHERE principal_id=? AND method=? AND path=? AND request_key=?", principalID, method, path, key).Scan(&status, &got, &code, &body, &created, &expires)
	if err == nil {
		var want [32]byte
		if len(got) != 32 {
			return nil, "", errors.New("invalid idempotency fingerprint")
		}
		copy(want[:], got)
		if subtle.ConstantTimeCompare(want[:], fingerprint[:]) != 1 {
			return nil, "KEY_CONFLICT", nil
		}
		if expires <= now.Unix() {
			if _, err = tx.Exec("DELETE FROM api_idempotency WHERE principal_id=? AND method=? AND path=? AND request_key=?", principalID, method, path, key); err != nil {
				return nil, "", err
			}
		} else if status == "in_progress" {
			if created < now.Add(-inProgressMaxAge).Unix() {
				if _, err = tx.Exec("DELETE FROM api_idempotency WHERE principal_id=? AND method=? AND path=? AND request_key=?", principalID, method, path, key); err != nil {
					return nil, "", err
				}
			} else {
				return nil, "IN_PROGRESS", nil
			}
		} else {
			return &idempotentResult{StatusCode: code, Body: body}, "REPLAY", nil
		}
	} else if err != sql.ErrNoRows {
		return nil, "", err
	}
	_, err = tx.Exec("INSERT INTO api_idempotency(principal_id,method,path,request_key,fingerprint,status,created_at,expires_at) VALUES(?,?,?,?,?,'in_progress',?,?)", principalID, method, path, key, fingerprint[:], now.Unix(), now.Add(idempotencyTTL).Unix())
	if err != nil {
		if o.Duplicate(err) {
			return nil, "IN_PROGRESS", nil
		}
		return nil, "", err
	}
	return nil, "", tx.Commit()
}

func (o *openapiDB) completeIdempotency(principalID, method, path, key string, code int, body []byte, resourceID string) error {
	var response any
	if len(body) > 0 {
		response = string(body)
	}
	result, err := o.Exec("UPDATE api_idempotency SET status='succeeded',status_code=?,response=?,resource_id=? WHERE principal_id=? AND method=? AND path=? AND request_key=? AND status='in_progress'", code, response, resourceID, principalID, method, path, key)
	if err == nil {
		if n, e := result.RowsAffected(); e != nil || n != 1 {
			return sql.ErrNoRows
		}
	}
	return err
}

func (o *openapiDB) abortIdempotency(principalID, method, path, key string) error {
	_, err := o.Exec("DELETE FROM api_idempotency WHERE principal_id=? AND method=? AND path=? AND request_key=?", principalID, method, path, key)
	return err
}

func (o *openapiDB) findIcon(principalID string, digest [32]byte) (iconRecord, error) {
	var rec iconRecord
	var raw string
	err := o.QueryRow("SELECT icon_id,principal_id,digest,width,height,created_at,retained_at FROM api_icons WHERE principal_id=? AND digest=?", principalID, digest[:]).Scan(&rec.ID, &rec.PrincipalID, &raw, &rec.Width, &rec.Height, &rec.CreatedAt, &rec.RetainedAt)
	if err == sql.ErrNoRows {
		return iconRecord{}, nil
	}
	if err != nil {
		return iconRecord{}, err
	}
	copy(rec.Digest[:], []byte(raw))
	return rec, nil
}

func (o *openapiDB) saveIcon(rec iconRecord) error {
	return o.AddIcon(model.APIIcon{IconID: rec.ID, PrincipalID: rec.PrincipalID, Digest: rec.Digest[:], Width: rec.Width, Height: rec.Height, CreatedAt: rec.CreatedAt, RetainedAt: rec.RetainedAt})
}

func (o *openapiDB) touchIcon(principalID, iconID string, now int64) error {
	_, err := o.Exec("UPDATE api_icons SET retained_at=? WHERE icon_id=? AND principal_id=?", now, iconID, principalID)
	return err
}

func (o *openapiDB) icons() ([]iconRecord, error) {
	rows, err := o.Query("SELECT icon_id,principal_id,digest,width,height,created_at,retained_at FROM api_icons")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []iconRecord{}
	for rows.Next() {
		var rec iconRecord
		var raw string
		if err := rows.Scan(&rec.ID, &rec.PrincipalID, &raw, &rec.Width, &rec.Height, &rec.CreatedAt, &rec.RetainedAt); err != nil {
			return nil, err
		}
		copy(rec.Digest[:], []byte(raw))
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (o *openapiDB) deleteIcon(iconID string) error {
	_, err := o.Exec("DELETE FROM api_icons WHERE icon_id=?", iconID)
	return err
}

// gcIcons removes unreferenced icons older than 24 hours. Callers hold h.Lock
// so catalog references cannot change between check and deletion.
func (h *host) gcIcons(now int64) error {
	icons, err := h.api.db.icons()
	if err != nil {
		return err
	}
	for _, rec := range icons {
		if rec.RetainedAt >= now-int64(iconRetention.Seconds()) {
			continue
		}
		referenced := false
		for _, a := range h.store.Apps {
			if a.IconID == rec.ID {
				referenced = true
				break
			}
		}
		if referenced {
			continue
		}
		if err := h.api.db.deleteIcon(rec.ID); err != nil {
			return err
		}
		os.Remove(filepath.Join(h.store.Root, "icons", rec.ID+".png"))
	}
	return nil
}
