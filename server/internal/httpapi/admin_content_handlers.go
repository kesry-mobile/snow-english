package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const maxAdminContentRunes = 200

type adminWordsListResponse struct {
	Items      []model.AdminWord `json:"items"`
	NextCursor string            `json:"nextCursor"`
}

type adminGrammarListResponse struct {
	Items      []model.AdminGrammarSummary `json:"items"`
	NextCursor string                      `json:"nextCursor"`
}

func orEmptyDefinitions(in []model.Definition) []model.Definition {
	if in == nil {
		return []model.Definition{}
	}
	return in
}

func orEmptyPhrases(in []model.Phrase) []model.Phrase {
	if in == nil {
		return []model.Phrase{}
	}
	return in
}

func orEmptyStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func orEmptySections(in []model.GrammarSection) []model.GrammarSection {
	if in == nil {
		return []model.GrammarSection{}
	}
	return in
}

func orEmptyExamples(in []model.GrammarExample) []model.GrammarExample {
	if in == nil {
		return []model.GrammarExample{}
	}
	return in
}

type adminWordRequest struct {
	PackCode     string             `json:"packCode"`
	Headword     string             `json:"headword"`
	PhoneticUk   string             `json:"phoneticUk"`
	PhoneticUs   string             `json:"phoneticUs"`
	PartOfSpeech string             `json:"partOfSpeech"`
	Definitions  []model.Definition `json:"definitions"`
	Phrases      []model.Phrase     `json:"phrases"`
	Tags         []string           `json:"tags"`
	Difficulty   int                `json:"difficulty"`
	AudioURL     string             `json:"audioUrl"`
}

// validateAdminWord checks a word payload and returns the word to persist. A
// non-empty message means validation failed.
func validateAdminWord(req adminWordRequest) (model.Word, string) {
	packCode := strings.TrimSpace(req.PackCode)
	if packCode == "" {
		return model.Word{}, "缺少 packCode"
	}
	headword := strings.TrimSpace(req.Headword)
	if headword == "" {
		return model.Word{}, "headword 不能为空"
	}
	if utf8.RuneCountInString(headword) > maxAdminContentRunes {
		return model.Word{}, "headword 不能超过 200 个字符"
	}
	if len(req.Definitions) == 0 {
		return model.Word{}, "definitions 不能为空"
	}
	for _, d := range req.Definitions {
		if strings.TrimSpace(d.Meaning) == "" {
			return model.Word{}, "definitions 中每项都需要 meaning"
		}
	}
	if req.Difficulty < 1 || req.Difficulty > 5 {
		return model.Word{}, "difficulty 需在 1–5 之间"
	}
	return model.Word{
		PackCode:     packCode,
		Headword:     headword,
		PhoneticUk:   strings.TrimSpace(req.PhoneticUk),
		PhoneticUs:   strings.TrimSpace(req.PhoneticUs),
		PartOfSpeech: strings.TrimSpace(req.PartOfSpeech),
		Definitions:  orEmptyDefinitions(req.Definitions),
		Phrases:      orEmptyPhrases(req.Phrases),
		Tags:         orEmptyStrings(req.Tags),
		Difficulty:   req.Difficulty,
		AudioURL:     strings.TrimSpace(req.AudioURL),
	}, ""
}

func (s *Server) handleAdminWordsList(w http.ResponseWriter, r *http.Request) {
	pack := trimmedQuery(r, "pack")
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
	items, hasMore, err := s.store.ListAdminWords(r.Context(), pack, trimmedQuery(r, "q"), afterID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.AdminWord{}
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = encodeIDCursor(items[len(items)-1].ID)
	}
	writeJSON(w, http.StatusOK, adminWordsListResponse{Items: items, NextCursor: nextCursor})
}

