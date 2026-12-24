package httpapi

import (
	"errors"
	"net/http"
	"strings"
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

type registerResponse struct {
	Token   string     `json:"token,omitempty"`
	Pending bool       `json:"pending,omitempty"`
	User    model.User `json:"user"`
}

type patchMeRequest struct {
	DisplayName *string `json:"displayName"`
	DailyGoal   *int    `json:"dailyGoal"`
}

// changePasswordRequest is the body of POST /auth/change-password.
type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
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
	mode, err := s.store.GetRegistrationMode(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if mode == model.RegistrationClosed {
		writeError(w, http.StatusForbidden, codeRegistrationClosed, "注册已关闭，请联系管理员")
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
	status := model.StatusActive
	if mode == model.RegistrationApproval {
		status = model.StatusPending
	}
	user, err := s.store.CreateUserWithOptions(r.Context(), store.NewUser{
		Username:     username,
		PasswordHash: hash,
		DisplayName:  displayName,
		Role:         model.RoleUser,
		Status:       status,
		DailyGoal:    model.DefaultDailyGoal,
	})
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, codeUsernameTaken, "用户名已被占用")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if status == model.StatusPending {
		writeJSON(w, http.StatusCreated, registerResponse{Pending: true, User: user})
		return
	}
	token, err := auth.IssueToken([]byte(s.cfg.JWTSecret), s.cfg.JWTTTL, user.ID, user.TokenVersion)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, registerResponse{Token: token, User: user})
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
	switch user.Status {
	case model.StatusPending:
		writeError(w, http.StatusForbidden, codeAccountPending, "账号待管理员审核")
		return
	case model.StatusDisabled:
		writeError(w, http.StatusForbidden, codeAccountDisabled, "账号已被禁用")
		return
	}
	s.writeAuthResponse(w, r, http.StatusOK, user)
}

func (s *Server) writeAuthResponse(w http.ResponseWriter, r *http.Request, status int, user model.User) {
	// The token carries the user's current token_version so it stops working
	// as soon as the password changes.
	token, err := auth.IssueToken([]byte(s.cfg.JWTSecret), s.cfg.JWTTTL, user.ID, user.TokenVersion)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, status, authResponse{Token: token, User: user})
}

// handleChangePassword lets a signed-in user replace their own password. The
// existing tokens (including the one used for this request) are invalidated
// and a fresh token for the new password is returned.
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.writeUserError(w, r, err)
		return
	}
	var req changePasswordRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	if err := auth.ValidatePassword(req.NewPassword); err != nil {
		s.badRequest(w, "密码长度需为 8–128 位")
		return
	}
	// A wrong current password must not be a 401: clients log the user out on
	// 401, and the existing token is still perfectly valid.
	if !auth.CheckPassword(user.PasswordHash, req.CurrentPassword) {
		writeError(w, http.StatusBadRequest, codeInvalidCurrentPassword, "当前密码不正确")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	updated, err := s.store.UpdateUserPassword(r.Context(), user.ID, hash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.writeUserError(w, r, errUnauthorized)
			return
		}
		s.internalError(w, r, err)
		return
	}
	s.writeAuthResponse(w, r, http.StatusOK, updated)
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
	streak, _ := computeStreaks(dates, clientNow(r))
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
