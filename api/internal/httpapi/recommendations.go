package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/jedipunkz/trackingfob/api/internal/db"
)

// manualRefreshInterval limits POST /recommendations/refresh per user.
const manualRefreshInterval = time.Hour

type listRecommendationsInput struct {
	Status string `query:"status" enum:"new,later" default:"new"`
}

type recommendationListOutput struct {
	Body struct {
		Items     []Candidate `json:"items" nullable:"false"`
		LastRunAt *time.Time  `json:"last_run_at"`
	}
}

type subscribeCandidateInput struct {
	IDPath
	Body *struct {
		FolderID *string `json:"folder_id,omitempty"`
	} `required:"false"`
}

type refreshOutput struct {
	Body struct {
		Queued bool `json:"queued"`
	}
}

type interestListOutput struct {
	Body struct {
		Items []InterestTerm `json:"items" nullable:"false"`
	}
}

type putInterestInput struct {
	Term string `path:"term" doc:"URL-encoded term"`
	Body struct {
		Mode string `json:"mode" enum:"auto,pinned,excluded"`
	}
}

type interestOutput struct{ Body InterestTerm }

func (s *Server) registerRecommendations() {
	tags := []string{"recommendations"}
	register(s, op{id: "list-recommendations", method: http.MethodGet, path: "/recommendations", summary: "List feed candidates",
		tags: tags, status: http.StatusOK, auth: true, errors: []int{http.StatusUnprocessableEntity}}, s.listRecommendations)
	register(s, op{id: "subscribe-recommendation", method: http.MethodPost, path: "/recommendations/{id}/subscribe",
		summary: "Subscribe to a candidate", tags: tags, status: http.StatusCreated, auth: true,
		errors: []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity}}, s.subscribeRecommendation)
	register(s, op{id: "dismiss-recommendation", method: http.MethodPost, path: "/recommendations/{id}/dismiss",
		summary: "Dismiss a candidate (never proposed again)", tags: tags, status: http.StatusNoContent, auth: true,
		errors: []int{http.StatusNotFound}}, s.setCandidateStatus("dismissed"))
	register(s, op{id: "later-recommendation", method: http.MethodPost, path: "/recommendations/{id}/later",
		summary: "Keep a candidate for later", tags: tags, status: http.StatusNoContent, auth: true,
		errors: []int{http.StatusNotFound}}, s.setCandidateStatus("later"))
	register(s, op{id: "refresh-recommendations", method: http.MethodPost, path: "/recommendations/refresh",
		summary:     "Queue a discovery run",
		description: "Queues a run that the fetcher picks up within a minute. Returns 429 when a run was requested within the last hour.",
		tags:        tags, status: http.StatusAccepted, auth: true, errors: []int{http.StatusTooManyRequests}}, s.refreshRecommendations)
	register(s, op{id: "list-interests", method: http.MethodGet, path: "/interests", summary: "List interest terms",
		tags: []string{"interests"}, status: http.StatusOK, auth: true}, s.listInterests)
	register(s, op{id: "put-interest", method: http.MethodPut, path: "/interests/{term}", summary: "Set the mode of an interest term",
		tags: []string{"interests"}, status: http.StatusOK, auth: true,
		errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity}}, s.putInterest)
}

func (s *Server) listRecommendations(ctx context.Context, in *listRecommendationsInput) (*recommendationListOutput, error) {
	uid := userID(ctx)
	rows, err := s.q.ListCandidates(ctx, db.ListCandidatesParams{UserID: uid, Status: in.Status})
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	subs, err := s.q.ListSubscriptions(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	byFeed := map[uuid.UUID]LinkedBy{}
	for _, sub := range subs {
		byFeed[sub.FeedID] = LinkedBy{SubscriptionID: sub.ID.String(), Title: displayTitle(sub.TitleOverride, sub.FeedTitle, sub.FeedUrl)}
	}
	out := &recommendationListOutput{}
	out.Body.Items = make([]Candidate, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, toCandidate(r, byFeed))
	}
	last, err := s.q.LastDiscoveryRunAt(ctx, uid)
	if err != nil && !isNoRows(err) {
		return nil, s.internalError(ctx, err)
	}
	out.Body.LastRunAt = tsPtr(last)
	return out, nil
}

func toCandidate(r db.FeedCandidate, byFeed map[uuid.UUID]LinkedBy) Candidate {
	c := Candidate{
		ID: r.ID.String(), FeedURL: r.FeedUrl, SiteURL: r.SiteUrl, Title: r.Title, Description: r.Description,
		Score: r.Score, Sources: r.Sources, MatchedTerms: r.MatchedTerms, Status: r.Status,
		DiscoveredAt: ts(r.DiscoveredAt), LinkedBy: []LinkedBy{}, SampleEntries: []SampleEntry{},
	}
	if c.Sources == nil {
		c.Sources = []string{}
	}
	if c.MatchedTerms == nil {
		c.MatchedTerms = []string{}
	}
	if c.Title == "" {
		c.Title = r.FeedUrl
	}
	for _, fid := range r.LinkedByFeedIds {
		if lb, ok := byFeed[fid]; ok {
			c.LinkedBy = append(c.LinkedBy, lb)
			if len(c.LinkedBy) == 3 {
				break
			}
		}
	}
	var samples []SampleEntry
	if err := json.Unmarshal(r.SampleEntries, &samples); err == nil {
		for i := range samples {
			samples[i].PublishedAt = tsPtr(samples[i].PublishedAt)
		}
		c.SampleEntries = append(c.SampleEntries, samples...)
	}
	return c
}

