package admin

import (
	"net/http"
	"strconv"
)

func (s *Server) handleBindingCodes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		code, err := s.st.CreateBindingCode()
		if err != nil {
			s.log.Error("binding code creation failed", "error", err)
			writeError(w, http.StatusInternalServerError, "生成绑定码失败")
			return
		}
		s.log.Info("binding code created", "admin_id", s.session(r).adminID)
		writeJSON(w, http.StatusOK, map[string]any{"code": code, "valid_hours": 24})
	case http.MethodGet:
		page := 1
		if raw := r.URL.Query().Get("page"); raw != "" {
			var err error
			page, err = strconv.Atoi(raw)
			if err != nil || page < 1 || page > 1000000 {
				writeError(w, http.StatusBadRequest, "页码不正确")
				return
			}
		}
		codes, total, err := s.st.ListBindingCodes(page)
		if err != nil {
			s.log.Error("binding code list failed", "error", err)
			writeError(w, http.StatusInternalServerError, "读取绑定记录失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": codes, "total": total, "page": page, "page_size": 50})
	default:
		writeError(w, http.StatusMethodNotAllowed, "只接受 GET 或 POST")
	}
}
