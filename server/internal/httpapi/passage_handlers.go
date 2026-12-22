package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kesry-mobile/snow-english/server/internal/analyze"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	maxPassageBatch         = 20
	maxPassageSegments      = 200
	maxPassageRunes         = 20000
	maxPassageTitleRunes    = 200
	maxPassageSourceURLLen  = 2048
	maxAutoCollectWords     = 100
	defaultPassageListLimit = 20
	maxPassageListLimit     = 100
	defaultExamplesLimit    = 20
	maxExamplesLimit        = 20
)

type passageSyncResponse struct {
	Accepted   int                       `json:"accepted"`
	Duplicates int                       `json:"duplicates"`
	Items      []model.PassageSyncResult `json:"items"`
}

type passageListResponse struct {
	Items      []model.PassageSummary `json:"items"`
	NextCursor string                 `json:"nextCursor"`
}

type examplesResponse struct {
	Items []model.ExampleItem `json:"items"`
}

// preparedPassage is a validated and analyzed passage ready to be persisted.
type preparedPassage struct {
	clientID    string
	kind        string
	title       string
	sourceURL   string
	translation string
	collect     bool
	sentences   []analyze.Sentence
}

// preparePassage validates one POST /passages/sync item and runs the offline
// analysis. It returns a non-empty message on validation failure.
func preparePassage(in model.PassageInput) (preparedPassage, string) {
	var p preparedPassage
	p.clientID = strings.TrimSpace(in.ClientID)
	if p.clientID == "" || len(p.clientID) > 128 {
		return p, "缺少有效的 clientId"
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "sentence"
	}
	if kind != "sentence" && kind != "article" {
		return p, "kind 只能是 sentence 或 article"
	}
	p.kind = kind
	p.title = strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(p.title) > maxPassageTitleRunes {
		return p, "title 不能超过 200 个字符"
	}
	p.sourceURL = strings.TrimSpace(in.SourceURL)
	if len(p.sourceURL) > maxPassageSourceURLLen {
		return p, "sourceUrl 过长"
	}
	p.collect = true
	if in.CollectWords != nil {
		p.collect = *in.CollectWords
	}

	segments := make([]analyze.Segment, 0, len(in.Segments))
	totalText, totalTranslation := 0, 0
	if len(in.Segments) > maxPassageSegments {
		return p, "segments 不能超过 200 段"
	}
	for _, seg := range in.Segments {
		text := strings.TrimSpace(seg.Text)
		tr := strings.TrimSpace(seg.Translation)
		totalText += utf8.RuneCountInString(text)
		totalTranslation += utf8.RuneCountInString(tr)
		if text == "" {
			continue
		}
		segments = append(segments, analyze.Segment{Text: text, Translation: tr})
	}
	if len(segments) == 0 {
		text := strings.TrimSpace(in.Text)
		tr := strings.TrimSpace(in.Translation)
		if text == "" {
			return p, "内容不能为空"
		}
		totalText = utf8.RuneCountInString(text)
		totalTranslation = utf8.RuneCountInString(tr)
		segments = []analyze.Segment{{Text: text, Translation: tr}}
	}
	if totalText > maxPassageRunes {
		return p, "文本总长度不能超过 20000 字符"
	}
	if totalTranslation > maxPassageRunes {
		return p, "译文总长度不能超过 20000 字符"
	}

	translations := make([]string, 0, len(segments))
	for _, seg := range segments {
		if seg.Translation != "" {
			translations = append(translations, seg.Translation)
		}
	}
	p.translation = strings.Join(translations, "\n")

	sentences := analyze.AnalyzeSegments(segments)
	if len(sentences) == 0 {
		return p, "内容不能为空"
	}
	p.sentences = sentences
	return p, ""
}

// passageUniqueWords returns the distinct lemmas across all sentences in order
// of first appearance.
func passageUniqueWords(sentences []analyze.Sentence) []string {
	seen := make(map[string]struct{})
	out := []string{}
	for _, sn := range sentences {
		for _, w := range sn.Words {
			if _, ok := seen[w]; ok {
				continue
			}
			seen[w] = struct{}{}
			out = append(out, w)
		}
	}
	return out
}

