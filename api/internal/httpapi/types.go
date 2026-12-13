package httpapi

import (
	"time"

	"github.com/google/uuid"

	"github.com/jedipunkz/trackingfob/api/internal/db"
)

// API types of docs/api.md section 2. IDs are strings (UUID) except entry IDs.
// Fields without a value are null, never omitted.

// User is the current user.
type User struct {
	ID                    string    `json:"id" format:"uuid"`
	Email                 string    `json:"email" format:"email"`
	IsAdmin               bool      `json:"is_admin"`
	DiscoveryEnabled      bool      `json:"discovery_enabled"`
	ExternalSearchEnabled bool      `json:"external_search_enabled"`
	MastodonInstance      *string   `json:"mastodon_instance"`
	CreatedAt             time.Time `json:"created_at"`
}

// TokenResponse is returned by register, login and refresh.
type TokenResponse struct {
	AccessToken           string    `json:"access_token"`
	AccessTokenExpiresAt  time.Time `json:"access_token_expires_at"`
	RefreshToken          string    `json:"refresh_token"`
	RefreshTokenExpiresAt time.Time `json:"refresh_token_expires_at"`
	User                  User      `json:"user"`
}

// Folder is a folder with its unread count.
type Folder struct {
	ID          string `json:"id" format:"uuid"`
	Name        string `json:"name"`
	SortOrder   int32  `json:"sort_order"`
	UnreadCount int64  `json:"unread_count"`
}

// Subscription is a user's subscription to a feed.
type Subscription struct {
	ID            string     `json:"id" format:"uuid"`
	FeedID        string     `json:"feed_id" format:"uuid"`
	FeedURL       string     `json:"feed_url"`
	SiteURL       *string    `json:"site_url"`
	Title         string     `json:"title" doc:"title_override if set, otherwise the feed title"`
	TitleOverride *string    `json:"title_override"`
	FolderID      *string    `json:"folder_id" format:"uuid"`
	SortOrder     int32      `json:"sort_order"`
	UnreadCount   int64      `json:"unread_count"`
	LastFetchedAt *time.Time `json:"last_fetched_at"`
	LastError     *string    `json:"last_error"`
	CreatedAt     time.Time  `json:"created_at"`
}

// Entry is an entry in a list.
type Entry struct {
	ID             int64     `json:"id"`
	FeedID         string    `json:"feed_id" format:"uuid"`
	SubscriptionID string    `json:"subscription_id" format:"uuid"`
	FeedTitle      string    `json:"feed_title"`
	URL            string    `json:"url"`
	Title          string    `json:"title"`
	Author         *string   `json:"author"`
	Summary        *string   `json:"summary" doc:"Plain text"`
	PublishedAt    time.Time `json:"published_at"`
	IsRead         bool      `json:"is_read"`
	IsStarred      bool      `json:"is_starred"`
}

// EntryDetail is an entry with its sanitized HTML body.
type EntryDetail struct {
	Entry
	ContentHTML *string `json:"content_html" doc:"Sanitized HTML"`
}

// EntryState is the read/starred state of an entry.
type EntryState struct {
	EntryID   int64     `json:"entry_id"`
	IsRead    bool      `json:"is_read"`
	IsStarred bool      `json:"is_starred"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Invite is an invite code without the code itself.
type Invite struct {
	ID          string     `json:"id" format:"uuid"`
	Email       *string    `json:"email"`
	Status      string     `json:"status" enum:"active,used,expired"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	UsedAt      *time.Time `json:"used_at"`
	UsedByEmail *string    `json:"used_by_email"`
}

// LinkedBy names a subscription that links to a candidate.
type LinkedBy struct {
	SubscriptionID string `json:"subscription_id" format:"uuid"`
	Title          string `json:"title"`
}

// SampleEntry is one of the latest entries of a candidate feed.
type SampleEntry struct {
	Title       string     `json:"title"`
	URL         string     `json:"url"`
	PublishedAt *time.Time `json:"published_at"`
}

