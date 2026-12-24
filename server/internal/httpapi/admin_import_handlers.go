package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/kesry-mobile/snow-english/server/internal/analyze"
	"github.com/kesry-mobile/snow-english/server/internal/importer"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	maxImportTitleRunes       = 200
	maxImportDomainRunes      = 100
	maxImportDescriptionRunes = 1000
	maxImportSourceNameRunes  = 255
)

type knowledgeListResponse struct {
	Items      []model.KnowledgeImport `json:"items"`
	NextCursor string                  `json:"nextCursor"`
}

type knowledgeSentencesResponse struct {
	Items      []model.KnowledgeSentence `json:"items"`
	NextCursor string                    `json:"nextCursor"`
}

type knowledgeWordsResponse struct {
	Items      []model.KnowledgeWord `json:"items"`
	NextCursor string                `json:"nextCursor"`
}

// encodeKnowledgeWordCursor encodes the (frequency, knowledge_words.id) cursor
// used by GET /admin/imports/{id}/words.
func encodeKnowledgeWordCursor(frequency int, id int64) string {
	b, err := json.Marshal(struct {
		Frequency int   `json:"frequency"`
		ID        int64 `json:"id"`
	}{Frequency: frequency, ID: id})
	if err != nil {
		return ""
	}
	return base64.URLEncoding.EncodeToString(b)
}

