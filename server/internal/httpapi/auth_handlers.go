package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kesry-mobile/snow-english/server/internal/auth"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const maxDisplayNameRunes = 64

type registerRequest struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type authResponse struct {
	Token string     `json:"token"`
	User  model.User `json:"user"`
}

type patchMeRequest struct {
	DisplayName *string `json:"displayName"`
	DailyGoal   *int    `json:"dailyGoal"`
}

type meStats struct {
	Streak       int `json:"streak"`
	TotalLearned int `json:"totalLearned"`
	DueToday     int `json:"dueToday"`
}

type meResponse struct {
	model.User
	Stats meStats `json:"stats"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	username := strings.TrimSpace(req.Username)
	if !auth.ValidUsername(username) {
		s.badRequest(w, "用户名需为 3–32 位字母、数字或下划线")
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		s.badRequest(w, "密码长度需为 8–128 位")
		return
	}
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = username
	}
	if utf8.RuneCountInString(displayName) > maxDisplayNameRunes {
		s.badRequest(w, "显示名称不能超过 64 个字符")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	user, err := s.store.CreateUser(r.Context(), username, hash, displayName)
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, codeUsernameTaken, "用户名已被占用")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.writeAuthResponse(w, r, http.StatusCreated, user)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		s.badRequest(w, "用户名和密码不能为空")
		return
	}
	user, err := s.store.GetUserByUsername(r.Context(), username)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, codeInvalidCredentials, "用户名或密码错误")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !auth.CheckPassword(user.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, codeInvalidCredentials, "用户名或密码错误")
		return
	}
	s.writeAuthResponse(w, r, http.StatusOK, user)
}

func (s *Server) writeAuthResponse(w http.ResponseWriter, r *http.Request, status int, user model.User) {
	token, err := auth.IssueToken([]byte(s.cfg.JWTSecret), s.cfg.JWTTTL, user.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, status, authResponse{Token: token, User: user})
}

func (s *Server) handleGetMe(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.writeUserError(w, r, err)
		return
	}
	dates, err := s.store.CheckinDates(r.Context(), user.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	streak, _ := computeStreaks(dates, time.Now().UTC())
	counts, err := s.store.CountProgress(r.Context(), user.ID, model.Now())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, meResponse{
		User: user,
		Stats: meStats{
			Streak:       streak,
			TotalLearned: counts.Total,
			DueToday:     counts.Due,
		},
	})
}

func (s *Server) handlePatchMe(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.writeUserError(w, r, err)
		return
	}
	var req patchMeRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	var displayName *string
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if name == "" || utf8.RuneCountInString(name) > maxDisplayNameRunes {
			s.badRequest(w, "显示名称需为 1–64 个字符")
			return
		}
		displayName = &name
	}
	if req.DailyGoal != nil {
		if *req.DailyGoal < model.MinDailyGoal || *req.DailyGoal > model.MaxDailyGoal {
			s.badRequest(w, "每日目标需在 5–500 之间")
			return
		}
	}
	updated, err := s.store.UpdateUser(r.Context(), user.ID, displayName, req.DailyGoal)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
