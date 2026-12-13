package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/jedipunkz/trackingfob/api/internal/auth"
	"github.com/jedipunkz/trackingfob/api/internal/db"
)

// Account lockout (docs/design.md 4.2).
const (
	maxLoginFailures = 10
	lockDuration     = 15 * time.Minute
)

type registerInput struct {
	Body struct {
		Email      string `json:"email" maxLength:"254"`
		Password   string `json:"password" maxLength:"1024"`
		InviteCode string `json:"invite_code" maxLength:"128"`
	}
}

type loginInput struct {
	Body struct {
		Email    string `json:"email" maxLength:"254"`
		Password string `json:"password" maxLength:"1024"`
	}
}

type refreshInput struct {
	Body struct {
		RefreshToken string `json:"refresh_token" maxLength:"256"`
	}
}

type tokenOutput struct {
	Body TokenResponse
}

type userOutput struct {
	Body User
}

type patchMeInput struct {
	Body struct {
		DiscoveryEnabled      *bool   `json:"discovery_enabled,omitempty"`
		ExternalSearchEnabled *bool   `json:"external_search_enabled,omitempty"`
		MastodonInstance      *string `json:"mastodon_instance,omitempty" maxLength:"253" doc:"Host name only. \"\" clears it."`
	}
}

type passwordInput struct {
	Body struct {
		CurrentPassword string `json:"current_password" maxLength:"1024"`
		NewPassword     string `json:"new_password" maxLength:"1024"`
	}
}

func (s *Server) registerAuth() {
	tags := []string{"auth"}
	register(s, op{id: "register", method: http.MethodPost, path: "/auth/register", summary: "Register with an invite code",
		tags: tags, status: http.StatusCreated, rateLimited: true,
		errors: []int{http.StatusConflict, http.StatusUnprocessableEntity}}, s.register)
	register(s, op{id: "login", method: http.MethodPost, path: "/auth/login", summary: "Log in",
		tags: tags, status: http.StatusOK, rateLimited: true,
		errors: []int{http.StatusUnauthorized, http.StatusLocked}}, s.login)
	register(s, op{id: "refresh", method: http.MethodPost, path: "/auth/refresh", summary: "Rotate the refresh token",
		tags: tags, status: http.StatusOK, rateLimited: true, errors: []int{http.StatusUnauthorized}}, s.refresh)
	register(s, op{id: "logout", method: http.MethodPost, path: "/auth/logout", summary: "Revoke a refresh token",
		tags: tags, status: http.StatusNoContent, rateLimited: true, auth: true}, s.logout)
	register(s, op{id: "get-me", method: http.MethodGet, path: "/me", summary: "Get the current user",
		tags: []string{"me"}, status: http.StatusOK, auth: true}, s.getMe)
	register(s, op{id: "patch-me", method: http.MethodPatch, path: "/me", summary: "Update recommendation settings",
		tags: []string{"me"}, status: http.StatusOK, auth: true, errors: []int{http.StatusUnprocessableEntity}}, s.patchMe)
	register(s, op{id: "change-password", method: http.MethodPut, path: "/me/password", summary: "Change the password",
		description: "Revokes every refresh token of the user. A wrong current password returns 422.",
		tags:        []string{"me"}, status: http.StatusNoContent, auth: true, rateLimited: true,
		errors: []int{http.StatusUnprocessableEntity}}, s.changePassword)
}

// issueTokens creates a refresh token in family (a new family when nil) and an access token.
func (s *Server) issueTokens(ctx context.Context, q *db.Queries, u db.User, family *uuid.UUID) (*tokenOutput, error) {
	refresh, hash, err := auth.NewRefreshToken()
	if err != nil {
		return nil, err
	}
	fam := uuid.Must(uuid.NewV7())
	if family != nil {
		fam = *family
	}
	rt, err := q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		UserID:    u.ID,
		FamilyID:  fam,
		TokenHash: hash,
		ExpiresAt: s.now().Add(auth.RefreshTokenTTL),
	})
	if err != nil {
		return nil, err
	}
	access, exp, err := s.keys.Issue(u.ID)
	if err != nil {
		return nil, err
	}
	return &tokenOutput{Body: TokenResponse{
		AccessToken:           access,
		AccessTokenExpiresAt:  ts(exp),
		RefreshToken:          refresh,
		RefreshTokenExpiresAt: ts(rt.ExpiresAt),
		User:                  toUser(u),
	}}, nil
}

