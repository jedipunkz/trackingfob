package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/jedipunkz/trackingfob/api/internal/db"
)

// Cursor is a keyset position: a timestamp (microseconds) and an entry ID.
type Cursor struct {
	Time time.Time
	ID   int64
}

// errInvalidCursor is returned for cursors that cannot be decoded.
var errInvalidCursor = errors.New("invalid cursor")

// EncodeCursor returns the opaque cursor string.
func EncodeCursor(c Cursor) string {
	raw := strconv.FormatInt(c.Time.UnixMicro(), 10) + ":" + strconv.FormatInt(c.ID, 10)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeCursor parses a cursor produced by EncodeCursor.
func DecodeCursor(s string) (Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) > 64 {
		return Cursor{}, errInvalidCursor
	}
	ts, id, ok := strings.Cut(string(b), ":")
	if !ok {
		return Cursor{}, errInvalidCursor
	}
	us, err1 := strconv.ParseInt(ts, 10, 64)
	n, err2 := strconv.ParseInt(id, 10, 64)
	if err1 != nil || err2 != nil || n < 0 {
		return Cursor{}, errInvalidCursor
	}
	return Cursor{Time: time.UnixMicro(us).UTC(), ID: n}, nil
}

type listEntriesInput struct {
	Status   string `query:"status" enum:"unread,starred,all" default:"unread"`
	FeedID   string `query:"feed_id" doc:"Feed UUID"`
	FolderID string `query:"folder_id" doc:"Folder UUID, or \"none\" for unfiled"`
	Cursor   string `query:"cursor"`
	Limit    int    `query:"limit" minimum:"1" maximum:"100" default:"50"`
}

type entryListOutput struct {
	Body struct {
		Items      []Entry `json:"items" nullable:"false"`
		NextCursor *string `json:"next_cursor"`
	}
}

type entryIDPath struct {
	ID int64 `path:"id"`
}

type entryDetailOutput struct{ Body EntryDetail }

type stateItem struct {
	EntryID   int64 `json:"entry_id"`
	IsRead    *bool `json:"is_read,omitempty"`
	IsStarred *bool `json:"is_starred,omitempty"`
}

type updateStatesInput struct {
	Body struct {
		Items []stateItem `json:"items" maxItems:"500" nullable:"false"`
	}
}

type markAllReadInput struct {
	Body struct {
		FeedID   *string   `json:"feed_id,omitempty"`
		FolderID *string   `json:"folder_id,omitempty" doc:"Folder UUID, or \"none\" for unfiled"`
		Before   time.Time `json:"before" doc:"Entries published at or before this time are marked read"`
	}
}

type markAllReadOutput struct {
	Body struct {
		Updated int64 `json:"updated"`
	}
}

type unreadCountOutput struct {
	Body struct {
		Unread int64 `json:"unread"`
	}
}

func (s *Server) registerEntries() {
	tags := []string{"entries"}
	register(s, op{id: "list-entries", method: http.MethodGet, path: "/entries", summary: "List entries",
		description: "Ordered by published_at descending, then id descending.",
		tags:        tags, status: http.StatusOK, auth: true,
		errors: []int{http.StatusBadRequest, http.StatusUnprocessableEntity}}, s.listEntries)
	register(s, op{id: "get-entry", method: http.MethodGet, path: "/entries/{id}", summary: "Get an entry with its body",
		tags: tags, status: http.StatusOK, auth: true, errors: []int{http.StatusNotFound}}, s.getEntry)
	register(s, op{id: "update-entry-states", method: http.MethodPut, path: "/entries/state", summary: "Update read/starred states",
		description: "Omitted flags are unchanged. Unknown entries are ignored.",
		tags:        tags, status: http.StatusNoContent, auth: true, errors: []int{http.StatusUnprocessableEntity}}, s.updateStates)
	register(s, op{id: "mark-all-read", method: http.MethodPost, path: "/entries/mark-all-read", summary: "Mark entries read in bulk",
		tags: tags, status: http.StatusOK, auth: true, errors: []int{http.StatusUnprocessableEntity}}, s.markAllRead)
	register(s, op{id: "unread-count", method: http.MethodGet, path: "/unread-count", summary: "Total unread count",
		tags: tags, status: http.StatusOK, auth: true}, s.unreadCount)
}

