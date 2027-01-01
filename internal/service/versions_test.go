package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type versionTransport func(*http.Request) (*http.Response, error)

func (f versionTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMinecraftVersions(t *testing.T) {
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	http.DefaultClient = &http.Client{Transport: versionTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"versions":[{"id":"1.20.1","type":"release"},{"id":"snapshot","type":"snapshot"},{"id":"1.19","type":"release"}]}`
		if r.URL.Host == "files.minecraftforge.net" {
			body = `{"promos":{"1.20.1-latest":"47.0"}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	versions, err := MinecraftVersions(context.Background(), "FORGE")
	if err != nil || len(versions) != 1 || versions[0] != "1.20.1" {
		t.Fatalf("versions=%v err=%v", versions, err)
	}
	if err := CheckMinecraftVersion(context.Background(), "FORGE", "1.19"); err == nil || !strings.Contains(err.Error(), "Нет версии FORGE 1.19") {
		t.Fatalf("ошибка версии: %v", err)
	}
	http.DefaultClient = &http.Client{Transport: versionTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})}
	if _, err := MinecraftVersions(context.Background(), "FABRIC"); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("ошибка сети: %v", err)
	}
}

func TestMinecraftJavaVersion(t *testing.T) {
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	http.DefaultClient = &http.Client{Transport: versionTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"versions":[{"id":"1.17.1","url":"https://example.test/version"}]}`
		if r.URL.Host == "example.test" {
			body = `{"javaVersion":{"majorVersion":16},"downloads":{"server":{"url":"https://example.test/server"}}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	java, err := MinecraftJavaVersion(context.Background(), "FORGE", "1.17.1")
	if err != nil || java != 8 {
		t.Fatalf("java=%d err=%v", java, err)
	}
	java, err = MinecraftJavaVersion(context.Background(), "VANILLA", "1.17.1")
	if err != nil || java != 16 {
		t.Fatalf("java=%d err=%v", java, err)
	}
}
