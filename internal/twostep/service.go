package twostep

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/database"
)

var (
	ErrAlreadyOn  = apperr.New(apperr.Conflict, "two-step sign-in is already on; an admin can reset it")
	ErrNotStarted = apperr.New(apperr.Invalid, "start the two-step setup first")
	ErrWrongCode  = apperr.New(apperr.Unauthorized, "that code is wrong or already used; wait for the next one")
)

// Issuer is the name the authenticator app shows above the code.
const Issuer = "Drift"

// Setup is what the app needs: the secret, and a link that carries it.
type Setup struct {
	Secret string `json:"secret"`
	Link   string `json:"link"`
}

// Service keeps one secret per staff member in the staff_two_step table.
// Only staff have rows, so the users table and its hot reads stay as
// they are.
type Service struct {
	db   *sql.DB
	seal *sealer
	now  func() time.Time
}

// NewService keeps secrets sealed with a key from serverSecret.
func NewService(db *sql.DB, serverSecret string) *Service {
	return &Service{db: db, seal: newSealer(serverSecret), now: time.Now}
}

// Start makes a new secret for userID, replacing a setup never finished.
// It does not turn anything on: that waits for a code the app shows, which
// proves the app holds the secret.
func (s *Service) Start(ctx context.Context, userID uint64, account string) (Setup, error) {
	on, err := s.IsOn(ctx, userID)
	if err != nil {
		return Setup{}, err
	}
	if on {
		return Setup{}, ErrAlreadyOn
	}
	secret, err := NewSecret()
	if err != nil {
		return Setup{}, fmt.Errorf("make two-step secret: %w", err)
	}
	sealed, err := s.seal.seal(secret, userID)
	if err != nil {
		return Setup{}, fmt.Errorf("seal two-step secret: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO staff_two_step (user_id, secret) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET secret = excluded.secret, turned_on_at = NULL, last_step = 0`, userID, sealed)
	if err != nil {
		return Setup{}, fmt.Errorf("save two-step secret of user %d: %w", userID, err)
	}
	return Setup{Secret: secret, Link: SetupLink(Issuer, account, secret)}, nil
}

// TurnOn finishes Start once code matches the new secret.
func (s *Service) TurnOn(ctx context.Context, userID uint64, code string) error {
	if err := s.useCode(ctx, userID, code, false); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE staff_two_step SET turned_on_at = ? WHERE user_id = ?`,
		database.Time(s.now()), userID)
	if err != nil {
		return fmt.Errorf("turn on two-step for user %d: %w", userID, err)
	}
	return nil
}

// IsOn says whether userID finished the setup, so sign-in asks for a code.
func (s *Service) IsOn(ctx context.Context, userID uint64) (bool, error) {
	var on bool
	err := s.db.QueryRowContext(ctx,
		`SELECT turned_on_at IS NOT NULL FROM staff_two_step WHERE user_id = ?`, userID).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read two-step of user %d: %w", userID, err)
	}
	return on, nil
}

// Check accepts code at sign-in. Each code works once.
func (s *Service) Check(ctx context.Context, userID uint64, code string) error {
	return s.useCode(ctx, userID, code, true)
}

// Reset removes userID's secret, for a lost phone. Only an admin calls it.
func (s *Service) Reset(ctx context.Context, userID uint64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM staff_two_step WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("reset two-step of user %d: %w", userID, err)
	}
	return nil
}

// useCode checks code against userID's secret and records its step. The
// update only lands if no later code was used meanwhile, so two requests
// racing with the same code cannot both pass.
func (s *Service) useCode(ctx context.Context, userID uint64, code string, mustBeOn bool) error {
	var (
		stored string
		used   int64
		on     bool
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT secret, last_step, turned_on_at IS NOT NULL FROM staff_two_step WHERE user_id = ?`, userID).
		Scan(&stored, &used, &on)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotStarted
	case err != nil:
		return fmt.Errorf("read two-step of user %d: %w", userID, err)
	case mustBeOn && !on:
		return ErrNotStarted
	case !mustBeOn && on:
		return ErrAlreadyOn
	}
	secret, err := s.seal.open(stored, userID)
	if err != nil {
		return fmt.Errorf("open two-step secret of user %d: %w", userID, err)
	}
	at, ok := matchingStep(secret, code, s.now(), used)
	if !ok {
		return ErrWrongCode
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE staff_two_step SET last_step = ? WHERE user_id = ? AND last_step < ?`, at, userID, at)
	if err != nil {
		return fmt.Errorf("record two-step code of user %d: %w", userID, err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrWrongCode
	}
	return nil
}