func (s *Server) subscribeRecommendation(ctx context.Context, in *subscribeCandidateInput) (*subscriptionOutput, error) {
	id, ok := parseUUID(in.ID)
	if !ok {
		return nil, notFound("recommendation")
	}
	uid := userID(ctx)
	c, err := s.q.GetCandidate(ctx, db.GetCandidateParams{ID: id, UserID: uid})
	if isNoRows(err) {
		return nil, notFound("recommendation")
	}
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	var folderID *uuid.UUID
	if in.Body != nil {
		if f := optionalString(in.Body.FolderID); f != nil {
			fid, ok := parseUUID(*f)
			if !ok {
				return nil, huma.Error422UnprocessableEntity("invalid folder_id")
			}
			folderID = &fid
		}
	}
	subID, subErr := s.subscribe(ctx, uid, c.FeedUrl, folderID, nil)
	if subErr == nil || errors.Is(subErr, errAlreadySubscribed) {
		if _, err := s.q.SetCandidateStatus(ctx, db.SetCandidateStatusParams{ID: id, UserID: uid, Status: "subscribed"}); err != nil {
			return nil, s.internalError(ctx, err)
		}
	}
	if subErr != nil {
		return nil, subErr
	}
	return s.subscription(ctx, uid, subID)
}

func (s *Server) setCandidateStatus(status string) func(context.Context, *IDPath) (*struct{}, error) {
	return func(ctx context.Context, in *IDPath) (*struct{}, error) {
		id, ok := parseUUID(in.ID)
		if !ok {
			return nil, notFound("recommendation")
		}
		n, err := s.q.SetCandidateStatus(ctx, db.SetCandidateStatusParams{ID: id, UserID: userID(ctx), Status: status})
		if err != nil {
			return nil, s.internalError(ctx, err)
		}
		if n == 0 {
			return nil, notFound("recommendation")
		}
		return nil, nil
	}
}

func (s *Server) refreshRecommendations(ctx context.Context, _ *struct{}) (*refreshOutput, error) {
	uid := userID(ctx)
	err := s.tx(ctx, func(q *db.Queries) error {
		// Serialize concurrent requests of the same user on the user row.
		if _, err := q.GetUserByIDForUpdate(ctx, uid); err != nil {
			return err
		}
		recent, err := q.RecentDiscoveryRunExists(ctx, db.RecentDiscoveryRunExistsParams{
			UserID: uid, Since: s.now().Add(-manualRefreshInterval),
		})
		if err != nil {
			return err
		}
		if recent {
			return huma.Error429TooManyRequests("recommendations were refreshed within the last hour")
		}
		_, err = q.CreateDiscoveryRun(ctx, db.CreateDiscoveryRunParams{UserID: uid, Trigger: "manual"})
		return err
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	out := &refreshOutput{}
	out.Body.Queued = true
	return out, nil
}

func (s *Server) listInterests(ctx context.Context, _ *struct{}) (*interestListOutput, error) {
	rows, err := s.q.ListInterestTerms(ctx, userID(ctx))
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	out := &interestListOutput{}
	out.Body.Items = make([]InterestTerm, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, InterestTerm{Term: r.Term, Weight: r.Weight, Mode: r.Mode})
	}
	return out, nil
}

// NormalizeTerm trims a term and lowercases it, matching the extractor.
func NormalizeTerm(t string) string { return strings.ToLower(strings.TrimSpace(t)) }

func (s *Server) putInterest(ctx context.Context, in *putInterestInput) (*interestOutput, error) {
	term := NormalizeTerm(in.Term)
	if term == "" || utf8.RuneCountInString(term) > 64 {
		return nil, huma.Error422UnprocessableEntity("term must be 1 to 64 characters")
	}
	uid := userID(ctx)
	if in.Body.Mode == "auto" {
		if _, err := s.q.GetInterestTerm(ctx, db.GetInterestTermParams{UserID: uid, Term: term}); err != nil {
			if isNoRows(err) {
				return nil, notFound("interest term")
			}
			return nil, s.internalError(ctx, err)
		}
	}
	r, err := s.q.UpsertInterestTermMode(ctx, db.UpsertInterestTermModeParams{UserID: uid, Term: term, Mode: in.Body.Mode})
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	return &interestOutput{Body: InterestTerm{Term: r.Term, Weight: r.Weight, Mode: r.Mode}}, nil
}
