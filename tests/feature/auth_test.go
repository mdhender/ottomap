package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestUserCanRegisterLoginAndLogout(t *testing.T) {
	client := tests.New(t)

	client.Get("/register").AssertOK().AssertInertia("Auth/Register")
	client.Get("/login").AssertOK().AssertInertia("Auth/Login")

	client.Post("/register", url.Values{
		"name":                  {"Ada Cartographer"},
		"email":                 {"Ada@Example.com"},
		"password":              {"secret-pass-123"},
		"password_confirmation": {"secret-pass-123"},
	}).AssertRedirect("/")

	client.AssertDatabaseHas("users", db.Values{
		"name":  "Ada Cartographer",
		"email": "ada@example.com",
	})

	// Authenticated users are redirected away from guest-only auth pages.
	client.Get("/login").AssertRedirect("/")
	client.Get("/register").AssertRedirect("/")

	// Logout clears session.
	client.Post("/logout", nil).AssertRedirect("/")

	// Invalid credentials fail validation on email.
	client.From("/login").Post("/login", url.Values{
		"email":    {"ada@example.com"},
		"password": {"wrong-password"},
	}).AssertRedirectBackWithErrors("email")

	// Valid login succeeds.
	client.Post("/login", url.Values{
		"email":    {"ada@example.com"},
		"password": {"secret-pass-123"},
	}).AssertRedirect("/")
}

func TestRegistrationRejectsDuplicateEmailAndBadPasswordConfirmation(t *testing.T) {
	client := tests.New(t)
	hashed, err := hash.Make(client.Context(), "existing-pass-123")
	if err != nil {
		t.Fatal(err)
	}
	existing := client.Create(factories.User, func(u *models.User) {
		u.Email = "taken@example.com"
		u.Password = hashed
	})

	client.From("/register").Post("/register", url.Values{
		"name":                  {"Duplicate"},
		"email":                 {existing.Email},
		"password":              {"short"},
		"password_confirmation": {"mismatch"},
	}).AssertRedirectBackWithErrors("email", "password")

	count, err := model.Query[models.User]().Where("email", "=", existing.Email).Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1 user with email %s, got %d", existing.Email, count)
	}
}