// createPassage matches words against the dictionary, persists the passage
// with its sentences and optionally auto-collects words into the wordbook.
func (s *Server) createPassage(ctx context.Context, userID int64, p preparedPassage, now string) (model.PassageSyncResult, error) {
	uniqueWords := passageUniqueWords(p.sentences)
	matches, err := s.store.LookupWords(ctx, uniqueWords)
	if err != nil {
		return model.PassageSyncResult{}, err
	}

	grammarCount := 0
	sentenceInputs := make([]store.PassageSentenceInput, 0, len(p.sentences))
	for i, sn := range p.sentences {
		grammarCount += len(sn.Grammar)
		matched := make([]int64, 0)
		seenIDs := make(map[int64]struct{})
		for _, w := range sn.Words {
			for _, mw := range matches[w] {
				if _, ok := seenIDs[mw.ID]; ok {
					continue
				}
				seenIDs[mw.ID] = struct{}{}
				matched = append(matched, mw.ID)
			}
		}
		sentenceInputs = append(sentenceInputs, store.PassageSentenceInput{
			Position:       i + 1,
			Text:           sn.Text,
			Translation:    sn.Translation,
			Grammar:        sn.Grammar,
			Words:          sn.Words,
			MatchedWordIDs: matched,
		})
	}

	var autoWords []store.AutoCollectWord
	if p.collect {
		for _, w := range uniqueWords {
			if len(autoWords) >= maxAutoCollectWords {
				break
			}
			context := ""
			for _, sn := range p.sentences {
				if slices.Contains(sn.Words, w) {
					context = sn.Text
					break
				}
			}
			translation := ""
			if ms := matches[w]; len(ms) > 0 && len(ms[0].Definitions) > 0 {
				translation = ms[0].Definitions[0].Meaning
			}
			autoWords = append(autoWords, store.AutoCollectWord{Word: w, Context: context, Translation: translation})
		}
	}

	rec := store.PassageRecord{
		Kind:          p.kind,
		Title:         p.title,
		SourceURL:     p.sourceURL,
		Translation:   p.translation,
		SentenceCount: len(p.sentences),
		WordCount:     len(uniqueWords),
		GrammarCount:  grammarCount,
	}
	passageID, sentenceIDs, collected, err := s.store.CreatePassage(ctx, userID, p.clientID, rec, sentenceInputs, autoWords, now)
	if err != nil {
		return model.PassageSyncResult{}, err
	}

	sentences := make([]model.SentenceDetail, 0, len(sentenceInputs))
	for i, si := range sentenceInputs {
		var sid int64
		if i < len(sentenceIDs) {
			sid = sentenceIDs[i]
		}
		sentences = append(sentences, model.SentenceDetail{
			ID:             sid,
			Text:           si.Text,
			Translation:    si.Translation,
			Grammar:        si.Grammar,
			Words:          si.Words,
			MatchedWordIDs: si.MatchedWordIDs,
		})
	}
	return model.PassageSyncResult{
		ClientID:       p.clientID,
		ID:             passageID,
		Status:         "created",
		Kind:           p.kind,
		SentenceCount:  len(p.sentences),
		WordCount:      len(uniqueWords),
		GrammarCount:   grammarCount,
		CollectedWords: collected,
		Sentences:      sentences,
	}, nil
}

func passageResultFromDetail(d model.PassageDetail, status string, collected int) model.PassageSyncResult {
	sentences := d.Sentences
	if sentences == nil {
		sentences = []model.SentenceDetail{}
	}
	return model.PassageSyncResult{
		ClientID:       d.ClientID,
		ID:             d.ID,
		Status:         status,
		Kind:           d.Kind,
		SentenceCount:  d.SentenceCount,
		WordCount:      d.WordCount,
		GrammarCount:   d.GrammarCount,
		CollectedWords: collected,
		Sentences:      sentences,
	}
}

