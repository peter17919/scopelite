package api

import "net/http"

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ov, err := s.st.GetOverview()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取总览数据失败")
		return
	}
	writeJSON(w, http.StatusOK, ov)
}
