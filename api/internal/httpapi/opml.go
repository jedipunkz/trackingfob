package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
	"github.com/jedipunkz/trackingfob/api/internal/opml"

	"github.com/danielgtaylor/huma/v2"
)

const (
	maxOPMLBytes = 2 << 20
	maxOPMLItems = 5000
)

type opmlImportInput struct {
	RawBody []byte `contentType:"text/x-opml"`
}

type opmlImportOutput struct {
	Body struct {
		Imported int      `json:"imported"`
		Skipped  int      `json:"skipped"`
		Errors   []string `json:"errors" nullable:"false"`
	}
}

type opmlExportOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

func (s *Server) registerOPML() {
	tags := []string{"opml"}
	register(s, op{id: "import-opml", method: http.MethodPost, path: "/opml/import", summary: "Import OPML",
		description: "Body is an OPML document (text/x-opml or application/xml, at most 2 MiB). Feeds are fetched later by the fetcher. " +
			"First-level outlines with children become folders.",
		tags: tags, status: http.StatusOK, auth: true, maxBody: maxOPMLBytes,
		errors: []int{http.StatusBadRequest, http.StatusRequestEntityTooLarge}}, s.importOPML)
	register(s, op{id: "export-opml", method: http.MethodGet, path: "/opml/export", summary: "Export OPML",
		tags: tags, status: http.StatusOK, auth: true}, s.exportOPML)
}

func (s *Server) importOPML(ctx context.Context, in *opmlImportInput) (*opmlImportOutput, error) {
	items, err := opml.Parse(in.RawBody)
	if err != nil {
		return nil, huma.Error400BadRequest("invalid OPML document")
	}
	if len(items) > maxOPMLItems {
		return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("too many feeds (max %d)", maxOPMLItems))
	}
	uid := userID(ctx)
	out := &opmlImportOutput{}
	out.Body.Errors = []string{}
	err = s.tx(ctx, func(q *db.Queries) error {
		folders, err := q.ListFolders(ctx, uid)
		if err != nil {
			return err
		}
		byName := map[string]uuid.UUID{}
		for _, f := range folders {
			byName[f.Name] = f.ID
		}
		for _, it := range items {
			u, err := feed.NormalizeURL(it.XMLURL)
			if err != nil {
				out.Body.Errors = append(out.Body.Errors, it.XMLURL+": invalid URL")
				continue
			}
			var folderID *uuid.UUID
			if name := strings.TrimSpace(it.Folder); name != "" {
				if r := []rune(name); len(r) > maxNameRunes {
					name = string(r[:maxNameRunes])
				}
				id, ok := byName[name]
				if !ok {
					f, err := q.CreateFolder(ctx, db.CreateFolderParams{UserID: uid, Name: name})
					if err != nil {
						return err
					}
					id = f.ID
					byName[name] = id
				}
				folderID = &id
			}
			f, err := q.InsertFeed(ctx, db.InsertFeedParams{Url: u, Title: it.Title})
			if err != nil {
				return err
			}
			_, err = s.createSubscriptionRow(ctx, q, uid, f.ID, folderID, nil)
			if err == errAlreadySubscribed { //nolint:errorlint // Sentinel value.
				out.Body.Skipped++
				continue
			}
			if err != nil {
				return err
			}
			out.Body.Imported++
		}
		return nil
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	return out, nil
}

func (s *Server) exportOPML(ctx context.Context, _ *struct{}) (*opmlExportOutput, error) {
	uid := userID(ctx)
	folders, err := s.q.ListFolders(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	subs, err := s.q.ListSubscriptions(ctx, uid)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	idx := map[uuid.UUID]int{}
	out := make([]opml.Folder, 0, len(folders))
	for i, f := range folders {
		idx[f.ID] = i
		out = append(out, opml.Folder{Name: f.Name})
	}
	var unfiled []opml.Feed
	for _, sub := range subs {
		fd := opml.Feed{Title: displayTitle(sub.TitleOverride, sub.FeedTitle, sub.FeedUrl), XMLURL: sub.FeedUrl}
		if sub.SiteUrl != nil {
			fd.HTMLURL = *sub.SiteUrl
		}
		if sub.FolderID != nil {
			if i, ok := idx[*sub.FolderID]; ok {
				out[i].Feeds = append(out[i].Feeds, fd)
				continue
			}
		}
		unfiled = append(unfiled, fd)
	}
	body, err := opml.Export("trackingfob subscriptions", out, unfiled, s.now())
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	return &opmlExportOutput{
		ContentType:        "text/x-opml; charset=utf-8",
		ContentDisposition: `attachment; filename="trackingfob.opml"`,
		Body:               body,
	}, nil
}
