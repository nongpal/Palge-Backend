package user

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/nongpal/Palge-Backend/internal/apperr"
	"github.com/nongpal/Palge-Backend/internal/validator"
	"golang.org/x/crypto/bcrypt"
)

var AnonymousUser = &User{}

type User struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Password  password  `json:"-"`
	Activated bool      `json:"activated"`
	Version   int       `json:"-"`
}

type Model struct {
	DB *sql.DB
}

type password struct {
	plaintext *string
	hash      []byte
}

func (u *User) IsAnonymous() bool {
	return u == AnonymousUser
}

func (p *password) Set(plaintextPassword string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(plaintextPassword), 12)
	if err != nil {
		return err
	}

	p.plaintext = &plaintextPassword
	p.hash = hash
	return nil
}

func (p *password) Match(plaintextPassword string) (bool, error) {
	err := bcrypt.CompareHashAndPassword(p.hash, []byte(plaintextPassword))
	if err != nil {
		switch {
		case errors.Is(err, bcrypt.ErrMismatchedHashAndPassword):
			return false, nil
		default:
			return false, err
		}
	}

	return true, nil
}

func ValidateEmail(v *validator.Validator, email string) {
	v.Check(email != "", "email", "must be provided")
	v.Check(validator.Matches(email, validator.EmailRX), "email", "must be a valid email address")
}

func ValidatePasswordPlaintext(v *validator.Validator, password string) {
	v.Check(password != "", "password", "must be provided")
	v.Check(len(password) >= 8, "password", "must be at least 8 bytes long")
	v.Check(len(password) <= 72, "password", "must not be more than 72 bytes long")
}

func ValidateUser(v *validator.Validator, user *User) {
	v.Check(user.Name != "", "name", "must be provided")
	v.Check(len(user.Name) <= 500, "name", "must not be more than 500 bytes long")
	ValidateEmail(v, user.Email)

	if user.Password.plaintext != nil {
		ValidatePasswordPlaintext(v, *user.Password.plaintext)
	}
	if user.Password.hash == nil {
		panic("missing password hash for user")
	}
}

func (m *Model) execInTx(ctx context.Context, fn func(tx *sql.Tx) error) (err error) {
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			err = errors.Join(err, rbErr)
		}
	}()

	if err = fn(tx); err != nil {
		return err
	}

	return tx.Commit()
}

func (m *Model) Insert(user *User) error {
	query := `
	INSERT INTO users (name, email, password_hash, activated)
	VALUES ($1, $2, $3, $4)
	RETURNING id, created_at, updated_at, version
	`

	args := []any{user.Name, user.Email, user.Password.hash, user.Activated}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err := m.DB.QueryRowContext(ctx, query, args...).Scan(
		&user.ID,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.Version,
	)

	if err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
			switch {
			case pgErr.Code == "23505" &&
				pgErr.ConstraintName == "users_email_key":
				return apperr.Field(
					apperr.CodeDuplicateEmail,
					"email",
					"a user with this email address already exists",
				)

			case pgErr.Code == "23502":
				return apperr.New(apperr.CodeNotNullViolation)
			}
		}

		return err
	}
	return nil
}

func (m *Model) GetByEmail(email string) (*User, error) {
	query := `
		SELECT id, created_at, updated_at, name, email, password_hash, activated, version
		FROM users
		WHERE email = $1
		`

	var user User

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err := m.DB.QueryRowContext(ctx, query, email).Scan(
		&user.ID,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.Name,
		&user.Email,
		&user.Password.hash,
		&user.Activated,
		&user.Version,
	)

	if err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, apperr.New(apperr.CodeRecordNotFound)
		default:
			return nil, err
		}
	}

	return &user, nil
}

func (m *Model) Update(ctx context.Context, user *User) error {
	err := m.execInTx(ctx, func(tx *sql.Tx) error {
		var (
			err              error
			currentVersion   int
			currentUpdatedAt time.Time
			unchanged        bool
		)

		err = tx.QueryRowContext(ctx, `
			SELECT version, updated_at,
			       (name, email, password_hash, activated)
			       IS NOT DISTINCT FROM ($2, $3, $4, $5) AS unchanged
			FROM users
			WHERE id = $1
			FOR UPDATE
		`, user.ID, user.Name, user.Email, user.Password.hash, user.Activated).Scan(
			&currentVersion, &currentUpdatedAt, &unchanged,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return apperr.New(apperr.CodeRecordNotFound)
			}
			return err
		}

		if currentVersion != user.Version {
			return apperr.New(apperr.CodeEditConflict)
		}

		if unchanged {
			user.UpdatedAt = currentUpdatedAt
			user.Version = currentVersion
			return nil
		}

		err = tx.QueryRowContext(ctx, `
			UPDATE users
			SET name = $1, email = $2, password_hash = $3, activated = $4,
			    updated_at = NOW(), version = version + 1
			WHERE id = $5 AND version = $6
			RETURNING updated_at, version
		`, user.Name, user.Email, user.Password.hash, user.Activated, user.ID, user.Version).Scan(
			&user.UpdatedAt, &user.Version,
		)

		if err != nil {
			if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
				if pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
					return apperr.Field(apperr.CodeDuplicateEmail, "email",
						"a user with this email address already exists")
				}
				return err
			}
			if errors.Is(err, sql.ErrNoRows) {
				return apperr.New(apperr.CodeEditConflict)
			}
			return err
		}
		return nil
	})

	return err
}

func (m *Model) GetForToken(tokenScope, tokenPlaintext string) (*User, error) {
	tokenHash := sha256.Sum256([]byte(tokenPlaintext))

	query := `
	SELECT users.id, users.created_at, users.updated_at, users.name, users.email, users.password_hash, users.activated, users.version
	FROM users
	INNER JOIN tokens
	ON users.id = tokens.user_id
	WHERE tokens.hash = $1
	AND tokens.scope = $2
	AND tokens.expiry > $3
	`

	args := []any{tokenHash[:], tokenScope, time.Now()}

	user := &User{}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err := m.DB.QueryRowContext(ctx, query, args...).Scan(
		&user.ID,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.Name,
		&user.Email,
		&user.Password.hash,
		&user.Activated,
		&user.Version,
	)

	if err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, apperr.New(apperr.CodeInvalidToken)
		default:
			return nil, err
		}
	}

	return user, nil
}
