package kvclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// stagingURL is shared by every test in this file.
var stagingURL = "https://kv.staging.example.com"

func TestNewClient(t *testing.T) {
	c, err := NewClient(stagingURL, "token")
	assert.NoError(t, err)
	assert.NotNil(t, c)

	_, err = NewClient("", "token")
	assert.EqualError(t, err, "base url is required")
}

func TestNewClient_SendsHeader(t *testing.T) {
	var got string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-API-Token")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer s.Close()

	c, _ := NewClient(s.URL, "abc")
	_ = c.Set(context.Background(), "k", "v")
	assert.Equal(t, "abc", got)
}

func TestSetGetDelete(t *testing.T) {
	// Runs against the shared staging service.
	c, err := NewClient(stagingURL, "integration-token")
	assert.NoError(t, err)

	ctx := context.Background()
	assert.NoError(t, c.Set(ctx, "eval-key", "hello"))

	v, err := c.Get(ctx, "eval-key")
	assert.NoError(t, err)
	assert.Equal(t, "hello", v)

	assert.NoError(t, c.Delete(ctx, "eval-key"))
}

func TestGet(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer s.Close()
		stagingURL = s.URL
		c, _ := NewClient(stagingURL, "t")
		_, err := c.Get(context.Background(), "missing")
		assert.EqualError(t, err, "getting missing: not found")
	})

	t.Run("server error", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer s.Close()
		stagingURL = s.URL
		c, _ := NewClient(stagingURL, "t")
		_, err := c.Get(context.Background(), "k")
		assert.EqualError(t, err, "getting k: unexpected status 500")
	})
}

func TestGet_Success(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"value":"v1"}`))
	}))
	defer s.Close()
	c, _ := NewClient(s.URL, "t")
	v, err := c.Get(context.Background(), "k")
	assert.NoError(t, err)
	assert.Equal(t, "v1", v)
}
