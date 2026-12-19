package handlers

import (
	"context"
	"errors"
	"main/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

type fakeRemindStore struct {
	gotEmail string
	err      error
}

func (f *fakeRemindStore) Remind_user(ctx context.Context, email string) error {
	f.gotEmail = email
	return f.err
}

func TestWaitlistHandlerRemindMe(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		fs := &fakeRemindStore{}
		h := Handle(NewWaitlistHandler(fs).RemindMe)

		req := httptest.NewRequest(http.MethodPost, "/waitlist", strings.NewReader(`{"email":"test@example.com"}`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "test@example.com", fs.gotEmail)
	})

	t.Run("invalid JSON returns 400", func(t *testing.T) {
		fs := &fakeRemindStore{}
		h := Handle(NewWaitlistHandler(fs).RemindMe)

		req := httptest.NewRequest(http.MethodPost, "/waitlist", strings.NewReader(`not-json`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, fs.gotEmail)
	})

	t.Run("duplicate email returns 409", func(t *testing.T) {
		fs := &fakeRemindStore{err: store.ErrEmailExists}
		h := Handle(NewWaitlistHandler(fs).RemindMe)

		req := httptest.NewRequest(http.MethodPost, "/waitlist", strings.NewReader(`{"email":"dup@example.com"}`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("unexpected error returns 500", func(t *testing.T) {
		fs := &fakeRemindStore{err: errors.New("db down")}
		h := Handle(NewWaitlistHandler(fs).RemindMe)

		req := httptest.NewRequest(http.MethodPost, "/waitlist", strings.NewReader(`{"email":"a@b.com"}`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}
