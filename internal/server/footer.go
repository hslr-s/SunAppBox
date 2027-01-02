package server

import (
	"encoding/json"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/library"
)

type footerConfig struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

func (h *host) getFooter(c *gin.Context) {
	row, err := h.db.Footer()
	if err != nil {
		dbFailure(c)
		return
	}
	c.JSON(200, footerConfig{Text: row.Label, URL: row.LinkURL})
}

func (h *host) putFooter(c *gin.Context) {
	var body struct {
		Text *string `json:"text"`
		URL  *string `json:"url"`
	}
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || body.Text == nil || body.URL == nil || decoder.Decode(new(any)) != io.EOF {
		fail(c, 400, "footerInvalid", "请检查页脚文字或链接")
		return
	}
	in := footerConfig{Text: strings.TrimSpace(*body.Text), URL: strings.TrimSpace(*body.URL)}
	if utf8.RuneCountInString(in.Text) > 160 || strings.ContainsAny(in.Text, "\u2028\u2029") ||
		strings.IndexFunc(in.Text, unicode.IsControl) >= 0 ||
		(in.URL != "" && (in.Text == "" || len(in.URL) > 2048 || library.SiteHost(in.URL) == "")) {
		fail(c, 400, "footerInvalid", "请检查页脚文字或链接")
		return
	}
	if err := h.db.SetFooter(in.Text, in.URL); err != nil {
		dbFailure(c)
		return
	}
	c.JSON(200, in)
}