// entryFilter parses feed_id / folder_id filters.
func entryFilter(feedID, folderID string) (feed *uuid.UUID, folder *uuid.UUID, unfiled bool, err error) {
	if feedID != "" {
		id, ok := parseUUID(feedID)
		if !ok {
			return nil, nil, false, huma.Error422UnprocessableEntity("invalid feed_id")
		}
		feed = &id
	}
	if folderID != "" {
		var ok bool
		folder, unfiled, ok = folderParam(folderID)
		if !ok {
			return nil, nil, false, huma.Error422UnprocessableEntity("invalid folder_id")
		}
	}
	return feed, folder, unfiled, nil
}

func (s *Server) listEntries(ctx context.Context, in *listEntriesInput) (*entryListOutput, error) {
	feedID, folderID, unfiled, err := entryFilter(in.FeedID, in.FolderID)
	if err != nil {
		return nil, err
	}
	p := db.ListEntriesParams{
		UserID:   userID(ctx),
		FeedID:   feedID,
		FolderID: folderID,
		Unfiled:  unfiled,
		Status:   in.Status,
		Lim:      int32(in.Limit + 1), //nolint:gosec // limit <= 100.
	}
	if in.Cursor != "" {
		c, err := DecodeCursor(in.Cursor)
		if err != nil {
			return nil, huma.Error400BadRequest("invalid cursor")
		}
		p.CursorPublishedAt = &c.Time
		p.CursorID = c.ID
	}
	rows, err := s.q.ListEntries(ctx, p)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	out := &entryListOutput{}
	out.Body.Items = make([]Entry, 0, len(rows))
	for i, r := range rows {
		if i == in.Limit {
			last := rows[i-1]
			c := EncodeCursor(Cursor{Time: last.PublishedAt, ID: last.ID})
			out.Body.NextCursor = &c
			break
		}
		out.Body.Items = append(out.Body.Items, Entry{
			ID: r.ID, FeedID: r.FeedID.String(), SubscriptionID: r.SubscriptionID.String(), FeedTitle: r.FeedTitle,
			URL: r.Url, Title: r.Title, Author: r.Author, Summary: r.Summary, PublishedAt: ts(r.PublishedAt),
			IsRead: r.IsRead, IsStarred: r.IsStarred,
		})
	}
	return out, nil
}

func (s *Server) getEntry(ctx context.Context, in *entryIDPath) (*entryDetailOutput, error) {
	r, err := s.q.GetEntry(ctx, db.GetEntryParams{ID: in.ID, UserID: userID(ctx)})
	if isNoRows(err) {
		return nil, notFound("entry")
	}
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	return &entryDetailOutput{Body: EntryDetail{
		Entry: Entry{
			ID: r.ID, FeedID: r.FeedID.String(), SubscriptionID: r.SubscriptionID.String(), FeedTitle: r.FeedTitle,
			URL: r.Url, Title: r.Title, Author: r.Author, Summary: r.Summary, PublishedAt: ts(r.PublishedAt),
			IsRead: r.IsRead, IsStarred: r.IsStarred,
		},
		ContentHTML: r.ContentHtml,
	}}, nil
}