// decodeKnowledgeWordCursor decodes a word cursor. It accepts padded and
// unpadded base64url.
func decodeKnowledgeWordCursor(raw string) (int, int64, error) {
	b, err := base64.URLEncoding.DecodeString(raw)
	if err != nil {
		b, err = base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			return 0, 0, errors.New("invalid cursor")
		}
	}
	var c struct {
		Frequency int   `json:"frequency"`
		ID        int64 `json:"id"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return 0, 0, errors.New("invalid cursor")
	}
	if c.Frequency < 0 || c.ID <= 0 {
		return 0, 0, errors.New("invalid cursor")
	}
	return c.Frequency, c.ID, nil
}

// handleAdminImportCreate handles POST /api/v1/admin/imports (multipart form).
// It extracts text, analyses sentences and words, resolves definitions and
// stores a draft import with a hidden word pack.
func (s *Server) handleAdminImportCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := userFromContext(ctx)
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	// The middleware already caps the body at 12 MiB; keeping maxMemory equal
	// to that limit means no part is ever spilled to a temporary file.
	if err := r.ParseMultipartForm(maxImportBodyBytes); err != nil {
		if isBodyTooLarge(err) {
			s.badRequest(w, "请求体过大（文件最大 10 MiB）")
			return
		}
		s.badRequest(w, "表单格式错误")
		return
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}

	title := strings.TrimSpace(r.FormValue("title"))
	level := strings.TrimSpace(r.FormValue("level"))
	domain := strings.TrimSpace(r.FormValue("domain"))
	description := strings.TrimSpace(r.FormValue("description"))
	sourceNameField := strings.TrimSpace(r.FormValue("sourceName"))
	textField := r.FormValue("text")

	if title == "" {
		s.badRequest(w, "缺少标题")
		return
	}
	if utf8.RuneCountInString(title) > maxImportTitleRunes {
		s.badRequest(w, "标题不能超过 200 个字符")
		return
	}
	if level == "" {
		s.badRequest(w, "缺少级别")
		return
	}
	if !model.ValidKnowledgeLevel(level) {
		s.badRequest(w, "无效的级别")
		return
	}
	if utf8.RuneCountInString(domain) > maxImportDomainRunes {
		s.badRequest(w, "领域不能超过 100 个字符")
		return
	}
	if level == model.KnowledgeLevelDomain && domain == "" {
		s.badRequest(w, "专业领域级别需要填写领域")
		return
	}
	if utf8.RuneCountInString(description) > maxImportDescriptionRunes {
		s.badRequest(w, "说明不能超过 1000 个字符")
		return
	}

	var (
		text       string
		sourceType string
		sourceName string
	)
	var fileHeader = firstUploadedFile(r)
	if fileHeader != nil {
		name := filepath.Base(strings.TrimSpace(fileHeader.Filename))
		name = truncateRunes(name, maxImportSourceNameRunes)
		f, err := fileHeader.Open()
		if err != nil {
			s.badRequest(w, "无法读取上传文件")
			return
		}
		data, rerr := io.ReadAll(io.LimitReader(f, importer.MaxFileBytes+1))
		_ = f.Close()
		if rerr != nil {
			if isBodyTooLarge(rerr) {
				s.badRequest(w, "请求体过大（文件最大 10 MiB）")
				return
			}
			s.badRequest(w, "无法读取上传文件")
			return
		}
		if len(data) > importer.MaxFileBytes {
			s.badRequest(w, importer.ErrTooLarge.Error())
			return
		}
		extracted, kind, eerr := importer.Extract(name, data)
		if eerr != nil {
			s.badRequest(w, eerr.Error())
			return
		}
		text, sourceType, sourceName = extracted, kind, name
	} else if strings.TrimSpace(textField) != "" {
		cleaned, eerr := importer.CleanText(textField)
		if eerr != nil {
			s.badRequest(w, eerr.Error())
			return
		}
		text, sourceType = cleaned, importer.SourceText
		sourceName = truncateRunes(sourceNameField, maxImportSourceNameRunes)
	} else {
		s.badRequest(w, "请上传文件或粘贴文本")
		return
	}

	sentences := analyzeKnowledgeText(text)
	if len(sentences) == 0 {
		s.badRequest(w, "未提取到可用的句子")
		return
	}
	frequencies := analyze.WordFrequencies(sentenceTexts(sentences))
	words, skipped, err := s.resolveKnowledgeWords(ctx, frequencies)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if len(words) == 0 {
		s.badRequest(w, "未提取到可用的单词")
		return
	}

	now := model.Now()
	created, err := s.store.CreateKnowledgeImport(ctx, store.KnowledgeImportInput{
		Title:            title,
		Level:            level,
		Domain:           domain,
		Description:      description,
		SourceType:       sourceType,
		SourceName:       sourceName,
		RawText:          text,
		Version:          now,
		CreatedBy:        actor.ID,
		SkippedWordCount: skipped,
		Sentences:        sentences,
		Words:            words,
		Now:              now,
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// firstUploadedFile returns the first part named "file", or nil when the form
// has no file part. A present file part always takes precedence over text.
func firstUploadedFile(r *http.Request) *multipart.FileHeader {
	if r.MultipartForm == nil {
		return nil
	}
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		return nil
	}
	return files[0]
}

// handleAdminImportsList handles GET /api/v1/admin/imports.
func (s *Server) handleAdminImportsList(w http.ResponseWriter, r *http.Request) {
	status := trimmedQuery(r, "status")
	if status != "" && status != model.KnowledgeDraft && status != model.KnowledgePublished {
		s.badRequest(w, "无效的 status")
		return
	}
	level := trimmedQuery(r, "level")
	if level != "" && !model.ValidKnowledgeLevel(level) {
		s.badRequest(w, "无效的 level")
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
	items, hasMore, err := s.store.ListKnowledgeImports(r.Context(), status, level, beforeID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = encodeIDCursor(items[len(items)-1].ID)
	}
	writeJSON(w, http.StatusOK, knowledgeListResponse{Items: items, NextCursor: nextCursor})
}

// handleAdminImportGet handles GET /api/v1/admin/imports/{id}.
func (s *Server) handleAdminImportGet(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的导入 ID")
		return
	}
	item, err := s.store.GetKnowledgeImport(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "导入不存在")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// handleAdminImportSentences handles GET /api/v1/admin/imports/{id}/sentences.
func (s *Server) handleAdminImportSentences(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的导入 ID")
		return
	}
	if _, err := s.store.GetKnowledgeImport(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "导入不存在")
			return
		}
		s.internalError(w, r, err)
		return
	}
	s.writeKnowledgeSentences(w, r, id)
}

// writeKnowledgeSentences writes a page of sentences of an import. The caller
// has already checked that the import exists and is accessible.
func (s *Server) writeKnowledgeSentences(w http.ResponseWriter, r *http.Request, importID int64) {
	kind := trimmedQuery(r, "kind")
	if kind != "" && kind != analyze.SentenceShort && kind != analyze.SentenceLong && kind != analyze.SentenceHard {
		s.badRequest(w, "无效的 kind")
		return
	}
	limit, err := adminLimit(r)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	afterPosition := int64(-1)
	if raw := trimmedQuery(r, "cursor"); raw != "" {
		pos, cerr := decodeIDCursor(raw)
		if cerr != nil {
			s.badRequest(w, "无效的 cursor")
			return
		}
		afterPosition = pos
	}
	items, hasMore, err := s.store.ListKnowledgeSentences(r.Context(), importID, kind, afterPosition, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = encodeIDCursor(int64(items[len(items)-1].Position))
	}
	writeJSON(w, http.StatusOK, knowledgeSentencesResponse{Items: items, NextCursor: nextCursor})
}

// handleAdminImportWords handles GET /api/v1/admin/imports/{id}/words.
func (s *Server) handleAdminImportWords(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的导入 ID")
		return
	}
	if _, err := s.store.GetKnowledgeImport(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "导入不存在")
			return
		}
		s.internalError(w, r, err)
		return
	}
	q := trimmedQuery(r, "q")
	limit, err := adminLimit(r)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	afterFrequency := 0
	afterID := int64(0)
	if raw := trimmedQuery(r, "cursor"); raw != "" {
		freq, cursorID, cerr := decodeKnowledgeWordCursor(raw)
		if cerr != nil {
			s.badRequest(w, "无效的 cursor")
			return
		}
		afterFrequency, afterID = freq, cursorID
	}
	items, hasMore, err := s.store.ListKnowledgeWords(r.Context(), id, q, afterFrequency, afterID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		nextCursor = encodeKnowledgeWordCursor(last.Frequency, last.ID)
	}
	writeJSON(w, http.StatusOK, knowledgeWordsResponse{Items: items, NextCursor: nextCursor})
}

// handleAdminImportPublish handles POST /api/v1/admin/imports/{id}/publish.
func (s *Server) handleAdminImportPublish(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的导入 ID")
		return
	}
	item, err := s.store.PublishKnowledgeImport(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "导入不存在")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// handleAdminImportUnpublish handles POST /api/v1/admin/imports/{id}/unpublish.
func (s *Server) handleAdminImportUnpublish(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的导入 ID")
		return
	}
	item, err := s.store.UnpublishKnowledgeImport(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "导入不存在")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// handleAdminImportDelete handles DELETE /api/v1/admin/imports/{id}.
func (s *Server) handleAdminImportDelete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的导入 ID")
		return
	}
	if err := s.store.DeleteKnowledgeImport(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "导入不存在")
			return
		}
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
