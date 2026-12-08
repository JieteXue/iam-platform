package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

func startCSV(w http.ResponseWriter, filename string) *csv.Writer {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM for Excel
	return csv.NewWriter(w)
}

// csvSafe neutralises spreadsheet formula injection: a cell that starts with
// = + - @ (or tab/CR) would otherwise execute when the CSV opens in Excel.
func csvSafe(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

func csvTime(t time.Time) string { return t.Format("2006-01-02 15:04:05") }
func csvPtrTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return csvTime(*t)
}

func (s *Server) exportGroups(w http.ResponseWriter, r *http.Request) {
	platformID, err := queryUUID(r, "platform_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "platform_id must be a UUID")
		return
	}
	items, err := s.store.ExportGroups(r.Context(), r.URL.Query().Get("group_type"), platformID, r.URL.Query().Get("q"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cw := startCSV(w, "iam-groups-"+time.Now().Format("20060102-150405")+".csv")
	defer cw.Flush()
	_ = cw.Write([]string{"code", "name", "group_type", "platform", "description", "status"})
	for _, g := range items {
		_ = cw.Write([]string{csvSafe(g.Code), csvSafe(g.Name), g.GroupType, csvSafe(g.PlatformName), csvSafe(g.Description), g.Status})
	}
}

func (s *Server) exportGroupMembers(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	items, err := s.store.ExportGroupMembers(r.Context(), id, r.URL.Query().Get("q"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cw := startCSV(w, "iam-group-members-"+id.String()[:8]+"-"+time.Now().Format("20060102-150405")+".csv")
	defer cw.Flush()
	_ = cw.Write([]string{"username", "display_name", "email", "status", "joined_at", "expires_at"})
	for _, m := range items {
		_ = cw.Write([]string{csvSafe(m.Username), csvSafe(m.DisplayName), csvSafe(m.Email), m.Status, csvTime(m.JoinedAt), csvPtrTime(m.ExpiresAt)})
	}
}

func (s *Server) exportUsers(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ExportUsers(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("status"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cw := startCSV(w, "iam-users-"+time.Now().Format("20060102-150405")+".csv")
	defer cw.Flush()
	_ = cw.Write([]string{"username", "display_name", "email", "employee_id", "status", "created_at"})
	for _, u := range items {
		_ = cw.Write([]string{csvSafe(u.Username), csvSafe(u.DisplayName), csvSafe(u.Email), csvSafe(u.EmployeeID), u.Status, csvTime(u.CreatedAt)})
	}
}

func (s *Server) exportAuditLogs(w http.ResponseWriter, r *http.Request) {
	filter, err := auditFilterFrom(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", "from/to must be RFC3339 timestamps")
		return
	}
	max, _ := strconv.Atoi(r.URL.Query().Get("max"))
	items, err := s.store.ExportAuditLogs(r.Context(), filter, max)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !queryIsSane(w, r) {
		return
	}
	cw := startCSV(w, "iam-audit-logs-"+time.Now().Format("20060102-150405")+".csv")
	defer cw.Flush()
	_ = cw.Write([]string{"id", "created_at", "actor", "action", "subject_type", "subject_id", "detail"})
	for _, a := range items {
		detail, _ := json.Marshal(a.Detail)
		subject := ""
		if a.SubjectID != nil {
			subject = a.SubjectID.String()
		}
		_ = cw.Write([]string{strconv.FormatInt(a.ID, 10), csvTime(a.CreatedAt), csvSafe(a.Actor), a.Action, a.SubjectType, subject, csvSafe(string(detail))})
	}
}
