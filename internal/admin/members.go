package admin

import (
	"net/http"
	"strconv"
)

func (s *Server) handleMembershipEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "只接受 GET")
		return
	}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		var err error
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 || page > 1000000 {
			writeError(w, http.StatusBadRequest, "页码不正确")
			return
		}
	}
	const pageSize = 50
	rows, total, err := s.st.ListMembershipEvents(page, pageSize)
	if err != nil {
		s.log.Error("membership list failed", "error", err)
		writeError(w, http.StatusInternalServerError, "读取入退群记录失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows, "total": total, "page": page, "page_size": pageSize})
}