func (s *Server) handleAdminCreateWord(w http.ResponseWriter, r *http.Request) {
	var req adminWordRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	word, msg := validateAdminWord(req)
	if msg != "" {
		s.badRequest(w, msg)
		return
	}
	exists, err := s.store.PackExists(r.Context(), word.PackCode)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !exists {
		s.badRequest(w, "词库包不存在")
		return
	}
	version, _ := s.contentVersions(r.Context())
	created, err := s.store.CreateAdminWord(r.Context(), word, version, model.Now())
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, codeConflict, "同词库下已存在该单词")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAdminUpdateWord(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的单词 ID")
		return
	}
	var req adminWordRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	word, msg := validateAdminWord(req)
	if msg != "" {
		s.badRequest(w, msg)
		return
	}
	exists, err := s.store.PackExists(r.Context(), word.PackCode)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !exists {
		s.badRequest(w, "词库包不存在")
		return
	}
	version, _ := s.contentVersions(r.Context())
	updated, err := s.store.UpdateAdminWord(r.Context(), id, word, version, model.Now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "单词不存在")
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, codeConflict, "同词库下已存在该单词")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteWord(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的单词 ID")
		return
	}
	if err := s.store.DeleteAdminWord(r.Context(), id, model.Now()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "单词不存在")
			return
		}
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type adminGrammarRequest struct {
	Level    string                 `json:"level"`
	Title    string                 `json:"title"`
	Summary  string                 `json:"summary"`
	Sections []model.GrammarSection `json:"sections"`
	Examples []model.GrammarExample `json:"examples"`
	Tips     []string               `json:"tips"`
}

// validateAdminGrammar checks a grammar payload and returns the point to
// persist. A non-empty message means validation failed.
func validateAdminGrammar(req adminGrammarRequest) (model.GrammarPoint, string) {
	level := strings.ToLower(strings.TrimSpace(req.Level))
	if !validGrammarLevel(level) {
		return model.GrammarPoint{}, "level 只能是 primary、junior、senior 或 cet4"
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return model.GrammarPoint{}, "title 不能为空"
	}
	if utf8.RuneCountInString(title) > maxAdminContentRunes {
		return model.GrammarPoint{}, "title 不能超过 200 个字符"
	}
	summary := strings.TrimSpace(req.Summary)
	if summary == "" {
		return model.GrammarPoint{}, "summary 不能为空"
	}
	if len(req.Sections) == 0 {
		return model.GrammarPoint{}, "sections 不能为空"
	}
	for _, sec := range req.Sections {
		if strings.TrimSpace(sec.Heading) == "" || strings.TrimSpace(sec.Body) == "" {
			return model.GrammarPoint{}, "sections 中每项都需要 heading 和 body"
		}
	}
	return model.GrammarPoint{
		Level:    level,
		Title:    title,
		Summary:  summary,
		Sections: orEmptySections(req.Sections),
		Examples: orEmptyExamples(req.Examples),
		Tips:     orEmptyStrings(req.Tips),
	}, ""
}

func (s *Server) handleAdminGrammarList(w http.ResponseWriter, r *http.Request) {
	level := strings.ToLower(trimmedQuery(r, "level"))
	if level != "" && !validGrammarLevel(level) {
		s.badRequest(w, "无效的 level")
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
	items, hasMore, err := s.store.ListAdminGrammar(r.Context(), level, trimmedQuery(r, "q"), afterID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.AdminGrammarSummary{}
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = encodeIDCursor(items[len(items)-1].ID)
	}
	writeJSON(w, http.StatusOK, adminGrammarListResponse{Items: items, NextCursor: nextCursor})
}

func (s *Server) handleAdminCreateGrammar(w http.ResponseWriter, r *http.Request) {
	var req adminGrammarRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	point, msg := validateAdminGrammar(req)
	if msg != "" {
		s.badRequest(w, msg)
		return
	}
	version, _ := s.contentVersions(r.Context())
	created, err := s.store.CreateAdminGrammar(r.Context(), point, version, model.Now())
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, codeConflict, "同等级下已存在该语法点")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAdminUpdateGrammar(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的语法点 ID")
		return
	}
	var req adminGrammarRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	point, msg := validateAdminGrammar(req)
	if msg != "" {
		s.badRequest(w, msg)
		return
	}
	version, _ := s.contentVersions(r.Context())
	updated, err := s.store.UpdateAdminGrammar(r.Context(), id, point, version, model.Now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "语法点不存在")
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, codeConflict, "同等级下已存在该语法点")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteGrammar(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的语法点 ID")
		return
	}
	if err := s.store.DeleteAdminGrammar(r.Context(), id, model.Now()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "语法点不存在")
			return
		}
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
