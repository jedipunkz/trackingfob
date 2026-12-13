package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
	"github.com/jedipunkz/trackingfob/api/internal/safehttp"
)

// subscribeTimeout bounds the initial fetch of POST /subscriptions.
const subscribeTimeout = 30 * time.Second

const maxNameRunes = 100

type IDPath struct {
	ID string `path:"id" doc:"UUID"`
}

type FolderBody struct {
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"400"`
	}
}

type createFolderInput = FolderBody

type renameFolderInput struct {
	IDPath
	FolderBody
}

type folderOutput struct{ Body Folder }

type folderListOutput struct {
	Body struct {
		Items []Folder `json:"items" nullable:"false"`
	}
}

type folderOrderInput struct {
	Body struct {
		FolderIDs []string `json:"folder_ids" nullable:"false"`
	}
}

type subscriptionOrderInput struct {
	ID   string `path:"id" doc:"Folder UUID, or \"none\" for unfiled subscriptions"`
	Body struct {
		SubscriptionIDs []string `json:"subscription_ids" nullable:"false"`
	}
}

type subscriptionOutput struct{ Body Subscription }

type subscriptionListOutput struct {
	Body struct {
		Items []Subscription `json:"items" nullable:"false"`
	}
}

type createSubscriptionInput struct {
	Body struct {
		URL           string  `json:"url" minLength:"1" maxLength:"2048"`
		FolderID      *string `json:"folder_id,omitempty"`
		TitleOverride *string `json:"title_override,omitempty" maxLength:"400"`
	}
}

type patchSubscriptionInput struct {
	IDPath
	Body struct {
		TitleOverride *string `json:"title_override,omitempty" maxLength:"400" doc:"\"\" clears it"`
		FolderID      *string `json:"folder_id,omitempty" doc:"\"\" moves the subscription to unfiled"`
	}
}

type menuOutput struct{ Body Menu }

func (s *Server) registerFolders() {
	tags := []string{"folders"}
	register(s, op{id: "list-folders", method: http.MethodGet, path: "/folders", summary: "List folders",
		tags: tags, status: http.StatusOK, auth: true}, s.listFolders)
	register(s, op{id: "create-folder", method: http.MethodPost, path: "/folders", summary: "Create a folder",
		tags: tags, status: http.StatusCreated, auth: true,
		errors: []int{http.StatusConflict, http.StatusUnprocessableEntity}}, s.createFolder)
	register(s, op{id: "rename-folder", method: http.MethodPatch, path: "/folders/{id}", summary: "Rename a folder",
		tags: tags, status: http.StatusOK, auth: true,
		errors: []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity}}, s.renameFolder)
	register(s, op{id: "delete-folder", method: http.MethodDelete, path: "/folders/{id}", summary: "Delete a folder",
		description: "Subscriptions in the folder become unfiled.",
		tags:        tags, status: http.StatusNoContent, auth: true, errors: []int{http.StatusNotFound}}, s.deleteFolder)
	register(s, op{id: "order-folders", method: http.MethodPut, path: "/folders/order", summary: "Reorder folders",
		tags: tags, status: http.StatusNoContent, auth: true, errors: []int{http.StatusUnprocessableEntity}}, s.orderFolders)
	register(s, op{id: "order-subscriptions", method: http.MethodPut, path: "/folders/{id}/subscriptions/order",
		summary: "Reorder the subscriptions of a folder", tags: tags, status: http.StatusNoContent, auth: true,
		errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity}}, s.orderSubscriptions)
	register(s, op{id: "get-menu", method: http.MethodGet, path: "/menu", summary: "Left menu data",
		tags: []string{"menu"}, status: http.StatusOK, auth: true}, s.getMenu)
}

func (s *Server) registerSubscriptions() {
	tags := []string{"subscriptions"}
	register(s, op{id: "list-subscriptions", method: http.MethodGet, path: "/subscriptions", summary: "List subscriptions",
		tags: tags, status: http.StatusOK, auth: true}, s.listSubscriptions)
	register(s, op{id: "create-subscription", method: http.MethodPost, path: "/subscriptions", summary: "Subscribe to a URL",
		description: "Fetches the URL. A feed is subscribed directly; an HTML page is searched for <link rel=\"alternate\"> " +
			"feeds. Several feeds return 409 with the feed URLs in details; none returns 422. The first fetch is stored before responding.",
		tags: tags, status: http.StatusCreated, auth: true,
		errors: []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity}}, s.createSubscription)
	register(s, op{id: "patch-subscription", method: http.MethodPatch, path: "/subscriptions/{id}", summary: "Update a subscription",
		tags: tags, status: http.StatusOK, auth: true,
		errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity}}, s.patchSubscription)
	register(s, op{id: "delete-subscription", method: http.MethodDelete, path: "/subscriptions/{id}", summary: "Unsubscribe",
		tags: tags, status: http.StatusNoContent, auth: true, errors: []int{http.StatusNotFound}}, s.deleteSubscription)
}

func validName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", huma.Error422UnprocessableEntity("name must not be empty")
	}
	if utf8.RuneCountInString(n) > maxNameRunes {
		return "", huma.Error422UnprocessableEntity("name is too long")
	}
	return n, nil
}

// unreadCounts returns unread counts per subscription ID.
func (s *Server) unreadCounts(ctx context.Context, uid uuid.UUID) (map[uuid.UUID]int64, error) {
	rows, err := s.q.SubscriptionUnreadCounts(ctx, uid)
	if err != nil {
		return nil, err
	}
	m := make(map[uuid.UUID]int64, len(rows))
	for _, r := range rows {
		m[r.SubscriptionID] = r.Unread
	}
	return m, nil
}

// folderList builds the folders with unread counts.
func (s *Server) folderList(ctx context.Context, uid uuid.UUID, subs []db.ListSubscriptionsRow, counts map[uuid.UUID]int64) ([]Folder, error) {
	folders, err := s.q.ListFolders(ctx, uid)
	if err != nil {
		return nil, err
	}
	perFolder := map[uuid.UUID]int64{}
	for _, sub := range subs {
		if sub.FolderID != nil {
			perFolder[*sub.FolderID] += counts[sub.ID]
		}
	}
	out := make([]Folder, 0, len(folders))
	for _, f := range folders {
		out = append(out, Folder{ID: f.ID.String(), Name: f.Name, SortOrder: f.SortOrder, UnreadCount: perFolder[f.ID]})
	}
	return out, nil
}

func (s *Server) listFolders(ctx context.Context, _ *struct{}) (*folderListOutput, error) {
	uid := userID(ctx)
	subs, err := s.q.ListSubscriptions(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	counts, err := s.unreadCounts(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	items, err := s.folderList(ctx, uid, subs, counts)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	out := &folderListOutput{}
	out.Body.Items = items
	return out, nil
}

func (s *Server) folderWithCount(ctx context.Context, f db.Folder) (*folderOutput, error) {
	counts, err := s.unreadCounts(ctx, f.UserID)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	subs, err := s.q.ListSubscriptionIDsInFolder(ctx, db.ListSubscriptionIDsInFolderParams{UserID: f.UserID, FolderID: &f.ID})
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	var n int64
	for _, id := range subs {
		n += counts[id]
	}
	return &folderOutput{Body: Folder{ID: f.ID.String(), Name: f.Name, SortOrder: f.SortOrder, UnreadCount: n}}, nil
}

func (s *Server) createFolder(ctx context.Context, in *createFolderInput) (*folderOutput, error) {
	name, err := validName(in.Body.Name)
	if err != nil {
		return nil, err
	}
	f, err := s.q.CreateFolder(ctx, db.CreateFolderParams{UserID: userID(ctx), Name: name})
	if isUniqueViolation(err) {
		return nil, huma.Error409Conflict("a folder with this name already exists")
	}
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	return &folderOutput{Body: Folder{ID: f.ID.String(), Name: f.Name, SortOrder: f.SortOrder}}, nil
}

func (s *Server) renameFolder(ctx context.Context, in *renameFolderInput) (*folderOutput, error) {
	id, ok := parseUUID(in.ID)
	if !ok {
		return nil, notFound("folder")
	}
	name, err := validName(in.Body.Name)
	if err != nil {
		return nil, err
	}
	f, err := s.q.RenameFolder(ctx, db.RenameFolderParams{ID: id, UserID: userID(ctx), Name: name})
	switch {
	case isNoRows(err):
		return nil, notFound("folder")
	case isUniqueViolation(err):
		return nil, huma.Error409Conflict("a folder with this name already exists")
	case err != nil:
		return nil, s.internalError(ctx, err)
	}
	return s.folderWithCount(ctx, f)
}

func (s *Server) deleteFolder(ctx context.Context, in *IDPath) (*struct{}, error) {
	id, ok := parseUUID(in.ID)
	if !ok {
		return nil, notFound("folder")
	}
	uid := userID(ctx)
	err := s.tx(ctx, func(q *db.Queries) error {
		subs, err := q.ListSubscriptionIDsInFolder(ctx, db.ListSubscriptionIDsInFolderParams{UserID: uid, FolderID: &id})
		if err != nil {
			return err
		}
		if _, err := q.GetFolder(ctx, db.GetFolderParams{ID: id, UserID: uid}); err != nil {
			if isNoRows(err) {
				return notFound("folder")
			}
			return err
		}
		// Move the subscriptions to the end of "unfiled", keeping their order.
		for _, sid := range subs {
			if err := q.MoveSubscription(ctx, db.MoveSubscriptionParams{ID: sid, UserID: uid}); err != nil {
				return err
			}
		}
		_, err = q.DeleteFolder(ctx, db.DeleteFolderParams{ID: id, UserID: uid})
		return err
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	return nil, nil
}

// sameSet reports whether ids is exactly a permutation of want.
func sameSet(ids []uuid.UUID, want []uuid.UUID) bool {
	if len(ids) != len(want) {
		return false
	}
	m := make(map[uuid.UUID]bool, len(want))
	for _, w := range want {
		m[w] = true
	}
	for _, id := range ids {
		if !m[id] {
			return false
		}
		delete(m, id)
	}
	return len(m) == 0
}

func parseUUIDs(ss []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(ss))
	for _, s := range ss {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("invalid id: " + s)
		}
		out = append(out, id)
	}
	return out, nil
}

func (s *Server) orderFolders(ctx context.Context, in *folderOrderInput) (*struct{}, error) {
	ids, err := parseUUIDs(in.Body.FolderIDs)
	if err != nil {
		return nil, err
	}
	uid := userID(ctx)
	err = s.tx(ctx, func(q *db.Queries) error {
		folders, err := q.ListFolders(ctx, uid)
		if err != nil {
			return err
		}
		existing := make([]uuid.UUID, 0, len(folders))
		for _, f := range folders {
			existing = append(existing, f.ID)
		}
		if !sameSet(ids, existing) {
			return huma.Error422UnprocessableEntity("folder_ids must list every folder exactly once")
		}
		for i, id := range ids {
			if err := q.SetFolderSortOrder(ctx, db.SetFolderSortOrderParams{ID: id, UserID: uid, SortOrder: int32(i)}); err != nil { //nolint:gosec // Bounded by the folder count.
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	return nil, nil
}

// folderParam parses a folder reference where "none" means unfiled.
func folderParam(s string) (id *uuid.UUID, unfiled bool, ok bool) {
	if s == "none" {
		return nil, true, true
	}
	u, err := uuid.Parse(s)
	if err != nil {
		return nil, false, false
	}
	return &u, false, true
}

func (s *Server) orderSubscriptions(ctx context.Context, in *subscriptionOrderInput) (*struct{}, error) {
	folderID, _, ok := folderParam(in.ID)
	if !ok {
		return nil, notFound("folder")
	}
	ids, err := parseUUIDs(in.Body.SubscriptionIDs)
	if err != nil {
		return nil, err
	}
	uid := userID(ctx)
	err = s.tx(ctx, func(q *db.Queries) error {
		if folderID != nil {
			if _, err := q.GetFolder(ctx, db.GetFolderParams{ID: *folderID, UserID: uid}); err != nil {
				if isNoRows(err) {
					return notFound("folder")
				}
				return err
			}
		}
		existing, err := q.ListSubscriptionIDsInFolder(ctx, db.ListSubscriptionIDsInFolderParams{UserID: uid, FolderID: folderID})
		if err != nil {
			return err
		}
		if !sameSet(ids, existing) {
			return huma.Error422UnprocessableEntity("subscription_ids must list every subscription of the folder exactly once")
		}
		for i, id := range ids {
			if err := q.SetSubscriptionSortOrder(ctx, db.SetSubscriptionSortOrderParams{ID: id, UserID: uid, SortOrder: int32(i)}); err != nil { //nolint:gosec // Bounded by the subscription count.
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	return nil, nil
}

func (s *Server) listSubscriptions(ctx context.Context, _ *struct{}) (*subscriptionListOutput, error) {
	uid := userID(ctx)
	subs, err := s.q.ListSubscriptions(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	counts, err := s.unreadCounts(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	out := &subscriptionListOutput{}
	out.Body.Items = make([]Subscription, 0, len(subs))
	for _, sub := range subs {
		out.Body.Items = append(out.Body.Items, toSubscription(sub, counts[sub.ID]))
	}
	return out, nil
}

// subscription loads one subscription with its unread count.
func (s *Server) subscription(ctx context.Context, uid, id uuid.UUID) (*subscriptionOutput, error) {
	r, err := s.q.GetSubscription(ctx, db.GetSubscriptionParams{ID: id, UserID: uid})
	if isNoRows(err) {
		return nil, notFound("subscription")
	}
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	counts, err := s.unreadCounts(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	return &subscriptionOutput{Body: toSubscription(db.ListSubscriptionsRow(r), counts[id])}, nil
}

// errAlreadySubscribed is returned by subscribe when the user already has the
// feed. It is built with NewError directly: package-level variables are
// initialized before init() replaces huma.NewError.
var errAlreadySubscribed = NewError(http.StatusConflict, "already subscribed to this feed")

// subscribe implements POST /subscriptions: resolve the URL to a feed, fetch
// it and create the subscription.
func (s *Server) subscribe(ctx context.Context, uid uuid.UUID, rawURL string, folderID *uuid.UUID, title *string) (uuid.UUID, error) {
	if folderID != nil {
		if _, err := s.q.GetFolder(ctx, db.GetFolderParams{ID: *folderID, UserID: uid}); err != nil {
			if isNoRows(err) {
				return uuid.Nil, notFound("folder")
			}
			return uuid.Nil, s.internalError(ctx, err)
		}
	}
	norm, err := feed.NormalizeURL(rawURL)
	if err != nil {
		return uuid.Nil, huma.Error422UnprocessableEntity(err.Error())
	}
	// A feed that is already known and fetched is subscribed without fetching.
	if f, err := s.q.GetFeedByURL(ctx, norm); err == nil && f.LastFetchedAt != nil {
		return s.createSubscriptionRow(ctx, s.q, uid, f.ID, folderID, title)
	} else if err != nil && !isNoRows(err) {
		return uuid.Nil, s.internalError(ctx, err)
	}

	fctx, cancel := context.WithTimeout(ctx, subscribeTimeout)
	defer cancel()
	r, err := s.feeds.Resolve(fctx, norm)
	if err != nil {
		return uuid.Nil, s.resolveError(ctx, err)
	}
	var subID uuid.UUID
	err = s.tx(ctx, func(q *db.Queries) error {
		f, err := q.InsertFeed(ctx, db.InsertFeedParams{Url: r.URL, Title: ""})
		if err != nil {
			return err
		}
		subID, err = s.createSubscriptionRow(ctx, q, uid, f.ID, folderID, title)
		if err != nil {
			return err
		}
		_, err = s.feeds.Store(ctx, q, f.ID, r)
		return err
	})
	if err != nil {
		return uuid.Nil, s.apiError(ctx, err)
	}
	return subID, nil
}

func (s *Server) createSubscriptionRow(ctx context.Context, q *db.Queries, uid, feedID uuid.UUID, folderID *uuid.UUID, title *string) (uuid.UUID, error) {
	id, err := q.CreateSubscription(ctx, db.CreateSubscriptionParams{UserID: uid, FeedID: feedID, FolderID: folderID, TitleOverride: title})
	if isNoRows(err) {
		return uuid.Nil, errAlreadySubscribed
	}
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// resolveError maps feed resolution failures to API errors.
func (s *Server) resolveError(ctx context.Context, err error) error {
	var multi *feed.MultipleFeedsError
	var fe *feed.FetchError
	switch {
	case errors.As(err, &multi):
		errs := make([]error, 0, len(multi.URLs))
		for _, u := range multi.URLs {
			errs = append(errs, errors.New(u))
		}
		return huma.Error409Conflict("multiple feeds found; choose one and retry with its URL", errs...)
	case errors.Is(err, feed.ErrNoFeedFound):
		return huma.Error422UnprocessableEntity("no feed found at this URL")
	case errors.Is(err, feed.ErrNotFeed):
		return huma.Error422UnprocessableEntity("the URL is not a valid RSS, Atom or JSON feed")
	case errors.Is(err, feed.ErrInvalidURL):
		return huma.Error422UnprocessableEntity(err.Error())
	case errors.As(err, &fe):
		return huma.Error422UnprocessableEntity("could not fetch the URL: " + fe.Error())
	case errors.Is(err, safehttp.ErrBlockedAddress):
		return huma.Error422UnprocessableEntity("the URL points to a non-public address")
	case errors.Is(err, safehttp.ErrBodyTooLarge):
		return huma.Error422UnprocessableEntity("the response is too large")
	case errors.Is(err, context.DeadlineExceeded):
		return huma.Error422UnprocessableEntity("fetching the URL timed out")
	case errors.Is(err, context.Canceled):
		return s.internalError(ctx, err)
	default:
		s.log.InfoContext(ctx, "subscribe: fetch failed", "err", err)
		return huma.Error422UnprocessableEntity("could not fetch the URL")
	}
}

func optionalString(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

func (s *Server) createSubscription(ctx context.Context, in *createSubscriptionInput) (*subscriptionOutput, error) {
	uid := userID(ctx)
	var folderID *uuid.UUID
	if f := optionalString(in.Body.FolderID); f != nil {
		id, ok := parseUUID(*f)
		if !ok {
			return nil, huma.Error422UnprocessableEntity("invalid folder_id")
		}
		folderID = &id
	}
	subID, err := s.subscribe(ctx, uid, in.Body.URL, folderID, optionalString(in.Body.TitleOverride))
	if err != nil {
		return nil, err
	}
	return s.subscription(ctx, uid, subID)
}

func (s *Server) patchSubscription(ctx context.Context, in *patchSubscriptionInput) (*subscriptionOutput, error) {
	id, ok := parseUUID(in.ID)
	if !ok {
		return nil, notFound("subscription")
	}
	uid := userID(ctx)
	err := s.tx(ctx, func(q *db.Queries) error {
		cur, err := q.GetSubscription(ctx, db.GetSubscriptionParams{ID: id, UserID: uid})
		if isNoRows(err) {
			return notFound("subscription")
		}
		if err != nil {
			return err
		}
		if in.Body.TitleOverride != nil {
			if err := q.UpdateSubscriptionTitle(ctx, db.UpdateSubscriptionTitleParams{
				ID: id, UserID: uid, TitleOverride: optionalString(in.Body.TitleOverride),
			}); err != nil {
				return err
			}
		}
		if in.Body.FolderID != nil {
			var target *uuid.UUID
			if f := strings.TrimSpace(*in.Body.FolderID); f != "" {
				fid, ok := parseUUID(f)
				if !ok {
					return huma.Error422UnprocessableEntity("invalid folder_id")
				}
				if _, err := q.GetFolder(ctx, db.GetFolderParams{ID: fid, UserID: uid}); err != nil {
					if isNoRows(err) {
						return notFound("folder")
					}
					return err
				}
				target = &fid
			}
			same := (target == nil && cur.FolderID == nil) || (target != nil && cur.FolderID != nil && *target == *cur.FolderID)
			if !same {
				if err := q.MoveSubscription(ctx, db.MoveSubscriptionParams{ID: id, UserID: uid, FolderID: target}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	return s.subscription(ctx, uid, id)
}

func (s *Server) deleteSubscription(ctx context.Context, in *IDPath) (*struct{}, error) {
	id, ok := parseUUID(in.ID)
	if !ok {
		return nil, notFound("subscription")
	}
	n, err := s.q.DeleteSubscription(ctx, db.DeleteSubscriptionParams{ID: id, UserID: userID(ctx)})
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	if n == 0 {
		return nil, notFound("subscription")
	}
	return nil, nil
}

func (s *Server) getMenu(ctx context.Context, _ *struct{}) (*menuOutput, error) {
	uid := userID(ctx)
	subs, err := s.q.ListSubscriptions(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	counts, err := s.unreadCounts(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	folders, err := s.q.ListFolders(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	starred, err := s.q.StarredCount(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	recs, err := s.q.CountNewCandidates(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	m := Menu{StarredCount: starred, RecommendationsNew: recs, Folders: make([]MenuFolder, 0, len(folders))}
	m.Unfiled.Subscriptions = []MenuSubscription{}
	idx := map[uuid.UUID]int{}
	for i, f := range folders {
		idx[f.ID] = i
		m.Folders = append(m.Folders, MenuFolder{ID: f.ID.String(), Name: f.Name, SortOrder: f.SortOrder, Subscriptions: []MenuSubscription{}})
	}
	// ListSubscriptions is ordered by sort_order within each folder.
	for _, sub := range subs {
		n := counts[sub.ID]
		ms := MenuSubscription{
			ID: sub.ID.String(), FeedID: sub.FeedID.String(),
			Title:   displayTitle(sub.TitleOverride, sub.FeedTitle, sub.FeedUrl),
			SiteURL: sub.SiteUrl, UnreadCount: n, HasError: sub.LastError != nil,
		}
		m.AllUnread += n
		if sub.FolderID != nil {
			if i, ok := idx[*sub.FolderID]; ok {
				m.Folders[i].Subscriptions = append(m.Folders[i].Subscriptions, ms)
				m.Folders[i].UnreadCount += n
				continue
			}
		}
		m.Unfiled.Subscriptions = append(m.Unfiled.Subscriptions, ms)
		m.Unfiled.UnreadCount += n
	}
	return &menuOutput{Body: m}, nil
}