func (s *Server) updateStates(ctx context.Context, in *updateStatesInput) (*struct{}, error) {
	uid := userID(ctx)
	err := s.tx(ctx, func(q *db.Queries) error {
		for _, it := range in.Body.Items {
			if it.IsRead == nil && it.IsStarred == nil {
				continue
			}
			if _, err := q.UpsertEntryState(ctx, db.UpsertEntryStateParams{
				UserID: uid, EntryID: it.EntryID, IsRead: it.IsRead, IsStarred: it.IsStarred,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	return nil, nil
}

func (s *Server) markAllRead(ctx context.Context, in *markAllReadInput) (*markAllReadOutput, error) {
	var feedID, folderID string
	if in.Body.FeedID != nil {
		feedID = *in.Body.FeedID
	}
	if in.Body.FolderID != nil {
		folderID = *in.Body.FolderID
	}
	fid, fold, unfiled, err := entryFilter(feedID, folderID)
	if err != nil {
		return nil, err
	}
	n, err := s.q.MarkAllRead(ctx, db.MarkAllReadParams{
		UserID: userID(ctx), Before: in.Body.Before, FeedID: fid, FolderID: fold, Unfiled: unfiled,
	})
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	out := &markAllReadOutput{}
	out.Body.Updated = n
	return out, nil
}

func (s *Server) unreadCount(ctx context.Context, _ *struct{}) (*unreadCountOutput, error) {
	n, err := s.q.TotalUnreadCount(ctx, userID(ctx))
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	out := &unreadCountOutput{}
	out.Body.Unread = n
	return out, nil
}

// Sync (docs/api.md 3.4).
const (
	syncPageSize      = 1000
	syncInitialWindow = 14 * 24 * time.Hour
	// syncSafetyMargin moves server_time back so that rows committed by
	// transactions that started before the response are not missed. Clients
	// may receive a few rows twice and must upsert.
	syncSafetyMargin = 30 * time.Second
)

type syncInput struct {
	Since  string `query:"since" doc:"RFC 3339 time from a previous server_time. Omit for the initial sync."`
	Cursor string `query:"cursor"`
}

type syncOutput struct {
	Body struct {
		ServerTime    time.Time      `json:"server_time"`
		Folders       []Folder       `json:"folders" nullable:"false"`
		Subscriptions []Subscription `json:"subscriptions" nullable:"false"`
		Entries       []Entry        `json:"entries" nullable:"false"`
		States        []EntryState   `json:"states" nullable:"false"`
		HasMore       bool           `json:"has_more"`
		NextCursor    *string        `json:"next_cursor"`
	}
}

func (s *Server) registerSync() {
	register(s, op{id: "sync", method: http.MethodGet, path: "/sync", summary: "Changes since a previous sync",
		description: "Entries ingested since `since` (initially the last 14 days), at most 1000 per page in ingestion order, " +
			"and read/starred states changed since `since`. Store server_time of the response with has_more=false as the next since.",
		tags: []string{"sync"}, status: http.StatusOK, auth: true, errors: []int{http.StatusBadRequest}}, s.sync)
}

func (s *Server) sync(ctx context.Context, in *syncInput) (*syncOutput, error) {
	uid := userID(ctx)
	now := s.now()
	serverTime := now.Add(-syncSafetyMargin).UTC().Truncate(time.Second)
	initial := in.Since == ""
	var since time.Time
	if initial {
		since = now.Add(-syncInitialWindow)
	} else {
		t, err := time.Parse(time.RFC3339, in.Since)
		if err != nil {
			return nil, huma.Error400BadRequest("invalid since: must be RFC 3339")
		}
		since = t
	}
	p := db.SyncEntriesParams{UserID: uid, Since: since, Lim: syncPageSize + 1}
	if in.Cursor != "" {
		c, err := DecodeCursor(in.Cursor)
		if err != nil {
			return nil, huma.Error400BadRequest("invalid cursor")
		}
		p.CursorFetchedAt = &c.Time
		p.CursorID = c.ID
	}
	out := &syncOutput{}
	b := &out.Body
	b.ServerTime = serverTime

	subs, err := s.q.ListSubscriptions(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	counts, err := s.unreadCounts(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	if b.Folders, err = s.folderList(ctx, uid, subs, counts); err != nil {
		return nil, s.internalError(ctx, err)
	}
	b.Subscriptions = make([]Subscription, 0, len(subs))
	for _, sub := range subs {
		b.Subscriptions = append(b.Subscriptions, toSubscription(sub, counts[sub.ID]))
	}

	rows, err := s.q.SyncEntries(ctx, p)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	b.Entries = make([]Entry, 0, min(len(rows), syncPageSize))
	for i, r := range rows {
		if i == syncPageSize {
			last := rows[i-1]
			c := EncodeCursor(Cursor{Time: last.FetchedAt, ID: last.ID})
			b.HasMore = true
			b.NextCursor = &c
			break
		}
		b.Entries = append(b.Entries, Entry{
			ID: r.ID, FeedID: r.FeedID.String(), SubscriptionID: r.SubscriptionID.String(), FeedTitle: r.FeedTitle,
			URL: r.Url, Title: r.Title, Author: r.Author, Summary: r.Summary, PublishedAt: ts(r.PublishedAt),
			IsRead: r.IsRead, IsStarred: r.IsStarred,
		})
	}

	b.States = []EntryState{}
	if initial {
		states, err := s.q.SyncStatesForRecentEntries(ctx, db.SyncStatesForRecentEntriesParams{UserID: uid, Since: since})
		if err != nil {
			return nil, s.internalError(ctx, err)
		}
		for _, st := range states {
			b.States = append(b.States, EntryState{EntryID: st.EntryID, IsRead: st.IsRead, IsStarred: st.IsStarred, UpdatedAt: ts(st.UpdatedAt)})
		}
	} else {
		states, err := s.q.SyncStates(ctx, db.SyncStatesParams{UserID: uid, Since: since})
		if err != nil {
			return nil, s.internalError(ctx, err)
		}
		for _, st := range states {
			b.States = append(b.States, EntryState{EntryID: st.EntryID, IsRead: st.IsRead, IsStarred: st.IsStarred, UpdatedAt: ts(st.UpdatedAt)})
		}
	}
	return out, nil
}
