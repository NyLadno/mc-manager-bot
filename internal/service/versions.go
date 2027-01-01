package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const minecraftVersionsURL = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
const forgeVersionsURL = "https://files.minecraftforge.net/net/minecraftforge/forge/promotions_slim.json"
const fabricVersionsURL = "https://meta.fabricmc.net/v2/versions/game"

const versionsCacheTTL = 10 * time.Minute

type versionsCacheEntry struct {
	data    []byte
	expires time.Time
	loading chan struct{}
	err     error
}

var versionsCache = struct {
	sync.Mutex
	entries map[string]*versionsCacheEntry
}{entries: make(map[string]*versionsCacheEntry)}

type versionHTTPError struct {
	status int
}

func (e versionHTTPError) Error() string {
	if e.status == 403 || e.status == 451 || e.status == 407 || e.status == 429 || e.status >= 500 && e.status <= 599 {
		return fmt.Sprintf("Сервер загрузчика отдал %d включи VPN в режиме TUN", e.status)
	}
	return fmt.Sprintf("сервер версий вернул HTTP %d", e.status)
}

func readVersions(ctx context.Context, address string, result any) error {
	cacheable := address == minecraftVersionsURL || address == forgeVersionsURL || address == fabricVersionsURL
	if !cacheable {
		data, err := fetchVersions(ctx, address)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, result); err != nil {
			return fmt.Errorf("не удалось прочитать список версий: %w", err)
		}
		return nil
	}

	versionsCache.Lock()
	entry := versionsCache.entries[address]
	if entry == nil || (entry.loading == nil && time.Now().After(entry.expires)) {
		entry = &versionsCacheEntry{loading: make(chan struct{})}
		versionsCache.entries[address] = entry
		go func() {
			requestCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			data, err := fetchVersions(requestCtx, address)
			if err == nil && !json.Valid(data) {
				err = fmt.Errorf("не удалось прочитать список версий")
			}
			versionsCache.Lock()
			entry.data, entry.err = data, err
			if err == nil {
				entry.expires = time.Now().Add(versionsCacheTTL)
			} else if versionsCache.entries[address] == entry {
				delete(versionsCache.entries, address)
			}
			close(entry.loading)
			entry.loading = nil
			versionsCache.Unlock()
		}()
	}
	loading := entry.loading
	versionsCache.Unlock()
	if loading != nil {
		select {
		case <-loading:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	versionsCache.Lock()
	data, err := entry.data, entry.err
	versionsCache.Unlock()
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, result); err != nil {
		versionsCache.Lock()
		if versionsCache.entries[address] == entry {
			delete(versionsCache.entries, address)
		}
		versionsCache.Unlock()
		return fmt.Errorf("не удалось прочитать список версий: %w", err)
	}
	return nil
}

func fetchVersions(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("не удалось связаться с сервером версий: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, versionHTTPError{status: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать список версий: %w", err)
	}
	return data, nil
}

func MinecraftVersions(ctx context.Context, loader string) ([]string, error) {
	var manifest struct {
		Versions []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"versions"`
	}
	if err := readVersions(ctx, minecraftVersionsURL, &manifest); err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	switch loader {
	case "FORGE":
		var forge struct {
			Promos map[string]string `json:"promos"`
		}
		if err := readVersions(ctx, forgeVersionsURL, &forge); err != nil {
			return nil, err
		}
		for key := range forge.Promos {
			if version, ok := strings.CutSuffix(key, "-latest"); ok {
				allowed[version] = true
			}
		}
	case "FABRIC":
		var fabric []struct {
			Version string `json:"version"`
			Stable  bool   `json:"stable"`
		}
		if err := readVersions(ctx, fabricVersionsURL, &fabric); err != nil {
			return nil, err
		}
		for _, version := range fabric {
			if version.Stable {
				allowed[version.Version] = true
			}
		}
	case "", "VANILLA":
	default:
		return nil, fmt.Errorf("неизвестный загрузчик: %s", loader)
	}
	versions := []string{}
	for _, version := range manifest.Versions {
		if version.Type == "release" && (loader == "" || loader == "VANILLA" || allowed[version.ID]) {
			versions = append(versions, version.ID)
		}
	}
	return versions, nil
}

func CheckMinecraftVersion(ctx context.Context, loader, version string) error {
	versions, err := MinecraftVersions(ctx, loader)
	if err != nil {
		var statusErr versionHTTPError
		if errors.As(err, &statusErr) && statusErr.status == http.StatusNotFound {
			return fmt.Errorf("Нет версии %s %s", loader, version)
		}
		return err
	}
	for _, available := range versions {
		if available == version {
			if loader == "FABRIC" {
				var loaders []json.RawMessage
				if err := readVersions(ctx, "https://meta.fabricmc.net/v2/versions/loader/"+url.PathEscape(version), &loaders); err != nil {
					var statusErr versionHTTPError
					if errors.As(err, &statusErr) && statusErr.status == http.StatusNotFound {
						break
					}
					return err
				}
				if len(loaders) == 0 {
					break
				}
			}
			return nil
		}
	}
	return fmt.Errorf("Нет версии %s %s", loader, version)
}

func MinecraftJavaVersion(ctx context.Context, loader, version string) (int, error) {
	var manifest struct {
		Versions []struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		} `json:"versions"`
	}
	if err := readVersions(ctx, minecraftVersionsURL, &manifest); err != nil {
		var statusErr versionHTTPError
		if errors.As(err, &statusErr) && statusErr.status == http.StatusNotFound {
			return 0, fmt.Errorf("Нет версии %s %s", loader, version)
		}
		return 0, err
	}
	for _, item := range manifest.Versions {
		if item.ID != version {
			continue
		}
		var details struct {
			JavaVersion struct {
				MajorVersion int `json:"majorVersion"`
			} `json:"javaVersion"`
			Downloads struct {
				Server *struct {
					URL string `json:"url"`
				} `json:"server"`
			} `json:"downloads"`
		}
		if err := readVersions(ctx, item.URL, &details); err != nil {
			var statusErr versionHTTPError
			if errors.As(err, &statusErr) && statusErr.status == http.StatusNotFound {
				return 0, fmt.Errorf("Нет версии %s %s", loader, version)
			}
			return 0, err
		}
		if details.Downloads.Server == nil || details.Downloads.Server.URL == "" {
			return 0, fmt.Errorf("Нет версии %s %s", loader, version)
		}
		java := details.JavaVersion.MajorVersion
		if java == 0 {
			java = 8
		}
		if loader == "FORGE" && strings.HasPrefix(version, "1.") {
			parts := strings.Split(version, ".")
			if len(parts) > 1 {
				minor, err := strconv.Atoi(parts[1])
				if err == nil && minor <= 16 {
					java = 8
				}
			}
		}
		switch {
		case java <= 8:
			return 8, nil
		case java <= 16:
			return 16, nil
		case java <= 17:
			return 17, nil
		case java <= 21:
			return 21, nil
		case java <= 25:
			return 25, nil
		default:
			return 0, fmt.Errorf("не найдена подходящая Java для версии %s", version)
		}
	}
	return 0, fmt.Errorf("Нет версии %s %s", loader, version)
}
