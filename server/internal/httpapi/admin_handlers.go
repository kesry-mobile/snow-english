package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kesry-mobile/snow-english/server/internal/auth"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	defaultAdminListLimit = 50
	maxAdminListLimit     = 200
)

// adminUserMu serialises admin mutations of user accounts (PATCH and DELETE
// /admin/users/{id}). Their last-admin protections count the remaining admins
// and then update the account in separate statements, so without serialisation
// two concurrent demotions (or deletions) could both pass the count check and
// leave the server without an active admin. The server is a single process, so
// a process-wide mutex is sufficient.
var adminUserMu sync.Mutex

// adminLimit parses the limit query parameter of admin list endpoints.
func adminLimit(r *http.Request) (int, error) {
	return parseLimit(trimmedQuery(r, "limit"), defaultAdminListLimit, maxAdminListLimit)
}

// adminCursor parses the optional id cursor of admin list endpoints.
func adminCursor(r *http.Request) (int64, error) {
	raw := trimmedQuery(r, "cursor")
	if raw == "" {
		return 0, nil
	}
	return decodeIDCursor(raw)
}

// adminIDQuery parses an optional positive integer query parameter (userId).
func adminIDQuery(r *http.Request, key string) (int64, error) {
	raw := trimmedQuery(r, key)
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid " + key)
	}
	return id, nil
}

type adminUsersListResponse struct {
	Items      []model.AdminUser `json:"items"`
	NextCursor string            `json:"nextCursor"`
}

type adminPassagesListResponse struct {
	Items      []model.AdminPassageSummary `json:"items"`
	NextCursor string                      `json:"nextCursor"`
}

type adminWordbookListResponse struct {
	Items      []model.AdminWordbookItem `json:"items"`
	NextCursor string                    `json:"nextCursor"`
}

type adminPacksResponse struct {
	Items []model.AdminPack `json:"items"`
}

type adminSettingsResponse struct {
	RegistrationMode string `json:"registrationMode"`
}

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	counts, err := s.store.OverviewCounts(ctx, time.Now().UTC().Format(model.DateLayout))
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	mode, err := s.store.GetRegistrationMode(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	contentVersion, _ := s.contentVersions(ctx)
	writeJSON(w, http.StatusOK, model.AdminOverview{
		Users: model.AdminUserCounts{
			Total:    counts.Users.Total,
			Active:   counts.Users.Active,
			Pending:  counts.Users.Pending,
			Disabled: counts.Users.Disabled,
			Admins:   counts.Users.Admins,
		},
		Content: model.AdminContentCounts{
			Packs:   counts.Packs,
			Words:   counts.Words,
			Grammar: counts.Grammar,
		},
		Submissions: model.AdminSubmissionCounts{
			Passages:  counts.Passages,
			Sentences: counts.Sentences,
			Wordbook:  counts.Wordbook,
		},
		Checkins: model.AdminCheckinCounts{
			Total: counts.CheckinsTotal,
			Today: counts.CheckinsToday,
		},
		RegistrationMode: mode,
		ServerVersion:    s.version,
		ContentVersion:   contentVersion,
	})
}

func (s *Server) handleAdminUsersList(w http.ResponseWriter, r *http.Request) {
	status := strings.ToLower(trimmedQuery(r, "status"))
	if status != "" && !model.ValidUserStatus(status) {
		s.badRequest(w, "无效的 status")
		return
	}
	limit, err := adminLimit(r)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	afterID, err := adminCursor(r)
	if err != nil {
		s.badRequest(w, "无效的 cursor")
		return
	}
	items, hasMore, err := s.store.ListAdminUsers(r.Context(), status, trimmedQuery(r, "q"), afterID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.AdminUser{}
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = encodeIDCursor(items[len(items)-1].ID)
	}
	writeJSON(w, http.StatusOK, adminUsersListResponse{Items: items, NextCursor: nextCursor})
}

