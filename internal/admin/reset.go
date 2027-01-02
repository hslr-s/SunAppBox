// Package admin implements offline administrator maintenance commands.
package admin

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	mysqldriver "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
	"sun-appbox/internal/config"
)

const bcryptCost = 12 // matches internal/server/auth.go

// ResetPassword changes the password of the existing administrator (id=1) and
// revokes all login sessions in one transaction. It never creates a database or
// account, never accepts a plaintext password as an argument, and never logs it.
func ResetPassword(cfg config.Config, in io.Reader, out io.Writer) error {
	fmt.Fprintln(out, "重置管理员密码前请先停止在线服务，否则可能导致会话状态不一致。")
	fmt.Fprint(out, "确认已停止服务并继续？[y/N] ")
	reader := bufio.NewReader(in)
	answer, err := readLine(reader)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(answer), "y") && !strings.EqualFold(strings.TrimSpace(answer), "yes") {
		return errors.New("已取消，管理员密码未修改")
	}
	password, err := readSecret(reader, in, out, "新密码: ")
	if err != nil {
		return err
	}
	confirm, err := readSecret(reader, in, out, "确认新密码: ")
	if err != nil {
		return err
	}
	if password != confirm {
		return errors.New("两次输入的密码不一致")
	}
	if !validPassword(password) {
		return errors.New("密码至少 3 个字符，最多 72 字节")
	}
	db, err := openExisting(cfg)
	if err != nil {
		return err
	}
	defer db.Close()

	var id int
	var user, hash string
	err = db.QueryRow("SELECT id, user, hash FROM admins WHERE id = 1").Scan(&id, &user, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("未找到管理员账号，未创建新实例")
	}
	if err != nil {
		return fmt.Errorf("读取管理员账号失败: %w", err)
	}
	if hash == "" || user == "" {
		return errors.New("管理员账号数据无效")
	}
	next, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec("UPDATE admins SET hash = ? WHERE id = 1 AND hash = ?", string(next), hash)
	if err != nil {
		return fmt.Errorf("更新管理员密码失败: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return errors.New("管理员账号已被修改，请重试")
	}
	if _, err := tx.Exec("DELETE FROM sessions"); err != nil {
		return fmt.Errorf("撤销登录会话失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	fmt.Fprintln(out, "管理员密码已重置，所有旧登录会话已失效。")
	return nil
}

func validPassword(password string) bool {
	return len(password) <= 72 && utf8.RuneCountInString(password) >= 3
}

func readLine(reader *bufio.Reader) (string, error) {
	return reader.ReadString('\n')
}

func readSecret(reader *bufio.Reader, in io.Reader, out io.Writer, prompt string) (string, error) {
	fmt.Fprint(out, prompt)
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		data, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(out)
		return string(data), err
	}
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// openExisting opens the configured database without creating files, schemas or
// running migrations. A missing database or table is reported as an error.
func openExisting(cfg config.Config) (*sql.DB, error) {
	if cfg.Database.Driver == "mysql" {
		dsn, err := mysqldriver.ParseDSN(cfg.Database.MySQLDSN)
		if err != nil || dsn.DBName == "" {
			return nil, errors.New("invalid database.mysql configuration")
		}
		dsn.Timeout = 5 * time.Second
		connector, err := mysqldriver.NewConnector(dsn)
		if err != nil {
			return nil, errors.New("invalid database.mysql configuration")
		}
		db := sql.OpenDB(connector)
		db.SetMaxOpenConns(1)
		if err := db.Ping(); err != nil {
			db.Close()
			return nil, errors.New("MySQL connection failed")
		}
		return db, nil
	}
	path := cfg.Database.SQLitePath
	if path == "" {
		return nil, errors.New("invalid database.sqlite.path")
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("database not found: %s (no new instance created)", path)
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "mode=rw&_pragma=busy_timeout(1500)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