func (s *Server) register(ctx context.Context, in *registerInput) (*tokenOutput, error) {
	email, err := auth.NormalizeEmail(in.Body.Email)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("invalid email address")
	}
	if err := auth.ValidatePassword(in.Body.Password); err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	if strings.TrimSpace(in.Body.InviteCode) == "" {
		return nil, huma.Error422UnprocessableEntity("invite_code is required")
	}
	hash, err := auth.HashPassword(in.Body.Password)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	var out *tokenOutput
	err = s.tx(ctx, func(q *db.Queries) error {
		// Lock the invite row so that the same code cannot be used twice.
		inv, err := q.GetInviteByHashForUpdate(ctx, auth.HashInviteCode(in.Body.InviteCode))
		if isNoRows(err) {
			return huma.Error422UnprocessableEntity("invalid invite code")
		}
		if err != nil {
			return err
		}
		if inv.UsedAt != nil {
			return huma.Error409Conflict("invite code already used")
		}
		if !inv.ExpiresAt.After(s.now()) {
			return huma.Error422UnprocessableEntity("invite code expired")
		}
		if inv.Email != nil && *inv.Email != email {
			return huma.Error422UnprocessableEntity("invite code is bound to another email address")
		}
		u, err := q.CreateUser(ctx, db.CreateUserParams{Email: email, PasswordHash: hash})
		if isUniqueViolation(err) {
			return huma.Error409Conflict("email already registered")
		}
		if err != nil {
			return err
		}
		if err := q.MarkInviteUsed(ctx, db.MarkInviteUsedParams{ID: inv.ID, UsedBy: &u.ID}); err != nil {
			return err
		}
		out, err = s.issueTokens(ctx, q, u, nil)
		return err
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	s.log.InfoContext(ctx, "user registered", "user_id", out.Body.User.ID)
	return out, nil
}

// apiError passes huma errors through and maps the rest to 500/503.
func (s *Server) apiError(ctx context.Context, err error) error {
	var se huma.StatusError
	if errors.As(err, &se) {
		return se
	}
	return s.internalError(ctx, err)
}

func (s *Server) login(ctx context.Context, in *loginInput) (*tokenOutput, error) {
	unauthorized := huma.Error401Unauthorized("invalid email or password")
	email, emailErr := auth.NormalizeEmail(in.Body.Email)
	if len([]rune(in.Body.Password)) > auth.MaxPasswordLength {
		// Never hash oversized input; such a password cannot be valid.
		return nil, unauthorized
	}
	var u db.User
	found := false
	if emailErr == nil {
		var err error
		u, err = s.q.GetUserByEmail(ctx, email)
		switch {
		case err == nil:
			found = true
		case isNoRows(err):
		default:
			return nil, s.internalError(ctx, err)
		}
	}
	if !found {
		// Same work as a wrong password so that unknown emails cannot be
		// told apart by timing.
		_, _ = auth.VerifyPassword(in.Body.Password, auth.DummyHash)
		return nil, unauthorized
	}
	ok, err := auth.VerifyPassword(in.Body.Password, u.PasswordHash)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	if u.LockedUntil != nil && u.LockedUntil.After(s.now()) {
		return nil, huma.NewError(http.StatusLocked, "account temporarily locked after repeated login failures")
	}
	if !ok {
		if _, err := s.q.RecordLoginFailure(ctx, db.RecordLoginFailureParams{
			ID: u.ID, MaxFailures: maxLoginFailures, LockSeconds: int32(lockDuration / time.Second),
		}); err != nil {
			return nil, s.internalError(ctx, err)
		}
		return nil, unauthorized
	}
	var out *tokenOutput
	err = s.tx(ctx, func(q *db.Queries) error {
		if err := q.ResetLoginFailures(ctx, u.ID); err != nil {
			return err
		}
		var err error
		out, err = s.issueTokens(ctx, q, u, nil)
		return err
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	return out, nil
}

func (s *Server) refresh(ctx context.Context, in *refreshInput) (*tokenOutput, error) {
	unauthorized := huma.Error401Unauthorized("invalid or expired refresh token")
	if in.Body.RefreshToken == "" {
		return nil, unauthorized
	}
	var out *tokenOutput
	reused := false
	err := s.tx(ctx, func(q *db.Queries) error {
		rt, err := q.GetRefreshTokenForUpdate(ctx, auth.HashRefreshToken(in.Body.RefreshToken))
		if isNoRows(err) {
			return unauthorized
		}
		if err != nil {
			return err
		}
		if rt.RevokedAt != nil {
			// A revoked token was presented: assume theft and revoke the
			// whole family. The transaction must commit, so no error here.
			reused = true
			return q.RevokeRefreshTokenFamily(ctx, rt.FamilyID)
		}
		if !rt.ExpiresAt.After(s.now()) {
			return unauthorized
		}
		u, err := q.GetUserByID(ctx, rt.UserID)
		if err != nil {
			return err
		}
		if err := q.RevokeRefreshToken(ctx, rt.ID); err != nil {
			return err
		}
		out, err = s.issueTokens(ctx, q, u, &rt.FamilyID)
		return err
	})
	if err != nil {
		return nil, s.apiError(ctx, err)
	}
	if reused {
		s.log.WarnContext(ctx, "refresh token reuse detected; token family revoked")
		return nil, unauthorized
	}
	return out, nil
}

func (s *Server) logout(ctx context.Context, in *refreshInput) (*struct{}, error) {
	if in.Body.RefreshToken != "" {
		err := s.q.RevokeUserRefreshTokenFamilyByHash(ctx, db.RevokeUserRefreshTokenFamilyByHashParams{
			TokenHash: auth.HashRefreshToken(in.Body.RefreshToken),
			UserID:    userID(ctx),
		})
		if err != nil {
			return nil, s.internalError(ctx, err)
		}
	}
	return nil, nil
}

func (s *Server) currentUser(ctx context.Context) (db.User, error) {
	u, err := s.q.GetUserByID(ctx, userID(ctx))
	if isNoRows(err) {
		return u, huma.Error401Unauthorized("invalid or expired token")
	}
	if err != nil {
		return u, s.internalError(ctx, err)
	}
	return u, nil
}

func (s *Server) getMe(ctx context.Context, _ *struct{}) (*userOutput, error) {
	u, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	return &userOutput{Body: toUser(u)}, nil
}

var hostLabelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// validHostname accepts a DNS host name with at least two labels and no
// scheme, port, path or IP literal.
func validHostname(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	labels := strings.Split(h, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if !hostLabelRe.MatchString(l) {
			return false
		}
	}
	// The last label of a host name is never all digits (rejects IPv4 literals).
	tld := labels[len(labels)-1]
	return strings.Trim(tld, "0123456789") != ""
}

func (s *Server) patchMe(ctx context.Context, in *patchMeInput) (*userOutput, error) {
	p := db.UpdateUserSettingsParams{
		ID:                    userID(ctx),
		DiscoveryEnabled:      in.Body.DiscoveryEnabled,
		ExternalSearchEnabled: in.Body.ExternalSearchEnabled,
	}
	if m := in.Body.MastodonInstance; m != nil {
		p.SetMastodonInstance = true
		host := strings.ToLower(strings.TrimSpace(*m))
		if host != "" {
			if !validHostname(host) {
				return nil, huma.Error422UnprocessableEntity("mastodon_instance must be a host name such as mstdn.jp")
			}
			p.MastodonInstance = &host
		}
	}
	u, err := s.q.UpdateUserSettings(ctx, p)
	if isNoRows(err) {
		return nil, huma.Error401Unauthorized("invalid or expired token")
	}
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	return &userOutput{Body: toUser(u)}, nil
}

func (s *Server) changePassword(ctx context.Context, in *passwordInput) (*struct{}, error) {
	u, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	if len([]rune(in.Body.CurrentPassword)) > auth.MaxPasswordLength {
		return nil, huma.Error422UnprocessableEntity("current password is incorrect")
	}
	ok, err := auth.VerifyPassword(in.Body.CurrentPassword, u.PasswordHash)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	if !ok {
		return nil, huma.Error422UnprocessableEntity("current password is incorrect")
	}
	if err := auth.ValidatePassword(in.Body.NewPassword); err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	hash, err := auth.HashPassword(in.Body.NewPassword)
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	err = s.tx(ctx, func(q *db.Queries) error {
		if err := q.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{ID: u.ID, PasswordHash: hash}); err != nil {
			return err
		}
		return q.RevokeAllUserRefreshTokens(ctx, u.ID)
	})
	if err != nil {
		return nil, s.internalError(ctx, err)
	}
	return nil, nil
}