type adminCreateUserRequest struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	DailyGoal   *int   `json:"dailyGoal"`
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var req adminCreateUserRequest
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
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role == "" {
		role = model.RoleUser
	}
	if !model.ValidRole(role) {
		s.badRequest(w, "role 只能是 user 或 admin")
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = model.StatusActive
	}
	if !model.ValidUserStatus(status) {
		s.badRequest(w, "status 只能是 active、pending 或 disabled")
		return
	}
	dailyGoal := model.DefaultDailyGoal
	if req.DailyGoal != nil {
		if *req.DailyGoal < model.MinDailyGoal || *req.DailyGoal > model.MaxDailyGoal {
			s.badRequest(w, "每日目标需在 5–500 之间")
			return
		}
		dailyGoal = *req.DailyGoal
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	user, err := s.store.CreateUserWithOptions(r.Context(), store.NewUser{
		Username:     username,
		PasswordHash: hash,
		DisplayName:  displayName,
		Role:         role,
		Status:       status,
		DailyGoal:    dailyGoal,
	})
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, codeUsernameTaken, "用户名已被占用")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	created, err := s.store.AdminUserByID(r.Context(), user.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

type adminPatchUserRequest struct {
	DisplayName *string `json:"displayName"`
	Role        *string `json:"role"`
	Status      *string `json:"status"`
	DailyGoal   *int    `json:"dailyGoal"`
	Password    *string `json:"password"`
}

func (s *Server) handleAdminPatchUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的用户 ID")
		return
	}
	var req adminPatchUserRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	upd := store.UserUpdate{}
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if name == "" || utf8.RuneCountInString(name) > maxDisplayNameRunes {
			s.badRequest(w, "显示名称需为 1–64 个字符")
			return
		}
		upd.DisplayName = &name
	}
	if req.Role != nil {
		role := strings.ToLower(strings.TrimSpace(*req.Role))
		if !model.ValidRole(role) {
			s.badRequest(w, "role 只能是 user 或 admin")
			return
		}
		upd.Role = &role
	}
	if req.Status != nil {
		status := strings.ToLower(strings.TrimSpace(*req.Status))
		if !model.ValidUserStatus(status) {
			s.badRequest(w, "status 只能是 active、pending 或 disabled")
			return
		}
		upd.Status = &status
	}
	if req.DailyGoal != nil {
		if *req.DailyGoal < model.MinDailyGoal || *req.DailyGoal > model.MaxDailyGoal {
			s.badRequest(w, "每日目标需在 5–500 之间")
			return
		}
		upd.DailyGoal = req.DailyGoal
	}
	if req.Password != nil {
		if err := auth.ValidatePassword(*req.Password); err != nil {
			s.badRequest(w, "密码长度需为 8–128 位")
			return
		}
		hash, err := auth.HashPassword(*req.Password)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		upd.PasswordHash = &hash
	}

	// Loading the target, the last-admin check and the update run under
	// adminUserMu so they cannot interleave with another admin mutation.
	adminUserMu.Lock()
	updated, ok := s.applyAdminUserUpdate(w, r, actor.ID, id, upd)
	adminUserMu.Unlock()
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// applyAdminUserUpdate loads the target account, enforces the last-admin and
// self-protection rules and applies upd, returning the updated admin view of
// the user. On failure it writes the error response and returns false. The
// caller must hold adminUserMu.
func (s *Server) applyAdminUserUpdate(w http.ResponseWriter, r *http.Request, actorID, id int64, upd store.UserUpdate) (model.AdminUser, bool) {
	target, err := s.store.GetUserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "用户不存在")
		return model.AdminUser{}, false
	}
	if err != nil {
		s.internalError(w, r, err)
		return model.AdminUser{}, false
	}
	newRole, newStatus := target.Role, target.Status
	roleChanged, statusChanged := false, false
	if upd.Role != nil {
		newRole = *upd.Role
		roleChanged = newRole != target.Role
	}
	if upd.Status != nil {
		newStatus = *upd.Status
		statusChanged = newStatus != target.Status
	}
	// The last active admin cannot be demoted or disabled.
	wasActiveAdmin := target.Role == model.RoleAdmin && target.Status == model.StatusActive
	remainsActiveAdmin := newRole == model.RoleAdmin && newStatus == model.StatusActive
	if wasActiveAdmin && !remainsActiveAdmin {
		count, err := s.store.CountActiveAdmins(r.Context())
		if err != nil {
			s.internalError(w, r, err)
			return model.AdminUser{}, false
		}
		if count <= 1 {
			writeError(w, http.StatusConflict, codeLastAdmin, "不能降级或禁用最后一个管理员")
			return model.AdminUser{}, false
		}
	}
	// Admins cannot change their own role or status.
	if target.ID == actorID && (roleChanged || statusChanged) {
		writeError(w, http.StatusConflict, codeSelfForbidden, "不能修改自己的角色或状态")
		return model.AdminUser{}, false
	}
	if _, err := s.store.UpdateUserAdmin(r.Context(), id, upd); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "用户不存在")
			return model.AdminUser{}, false
		}
		s.internalError(w, r, err)
		return model.AdminUser{}, false
	}
	updated, err := s.store.AdminUserByID(r.Context(), id)
	if err != nil {
		s.internalError(w, r, err)
		return model.AdminUser{}, false
	}
	return updated, true
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的用户 ID")
		return
	}
	if id == actor.ID {
		writeError(w, http.StatusConflict, codeSelfForbidden, "不能删除自己")
		return
	}
	// The last-admin check and the deletion run under adminUserMu so two
	// concurrent deletions cannot both pass the count check.
	adminUserMu.Lock()
	ok = s.applyAdminUserDelete(w, r, id)
	adminUserMu.Unlock()
	if !ok {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// applyAdminUserDelete enforces the last-admin rule and deletes the user with
// all of their data. On failure it writes the error response and returns
// false. The caller must hold adminUserMu.
func (s *Server) applyAdminUserDelete(w http.ResponseWriter, r *http.Request, id int64) bool {
	target, err := s.store.GetUserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "用户不存在")
		return false
	}
	if err != nil {
		s.internalError(w, r, err)
		return false
	}
	if target.Role == model.RoleAdmin {
		count, err := s.store.CountAdmins(r.Context())
		if err != nil {
			s.internalError(w, r, err)
			return false
		}
		if count <= 1 {
			writeError(w, http.StatusConflict, codeLastAdmin, "不能删除最后一个管理员")
			return false
		}
	}
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "用户不存在")
			return false
		}
		s.internalError(w, r, err)
		return false
	}
	return true
}

