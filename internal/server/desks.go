package server

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"strconv"
	"strings"
	"sun-appbox/internal/model"
	"unicode"
	"unicode/utf8"
)

type layout struct {
	IDs    []string
	Max    string
	Single bool
	Grid   struct {
		X, Y  int
		Stack bool
		X2    int `json:",omitempty"`
		Y2    int `json:",omitempty"`
	}
	Columns struct {
		Enabled bool
		Widths  map[string][]float64
	}
}
type desk struct {
	ID      int64
	Version int64
	Name    string
	Layout  layout
	Missing bool
}

func (h *host) validLayout(l layout) bool {
	if l.IDs == nil || len(l.IDs) > 32 || l.Grid.X < 1 || l.Grid.X > 99 || l.Grid.Y < 1 || l.Grid.Y > 99 || l.Columns.Widths == nil {
		return false
	}
	// Only one split can be staggered. Zero means aligned (legacy grid).
	g := l.Grid
	if g.X2 < 0 || g.X2 > 99 || g.Y2 < 0 || g.Y2 > 99 || (g.X2 != 0 && g.Y2 != 0) {
		return false
	}
	seen := map[string]bool{}
	for _, id := range l.IDs {
		if _, ok := h.store.Apps[id]; !ok || seen[id] {
			return false
		}
		seen[id] = true
	}
	for k, values := range l.Columns.Widths {
		if len(values) < 2 || len(values) > 32 || strconv.Itoa(len(values)) != k {
			return false
		}
		for _, v := range values {
			if v < 1 || v > 100000 {
				return false
			}
		}
	}
	return l.Max == "" || seen[l.Max]
}
func (h *host) desks(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	rows, err := h.db.Workspaces()
	if err != nil {
		dbFailure(c)
		return
	}

	out := []desk{}
	for _, row := range rows {
		d := desk{ID: row.ID, Version: row.Version, Name: row.Name}
		if json.Unmarshal([]byte(row.Layout), &d.Layout) != nil {
			dbFailure(c)
			return
		}
		// A catalog uninstall must not turn a saved ID into a runtime URL.
		ids := []string{}
		for _, id := range d.Layout.IDs {
			if _, ok := h.store.Apps[id]; ok {
				ids = append(ids, id)
			} else {
				d.Missing = true
			}
		}
		d.Layout.Max = "" // Zoom belongs to the current view only.
		d.Layout.IDs = ids
		out = append(out, d)
	}
	c.JSON(200, out)
}

func (h *host) writeDesk(c *gin.Context) {
	var d desk
	if c.ShouldBindJSON(&d) != nil {
		fail(c, 400, "badDesk", "工作台参数无效")
		return
	}
	d.Name = strings.TrimSpace(d.Name)
	h.Lock()
	defer h.Unlock()
	if c.Request.Method != "DELETE" {
		if d.Name == "" || utf8.RuneCountInString(d.Name) > 48 || strings.IndexFunc(d.Name, unicode.IsControl) >= 0 || !h.validLayout(d.Layout) {
			fail(c, 400, "badDesk", "工作台参数无效")
			return
		}
		d.Layout.Max = ""
		taken, err := h.db.NameTaken(d.ID, d.Name)
		if err != nil {
			dbFailure(c)
			return
		}
		if taken {
			fail(c, 409, "badDesk", "名称已存在")
			return
		}
	}
	// Preserve Max in the wire format for old clients, omit it from storage.
	data, err := json.Marshal(struct {
		layout
		Max string `json:",omitempty"`
	}{layout: d.Layout})
	if err != nil {
		dbFailure(c)
		return
	}
	if c.Request.Method == "POST" {
		if d.ID != 0 || d.Version != 0 {
			fail(c, 400, "badDesk", "新建参数无效")
			return
		}
		d.ID, err = h.db.CreateWorkspace(d.Name, data)
		if err != nil {
			dbFailure(c)
			return
		}
	} else {
		changed, err := h.db.ChangeWorkspace(model.Workspace{ID: d.ID, Version: d.Version, Name: d.Name, Layout: string(data)}, c.Request.Method == "DELETE")
		if err != nil {
			dbFailure(c)
			return
		}
		if !changed {
			fail(c, 409, "deskConflict", "版本已变化")
			return
		}
		if c.Request.Method == "DELETE" {
			c.Status(204)
			return
		}
	}
	d.Version++
	d.Missing = false
	c.JSON(200, d)
}