// Candidate is a recommended feed.
type Candidate struct {
	ID            string        `json:"id" format:"uuid"`
	FeedURL       string        `json:"feed_url"`
	SiteURL       string        `json:"site_url"`
	Title         string        `json:"title"`
	Description   *string       `json:"description"`
	Score         float64       `json:"score"`
	Sources       []string      `json:"sources" nullable:"false"`
	LinkedBy      []LinkedBy    `json:"linked_by" nullable:"false" maxItems:"3"`
	MatchedTerms  []string      `json:"matched_terms" nullable:"false"`
	SampleEntries []SampleEntry `json:"sample_entries" nullable:"false"`
	Status        string        `json:"status" enum:"new,later"`
	DiscoveredAt  time.Time     `json:"discovered_at"`
}

// InterestTerm is an interest word.
type InterestTerm struct {
	Term   string  `json:"term"`
	Weight float64 `json:"weight"`
	Mode   string  `json:"mode" enum:"auto,pinned,excluded"`
}

// MenuSubscription is a subscription in the left menu.
type MenuSubscription struct {
	ID          string  `json:"id" format:"uuid"`
	FeedID      string  `json:"feed_id" format:"uuid"`
	Title       string  `json:"title"`
	SiteURL     *string `json:"site_url"`
	UnreadCount int64   `json:"unread_count"`
	HasError    bool    `json:"has_error"`
}

// MenuFolder is a folder in the left menu.
type MenuFolder struct {
	ID            string             `json:"id" format:"uuid"`
	Name          string             `json:"name"`
	SortOrder     int32              `json:"sort_order"`
	UnreadCount   int64              `json:"unread_count"`
	Subscriptions []MenuSubscription `json:"subscriptions" nullable:"false"`
}

// MenuUnfiled is the "unfiled" section of the left menu.
type MenuUnfiled struct {
	UnreadCount   int64              `json:"unread_count"`
	Subscriptions []MenuSubscription `json:"subscriptions" nullable:"false"`
}

// Menu is the response of GET /menu.
type Menu struct {
	AllUnread          int64        `json:"all_unread"`
	StarredCount       int64        `json:"starred_count"`
	RecommendationsNew int64        `json:"recommendations_new"`
	Folders            []MenuFolder `json:"folders" nullable:"false"`
	Unfiled            MenuUnfiled  `json:"unfiled"`
}

// ts normalizes a timestamp to UTC with second precision (RFC 3339).
func ts(t time.Time) time.Time { return t.UTC().Truncate(time.Second) }

func tsPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := ts(*t)
	return &v
}

func uuidPtrString(u *uuid.UUID) *string {
	if u == nil {
		return nil
	}
	s := u.String()
	return &s
}

func toUser(u db.User) User {
	return User{
		ID:                    u.ID.String(),
		Email:                 u.Email,
		IsAdmin:               u.IsAdmin,
		DiscoveryEnabled:      u.DiscoveryEnabled,
		ExternalSearchEnabled: u.ExternalSearchEnabled,
		MastodonInstance:      u.MastodonInstance,
		CreatedAt:             ts(u.CreatedAt),
	}
}

func displayTitle(override *string, feedTitle, feedURL string) string {
	if override != nil && *override != "" {
		return *override
	}
	if feedTitle != "" {
		return feedTitle
	}
	return feedURL
}

func toSubscription(r db.ListSubscriptionsRow, unread int64) Subscription {
	return Subscription{
		ID:            r.ID.String(),
		FeedID:        r.FeedID.String(),
		FeedURL:       r.FeedUrl,
		SiteURL:       r.SiteUrl,
		Title:         displayTitle(r.TitleOverride, r.FeedTitle, r.FeedUrl),
		TitleOverride: r.TitleOverride,
		FolderID:      uuidPtrString(r.FolderID),
		SortOrder:     r.SortOrder,
		UnreadCount:   unread,
		LastFetchedAt: tsPtr(r.LastFetchedAt),
		LastError:     r.LastError,
		CreatedAt:     ts(r.CreatedAt),
	}
}

func inviteStatus(usedAt *time.Time, expiresAt, now time.Time) string {
	switch {
	case usedAt != nil:
		return "used"
	case !expiresAt.After(now):
		return "expired"
	default:
		return "active"
	}
}
