package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type versionTransport func(*http.Request) (*http.Response, error)

func (f versionTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func clearVersionsCache() {
	versionsCache.Lock()
	versionsCache.entries = make(map[string]*versionsCacheEntry)
	versionsCache.Unlock()
}

func TestMinecraftVersions(t *testing.T) {
	clearVersionsCache()
	t.Cleanup(clearVersionsCache)
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	http.DefaultClient = &http.Client{
		Transport: versionTransport(func(r *http.Request) (*http.Response, error) {
			body := `{"versions":[{"id":"1.20.1","type":"release"},{"id":"snapshot","type":"snapshot"},{"id":"1.19","type":"release"}]}`
			if r.URL.Host == "files.minecraftforge.net" {
				body = `{"promos":{"1.20.1-latest":"47.0"}}`
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	versions, err := MinecraftVersions(context.Background(), "FORGE")
	if err != nil || len(versions) != 1 || versions[0] != "1.20.1" {
		t.Fatalf("versions=%v err=%v", versions, err)
	}
	err = CheckMinecraftVersion(context.Background(), "FORGE", "1.19")
	if err == nil || !strings.Contains(err.Error(), "Нет версии FORGE 1.19") {
		t.Fatalf("ошибка версии: %v", err)
	}
	clearVersionsCache()
	http.DefaultClient = &http.Client{
		Transport: versionTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 403,
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
			}, nil
		}),
	}
	_, err = MinecraftVersions(context.Background(), "FABRIC")
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("ошибка сети: %v", err)
	}
}

func TestMinecraftJavaVersion(t *testing.T) {
	clearVersionsCache()
	t.Cleanup(clearVersionsCache)
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	http.DefaultClient = &http.Client{
		Transport: versionTransport(func(r *http.Request) (*http.Response, error) {
			body := `{"versions":[{"id":"1.16.5","url":"https://example.test/1.16.5"},{"id":"1.17.1","url":"https://example.test/1.17.1"}]}`
			if r.URL.Host == "example.test" {
				body = `{"javaVersion":{"majorVersion":16},"downloads":{"server":{"url":"https://example.test/server"}}}`
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	for _, tc := range []struct {
		version string
		want    int
	}{
		{
			"1.16.5",
			8,
		},
		{
			"1.17.1",
			16,
		},
	} {
		java, err := MinecraftJavaVersion(context.Background(), "FORGE", tc.version)
		if err != nil || java != tc.want {
			t.Fatalf("версия %s java=%d err=%v", tc.version, java, err)
		}
	}
}

func TestVersionsCache(t *testing.T) {
	clearVersionsCache()
	t.Cleanup(clearVersionsCache)
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	var calls atomic.Int32
	http.DefaultClient = &http.Client{
		Transport: versionTransport(func(r *http.Request) (*http.Response, error) {
			body := `{"versions":[{"id":"1.17.1","type":"release","url":"https://example.test/version"}]}`
			if r.URL.Host == "example.test" {
				body = `{"javaVersion":{"majorVersion":16},"downloads":{"server":{"url":"https://example.test/server"}}}`
			} else {
				calls.Add(1)
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	for i := 0; i < 2; i++ {
		err := CheckMinecraftVersion(context.Background(), "VANILLA", "1.17.1")
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := MinecraftJavaVersion(context.Background(), "VANILLA", "1.17.1")
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("запросов manifest: %d", calls.Load())
	}
	versionsCache.Lock()
	entry := versionsCache.entries[minecraftVersionsURL]
	entry.expires = time.Now().Add(-time.Second)
	versionsCache.entries[minecraftVersionsURL] = entry
	versionsCache.Unlock()
	_, err = MinecraftVersions(context.Background(), "VANILLA")
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("запросов после истечения TTL: %d", calls.Load())
	}
}

func TestVersionHTTPErrors(t *testing.T) {
	for _, code := range []int{
		403,
		451,
		407,
		429,
		500,
		503,
	} {
		if !strings.Contains((versionHTTPError{
			status: code,
		}).Error(), "VPN") {
			t.Errorf("код %d", code)
		}
	}
	for _, code := range []int{
		400,
		404,
	} {
		if strings.Contains((versionHTTPError{
			status: code,
		}).Error(), "VPN") {
			t.Errorf("код %d", code)
		}
	}
	clearVersionsCache()
	t.Cleanup(clearVersionsCache)
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	http.DefaultClient = &http.Client{
		Transport: versionTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 404,
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
			}, nil
		}),
	}
	err := CheckMinecraftVersion(context.Background(), "FORGE", "1.17.1")
	if err == nil || err.Error() != "Нет версии FORGE 1.17.1" {
		t.Fatalf("ошибка: %v", err)
	}
}

func TestVersionsCacheAfterTimeout(t *testing.T) {
	clearVersionsCache()
	t.Cleanup(clearVersionsCache)
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	http.DefaultClient = &http.Client{
		Transport: versionTransport(func(r *http.Request) (*http.Response, error) {
			if calls.Add(1) == 1 {
				close(started)
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(`{"versions":[{"id":"1.20.1","type":"release"}]}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := MinecraftVersions(ctx, "VANILLA")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ошибка: %v", err)
	}
	<-started
	close(release)
	versions, err := MinecraftVersions(context.Background(), "VANILLA")
	if err != nil || len(versions) != 1 || calls.Load() != 1 {
		t.Fatalf("versions=%v requests=%d error=%v", versions, calls.Load(), err)
	}
}

func TestVersionsCacheDoesNotCacheErrors(t *testing.T) {
	clearVersionsCache()
	t.Cleanup(clearVersionsCache)
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	var calls atomic.Int32
	http.DefaultClient = &http.Client{
		Transport: versionTransport(func(*http.Request) (*http.Response, error) {
			if calls.Add(1) == 1 {
				return &http.Response{
					StatusCode: 503,
					Body:       io.NopCloser(strings.NewReader("")),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(`{"versions":[]}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	_, err := MinecraftVersions(context.Background(), "VANILLA")
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	_, err = MinecraftVersions(context.Background(), "VANILLA")
	if err != nil || calls.Load() != 2 {
		t.Fatalf("requests=%d error=%v", calls.Load(), err)
	}
}

func TestJavaVersionNotFound(t *testing.T) {
	clearVersionsCache()
	t.Cleanup(clearVersionsCache)
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	http.DefaultClient = &http.Client{
		Transport: versionTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "example.test" {
				return &http.Response{
					StatusCode: 404,
					Body:       io.NopCloser(strings.NewReader("")),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(`{"versions":[{"id":"1.17.1","url":"https://example.test/missing"}]}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	_, err := MinecraftJavaVersion(context.Background(), "FORGE", "1.17.1")
	if err == nil || err.Error() != "Нет версии FORGE 1.17.1" {
		t.Fatalf("ошибка: %v", err)
	}
}