func (s *Server) handlePassageSync(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.writeUserError(w, r, err)
		return
	}
	var req struct {
		Items []model.PassageInput `json:"items"`
	}
	if !s.decodeBody(w, r, &req) {
		return
	}
	if len(req.Items) > maxPassageBatch {
		s.badRequest(w, "单次最多同步 20 条")
		return
	}
	prepared := make([]preparedPassage, 0, len(req.Items))
	for i, in := range req.Items {
		p, msg := preparePassage(in)
		if msg != "" {
			s.badRequest(w, fmt.Sprintf("第 %d 条：%s", i+1, msg))
			return
		}
		prepared = append(prepared, p)
	}

	ctx := r.Context()
	now := model.Now()
	results := make([]model.PassageSyncResult, 0, len(prepared))
	accepted, duplicates := 0, 0
	for _, p := range prepared {
		existing, err := s.store.GetPassageByClientID(ctx, user.ID, p.clientID)
		if err == nil {
			duplicates++
			results = append(results, passageResultFromDetail(existing, "duplicate", 0))
			continue
		}
		if !errors.Is(err, store.ErrNotFound) {
			s.internalError(w, r, err)
			return
		}
		item, err := s.createPassage(ctx, user.ID, p, now)
		if errors.Is(err, store.ErrPassageExists) {
			existing, gerr := s.store.GetPassageByClientID(ctx, user.ID, p.clientID)
			if gerr != nil {
				s.internalError(w, r, gerr)
				return
			}
			duplicates++
			results = append(results, passageResultFromDetail(existing, "duplicate", 0))
			continue
		}
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		// Newly auto-collected words (and any passage word still missing a
		// translation) are queued for background enrichment. Enqueueing only
		// touches the database, so the sync response is never delayed by a
		// dictionary lookup.
		if s.enrich != nil && p.collect {
			s.enrich.EnqueueEmpty(ctx, user.ID, passageUniqueWords(p.sentences))
		}
		accepted++
		results = append(results, item)
	}
	writeJSON(w, http.StatusOK, passageSyncResponse{Accepted: accepted, Duplicates: duplicates, Items: results})
}

func (s *Server) handlePassageList(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	kind := strings.ToLower(trimmedQuery(r, "kind"))
	if kind != "" && kind != "sentence" && kind != "article" {
		s.badRequest(w, "kind 只能是 sentence 或 article")
		return
	}
	limit, err := parseLimit(trimmedQuery(r, "limit"), defaultPassageListLimit, maxPassageListLimit)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	var cursor *store.Cursor
	if raw := trimmedQuery(r, "cursor"); raw != "" {
		cursor, err = decodeSyncCursor(raw)
		if err != nil {
			s.badRequest(w, "无效的 cursor")
			return
		}
	}
	items, hasMore, err := s.store.ListPassages(r.Context(), userID, kind, cursor, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.PassageSummary{}
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		nextCursor = encodeSyncCursor(last.UpdatedAt, last.ID)
	}
	writeJSON(w, http.StatusOK, passageListResponse{Items: items, NextCursor: nextCursor})
}

func (s *Server) handlePassageDetail(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的记录 ID")
		return
	}
	detail, err := s.store.GetPassage(r.Context(), userID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "记录不存在")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleExamples(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	rawWord := trimmedQuery(r, "word")
	if rawWord == "" {
		s.badRequest(w, "缺少 word 参数")
		return
	}
	limit, err := parseLimit(trimmedQuery(r, "limit"), defaultExamplesLimit, maxExamplesLimit)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	lemma := analyze.NormalizeWord(rawWord)
	if lemma == "" {
		writeJSON(w, http.StatusOK, examplesResponse{Items: []model.ExampleItem{}})
		return
	}
	items, err := s.store.ListExamples(r.Context(), userID, lemma, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.ExampleItem{}
	}
	writeJSON(w, http.StatusOK, examplesResponse{Items: items})
}
