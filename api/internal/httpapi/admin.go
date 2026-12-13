package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/jedipunkz/trackingfob/api/internal/auth"
	"github.com/jedipunkz/trackingfob/api/internal/db"
)

type createInviteInput struct {
	Body *struct {
		Email *string `json:"email,omitempty" maxLength:"254" doc:"Only this email can register with the code"`
	} `required:"false"`
}

type createInviteOutput struct {
	Body struct {
		Invite Invite `json:"invite"`
		Code   string `json:"code" doc:"Plain invite code. Returned only in this response."`
	}
}

type inviteListOutput struct {
	Body struct {
		Items []Invite `json:"items" nullable:"false"`
	}
}

func (s *Server) registerAdmin() {
	tags := []string{"admin"}
	register(s, op{id: "list-invites", method: http.MethodGet, path: "/admin/invites", summary: "List invite codes",
		tags: tags, status: http.StatusOK, auth: true, errors: []int{http.StatusForbidden}}, s.listInvites)
	register(s, op{id: "create-invite", method: http.MethodPost, path: "/admin/invites", summary: "Issue an invite code",
		tags: tags, status: http.StatusCreated, auth: true,
		errors: []int{http.StatusForbidden, http.StatusUnprocessableEntity}}, s.createInvite)
	register(s, op{id: "delete-invite", method: http.MethodDelete, path: "/admin/invites/{id}", summary: "Revoke an unused invite code",
		tags: tags, status: http.StatusNoContent, auth: true,
		errors: []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict}}, s.deleteInvite)
}

// requireAdmin checks is_admin in the database (not in the token), so that a
// demoted admin loses access immediately.
func (s *Server) requireAdmin(ctx context.Context) (db.User, error) {
	u, err := s.currentUser(ctx)
	if err != nil {
		return u, err
	}
	if !u.IsAdmin {
		return u, huma.Error403Forbidden("administrator only")
	}
	return u, nil
}

func (s *Server) toInvite(r db.GetInviteRow) Invite {
	return Invite{
		ID: r.ID.String(), Email: r.Email, Status: inviteStatus(r.UsedAt, r.ExpiresAt, s.now()),
		CreatedAt: ts(r.CreatedAt), ExpiresAt: ts(r.ExpiresAt), UsedAt: tsPtr(r.UsedAt), UsedByEmail: r.UsedByEmail,
	}
}

func (s *Server) listInvites(ctx context.Context, _ *struct{}) (*inviteListOutput, error) {
	if _, err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}
	rows, err := s.q.ListInvites(ctx)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	out := &inviteListOutput{}
	out.Body.Items = make([]Invite, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, s.toInvite(db.GetInviteRow(r)))
	}
	return out, nil
}

func (s *Server) createInvite(ctx context.Context, in *createInviteInput) (*createInviteOutput, error) {
	admin, err := s.requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	var email *string
	if in.Body != nil && in.Body.Email != nil && strings.TrimSpace(*in.Body.Email) != "" {
		e, err := auth.NormalizeEmail(*in.Body.Email)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("invalid email address")
		}
		email = &e
	}
	code, hash, err := auth.NewInviteCode()
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	inv, err := s.q.CreateInvite(ctx, db.CreateInviteParams{
		CodeHash: hash, Email: email, CreatedBy: &admin.ID, ExpiresAt: s.now().Add(auth.InviteTTL),
	})
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	out := &createInviteOutput{}
	out.Body.Code = code
	out.Body.Invite = s.toInvite(db.GetInviteRow{
		ID: inv.ID, Email: inv.Email, ExpiresAt: inv.ExpiresAt, UsedAt: inv.UsedAt, CreatedAt: inv.CreatedAt,
	})
	return out, nil
}

func (s *Server) deleteInvite(ctx context.Context, in *IDPath) (*struct{}, error) {
	if _, err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}
	id, ok := parseUUID(in.ID)
	if !ok {
		return nil, notFound("invite")
	}
	err := s.tx(ctx, func(q *db.Queries) error {
		inv, err := q.GetInviteForUpdate(ctx, id)
		if isNoRows(err) {
			return notFound("invite")
		}
		if err != nil {
			return err
		}
		if inv.UsedAt != nil {
			return huma.Error409Conflict("invite code already used")
		}
		return q.DeleteInvite(ctx, id)
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	return nil, nil
}
