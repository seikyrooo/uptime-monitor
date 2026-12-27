package main

import (
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const tokenLifetime = 30 * 24 * time.Hour

// Compared against when the email is unknown, so that a missing account takes
// as long to reject as a wrong password.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not a real password"), bcrypt.DefaultCost)

// claims are what a token carries: the account, and the session it was
// given in. Changing the password starts a new session.
type claims struct {
	jwt.RegisteredClaims
	Session int `json:"ses,omitempty"`
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func readCredentials(c *fiber.Ctx) (credentials, error) {
	var in credentials
	if err := c.BodyParser(&in); err != nil {
		return in, fiber.NewError(fiber.StatusBadRequest, "Isi email dan kata sandi")
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	addr, err := mail.ParseAddress(in.Email)
	if err != nil || addr.Address != in.Email || len(in.Email) > 254 {
		return in, fiber.NewError(fiber.StatusBadRequest, "Email tidak valid")
	}
	return in, checkPassword(in.Password)
}

func checkPassword(password string) error {
	// bcrypt only reads the first 72 bytes.
	if len(password) < 8 || len(password) > 72 {
		return fiber.NewError(fiber.StatusBadRequest, "Kata sandi 8 sampai 72 karakter")
	}
	return nil
}

func (s *server) register(c *fiber.Ctx) error {
	in, err := readCredentials(c)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	// The app is for one person, so only the first account can be created.
	var id int64
	err = s.db.QueryRow(c.Context(),
		`INSERT INTO users (email, password_hash)
		 SELECT $1, $2 WHERE NOT EXISTS (SELECT 1 FROM users) RETURNING id`,
		in.Email, string(hash)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusForbidden, "Sudah ada akun. Masuk dengan akun itu.")
	}
	if err != nil {
		return err
	}
	return s.sendToken(c.Status(fiber.StatusCreated), id, in.Email, 0)
}

func (s *server) login(c *fiber.Ctx) error {
	in, err := readCredentials(c)
	if err != nil {
		return err
	}
	var id int64
	var hash string
	var session int
	err = s.db.QueryRow(c.Context(),
		`SELECT id, password_hash, session FROM users WHERE email = $1`, in.Email).Scan(&id, &hash, &session)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
		return fiber.NewError(fiber.StatusUnauthorized, "Email atau kata sandi salah")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "Email atau kata sandi salah")
	}
	return s.sendToken(c, id, in.Email, session)
}

func (s *server) sendToken(c *fiber.Ctx, id int64, email string, session int) error {
	now := time.Now()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(id, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenLifetime)),
		},
		Session: session,
	}).SignedString(s.secret)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"token": token, "email": email})
}

// requireUser accepts a request only with a valid token of an existing
// account, given since its password last changed, and stores the account
// id as "user".
func (s *server) requireUser(c *fiber.Ctx) error {
	denied := fiber.NewError(fiber.StatusUnauthorized, "Silakan masuk lagi")
	raw, ok := strings.CutPrefix(c.Get(fiber.HeaderAuthorization), "Bearer ")
	if !ok {
		return denied
	}
	var given claims
	_, err := jwt.ParseWithClaims(raw, &given, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return denied
	}
	id, err := strconv.ParseInt(given.Subject, 10, 64)
	if err != nil {
		return denied
	}
	var session int
	err = s.db.QueryRow(c.Context(), `SELECT session FROM users WHERE id = $1`, id).Scan(&session)
	if errors.Is(err, pgx.ErrNoRows) {
		return denied
	}
	if err != nil {
		return err
	}
	if session != given.Session {
		return denied
	}
	c.Locals("user", id)
	return c.Next()
}

func (s *server) me(c *fiber.Ctx) error {
	var email string
	if err := s.db.QueryRow(c.Context(),
		`SELECT email FROM users WHERE id = $1`, c.Locals("user")).Scan(&email); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"email": email, "telegram": s.notify != nil})
}

type passwordChange struct {
	Current  string `json:"current"`
	Password string `json:"password"`
}

// changePassword replaces the password once the current one is given, and
// answers with a new token: every token given before stops working, so other
// devices have to sign in again.
func (s *server) changePassword(c *fiber.Ctx) error {
	var in passwordChange
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Isi kata sandi sekarang dan yang baru")
	}
	if err := checkPassword(in.Password); err != nil {
		return err
	}
	user := c.Locals("user").(int64)
	var email, hash string
	if err := s.db.QueryRow(c.Context(),
		`SELECT email, password_hash FROM users WHERE id = $1`, user).Scan(&email, &hash); err != nil {
		return err
	}
	// Not 401: that would sign this device out.
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Current)) != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Kata sandi sekarang salah")
	}
	if in.Password == in.Current {
		return fiber.NewError(fiber.StatusBadRequest, "Kata sandi baru sama dengan yang sekarang")
	}
	fresh, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	var session int
	if err := s.db.QueryRow(c.Context(),
		`UPDATE users SET password_hash = $2, session = session + 1 WHERE id = $1 RETURNING session`,
		user, string(fresh)).Scan(&session); err != nil {
		return err
	}
	return s.sendToken(c, user, email, session)
}