func (s *Server) handleAdminPassagesList(w http.ResponseWriter, r *http.Request) {
	userID, err := adminIDQuery(r, "userId")
	if err != nil {
		s.badRequest(w, "无效的 userId")
		return
	}
	kind := strings.ToLower(trimmedQuery(r, "kind"))
	if kind != "" && kind != "sentence" && kind != "article" {
		s.badRequest(w, "kind 只能是 sentence 或 article")
		return
	}
	limit, err := adminLimit(r)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	beforeID, err := adminCursor(r)
	if err != nil {
		s.badRequest(w, "无效的 cursor")
		return
	}
	items, hasMore, err := s.store.ListAdminPassages(r.Context(), userID, kind, beforeID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.AdminPassageSummary{}
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = encodeIDCursor(items[len(items)-1].ID)
	}
	writeJSON(w, http.StatusOK, adminPassagesListResponse{Items: items, NextCursor: nextCursor})
}

func (s *Server) handleAdminDeletePassage(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的记录 ID")
		return
	}
	if err := s.store.DeleteAdminPassage(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "记录不存在")
			return
		}
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminWordbookList(w http.ResponseWriter, r *http.Request) {
	userID, err := adminIDQuery(r, "userId")
	if err != nil {
		s.badRequest(w, "无效的 userId")
		return
	}
	limit, err := adminLimit(r)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	beforeID, err := adminCursor(r)
	if err != nil {
		s.badRequest(w, "无效的 cursor")
		return
	}
	items, hasMore, err := s.store.ListAdminWordbook(r.Context(), userID, trimmedQuery(r, "q"), beforeID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.AdminWordbookItem{}
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = encodeIDCursor(items[len(items)-1].ID)
	}
	writeJSON(w, http.StatusOK, adminWordbookListResponse{Items: items, NextCursor: nextCursor})
}

func (s *Server) handleAdminDeleteWordbook(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的条目 ID")
		return
	}
	if err := s.store.DeleteAdminWordbook(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "单词本条目不存在")
			return
		}
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminPacks(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListAdminPacks(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.AdminPack{}
	}
	writeJSON(w, http.StatusOK, adminPacksResponse{Items: items})
}

func (s *Server) handleAdminGetSettings(w http.ResponseWriter, r *http.Request) {
	mode, err := s.store.GetRegistrationMode(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, adminSettingsResponse{RegistrationMode: mode})
}

func (s *Server) handleAdminPatchSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RegistrationMode *string `json:"registrationMode"`
	}
	if !s.decodeBody(w, r, &req) {
		return
	}
	if req.RegistrationMode == nil {
		s.badRequest(w, "缺少 registrationMode")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(*req.RegistrationMode))
	if !model.ValidRegistrationMode(mode) {
		s.badRequest(w, "registrationMode 只能是 open、approval 或 closed")
		return
	}
	if err := s.store.SetRegistrationMode(r.Context(), mode, model.Now()); err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, adminSettingsResponse{RegistrationMode: mode})
}
