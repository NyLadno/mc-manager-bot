package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const minecraftVersionsURL = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
const forgeVersionsURL = "https://files.minecraftforge.net/net/minecraftforge/forge/promotions_slim.json"
const fabricVersionsURL = "https://meta.fabricmc.net/v2/versions/game"

type versionHTTPError struct {
	status int
}

func (e versionHTTPError) Error() string {
	return fmt.Sprintf("Сервер загрузчика отдал %d включи VPN в режиме TUN", e.status)
}

func readVersions(ctx context.Context, address string, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("не удалось связаться с сервером версий: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return versionHTTPError{status: resp.StatusCode}
	}
	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		return fmt.Errorf("не удалось прочитать список версий: %w", err)
	}
	return nil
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
				if err == nil && minor < 18 {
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
