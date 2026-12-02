package database

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"xiazki/internal/model"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// CreateUser inserts a user; without a role set, the first user ever becomes
// admin and later ones plain users. Returns ErrConflict if the username is
// taken.
func (db *DB) CreateUser(ctx context.Context, u *model.User) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return createUser(ctx, tx, u)
	})
}

func createUser(ctx context.Context, tx bun.Tx, u *model.User) error {
	n, err := tx.NewSelect().Model((*model.User)(nil)).Count(ctx)
	if err != nil {
		return err
	}
	u.ID = uuid.New()
	if u.Role == "" {
		u.Role = model.RoleUser
		if n == 0 {
			u.Role = model.RoleAdmin
		}
	}
	_, err = tx.NewInsert().Model(u).Exec(ctx)
	return conflict(err)
}

// UserForOIDC returns the user linked to an SSO subject, with its role set to
// role. Failing that, it links the unlinked user with the given username, or
// creates a new one (without a password). ErrConflict if the username belongs
// to a user linked to a different subject.
func (db *DB) UserForOIDC(ctx context.Context, subject, username string, role model.Role) (*model.User, error) {
	u := new(model.User)
	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		err := tx.NewSelect().Model(u).Where("oidc_subject = ?", subject).Scan(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			err = tx.NewSelect().Model(u).Where("username = ?", username).Scan(ctx)
			switch {
			case errors.Is(err, sql.ErrNoRows):
				*u = model.User{Username: username, OIDCSubject: subject, Role: role}
				return createUser(ctx, tx, u)
			case err != nil:
				return err
			case u.OIDCSubject != "":
				return fmt.Errorf("%w: %q is linked to another SSO identity", ErrConflict, username)
			}
		} else if err != nil {
			return err
		}
		u.OIDCSubject, u.Role, u.UpdatedAt = subject, role, time.Now()
		_, err = tx.NewUpdate().Model(u).Column("oidc_subject", "role", "updated_at").WherePK().Exec(ctx)
		return err
	})
	return u, err
}

func (db *DB) HasUsers(ctx context.Context) (bool, error) {
	return db.NewSelect().Model((*model.User)(nil)).Exists(ctx)
}

// UserByName returns sql.ErrNoRows if there is no such user.
func (db *DB) UserByName(ctx context.Context, name string) (*model.User, error) {
	u := new(model.User)
	return u, db.NewSelect().Model(u).Where("username = ?", name).Scan(ctx)
}

// UpdateUser saves the given columns of u (and updated_at).
func (db *DB) UpdateUser(ctx context.Context, u *model.User, cols ...string) error {
	u.UpdatedAt = time.Now()
	_, err := db.NewUpdate().Model(u).Column(append(cols, "updated_at")...).WherePK().Exec(ctx)
	return err
}

// CreateSession starts a session and returns its secret token. Expired
// sessions are pruned on the way.
func (db *DB) CreateSession(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, error) {
	if _, err := db.NewDelete().Model((*model.Session)(nil)).Where("expires_at < ?", time.Now()).Exec(ctx); err != nil {
		return "", err
	}
	token := rand.Text() // 26 base32 chars, 130 bits
	s := &model.Session{IDHash: hashToken(token), UserID: userID, ExpiresAt: time.Now().Add(ttl)}
	_, err := db.NewInsert().Model(s).Exec(ctx)
	return token, err
}

// UserBySession returns the enabled user owning a live session, extending the
// session to ttl when less than half of it remains. sql.ErrNoRows otherwise.
func (db *DB) UserBySession(ctx context.Context, token string, ttl time.Duration) (*model.User, error) {
	s := new(model.Session)
	err := db.NewSelect().Model(s).Relation("User").
		Where("id_hash = ?", hashToken(token)).
		Where("session.expires_at > ?", time.Now()).
		Where(`"user"."disabled" = FALSE`).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	if time.Until(s.ExpiresAt) < ttl/2 {
		s.ExpiresAt = time.Now().Add(ttl)
		if _, err := db.NewUpdate().Model(s).Column("expires_at").WherePK().Exec(ctx); err != nil {
			return nil, err
		}
	}
	return s.User, nil
}

func (db *DB) DeleteSession(ctx context.Context, token string) error {
	_, err := db.NewDelete().Model((*model.Session)(nil)).Where("id_hash = ?", hashToken(token)).Exec(ctx)
	return err
}

// DeleteUserSessions ends all of a user's sessions except keepToken (if set).
func (db *DB) DeleteUserSessions(ctx context.Context, userID uuid.UUID, keepToken string) error {
	q := db.NewDelete().Model((*model.Session)(nil)).Where("user_id = ?", userID)
	if keepToken != "" {
		q = q.Where("id_hash != ?", hashToken(keepToken))
	}
	_, err := q.Exec(ctx)
	return err
}

func (db *DB) ListUsers(ctx context.Context) ([]*model.User, error) {
	var users []*model.User
	return users, db.NewSelect().Model(&users).Order("created_at").Scan(ctx)
}

// SetUserDisabled enables or disables a user; disabling ends their sessions.
func (db *DB) SetUserDisabled(ctx context.Context, id uuid.UUID, disabled bool) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewUpdate().Model((*model.User)(nil)).
			Set("disabled = ?", disabled).Set("updated_at = ?", time.Now()).
			Where("id = ?", id).Exec(ctx)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sql.ErrNoRows
		}
		if disabled {
			_, err = tx.NewDelete().Model((*model.Session)(nil)).Where("user_id = ?", id).Exec(ctx)
		}
		return err
	})
}
