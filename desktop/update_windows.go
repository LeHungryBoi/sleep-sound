//go:build windows

package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/lxn/walk"
)

const latestReleaseAPI = "https://api.github.com/repos/LeHungryBoi/sleep-sound/releases/tags/main-latest"
const updateAssetName = "sleep-sound-windows-amd64.zip"

type githubRelease struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Digest             string `json:"digest"`
	} `json:"assets"`
}

type availableUpdate struct {
	Commit string
	URL    string
	Digest string
}

func shortCommit(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 8 {
		return value[:8]
	}
	if value == "" {
		return "unknown"
	}
	return value
}

func fetchLatestUpdate() (availableUpdate, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, latestReleaseAPI, nil)
	if err != nil {
		return availableUpdate{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Sleep-Sound-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return availableUpdate{}, fmt.Errorf("contact GitHub: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return availableUpdate{}, fmt.Errorf("GitHub returned HTTP %d (latest main build may not exist yet)", resp.StatusCode)
	}
	var release githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&release); err != nil {
		return availableUpdate{}, fmt.Errorf("read GitHub release: %w", err)
	}
	match := regexp.MustCompile(`(?m)^Commit:\s*([0-9a-f]{40})\s*$`).FindStringSubmatch(release.Body)
	if len(match) != 2 {
		return availableUpdate{}, fmt.Errorf("latest build does not contain a valid commit identifier")
	}
	for _, asset := range release.Assets {
		if asset.Name == updateAssetName {
			return availableUpdate{Commit: match[1], URL: asset.BrowserDownloadURL, Digest: asset.Digest}, nil
		}
	}
	return availableUpdate{}, fmt.Errorf("latest build has no Windows update package")
}

func (ui *nativeWindow) checkForUpdates() {
	ui.checkUpdateBtn.SetEnabled(false)
	ui.updateBtn.SetEnabled(false)
	ui.updateStatus.SetText("Checking GitHub for the latest main build...")
	go func() {
		latest, err := fetchLatestUpdate()
		ui.window.Synchronize(func() {
			defer ui.checkUpdateBtn.SetEnabled(true)
			if err != nil {
				ui.updateStatus.SetText("Update check failed: " + err.Error())
				return
			}
			if strings.EqualFold(latest.Commit, ui.buildCommit) {
				ui.updateStatus.SetText("Up to date — main " + shortCommit(latest.Commit))
				return
			}
			ui.updateStatus.SetText("Update available — main " + shortCommit(latest.Commit) + " (installed: " + shortCommit(ui.buildCommit) + ")")
			ui.updateBtn.SetEnabled(true)
		})
	}()
}

func (ui *nativeWindow) updateNow() {
	ui.updateBtn.SetEnabled(false)
	ui.checkUpdateBtn.SetEnabled(false)
	ui.updateStatus.SetText("Downloading and verifying the latest Windows build...")
	go func() {
		latest, err := fetchLatestUpdate()
		if err != nil {
			ui.finishUpdateError(err)
			return
		}
		if strings.EqualFold(latest.Commit, ui.buildCommit) {
			ui.window.Synchronize(func() {
				ui.updateStatus.SetText("Already up to date — main " + shortCommit(latest.Commit))
				ui.checkUpdateBtn.SetEnabled(true)
			})
			return
		}
		archive, err := downloadUpdate(latest)
		if err != nil {
			ui.finishUpdateError(err)
			return
		}
		exe, err := os.Executable()
		if err != nil {
			_ = os.Remove(archive)
			ui.finishUpdateError(fmt.Errorf("locate current executable: %w", err))
			return
		}
		if err := launchUpdateScript(archive, exe); err != nil {
			_ = os.Remove(archive)
			ui.finishUpdateError(err)
			return
		}
		ui.window.Synchronize(func() {
			ui.updateStatus.SetText("Update verified. Restarting Sleep Sound...")
			walk.App().Exit(0)
		})
	}()
}

func (ui *nativeWindow) finishUpdateError(err error) {
	ui.window.Synchronize(func() {
		ui.updateStatus.SetText("Update failed: " + err.Error())
		ui.checkUpdateBtn.SetEnabled(true)
		ui.updateBtn.SetEnabled(true)
	})
}

func downloadUpdate(update availableUpdate) (string, error) {
	client := &http.Client{Timeout: 3 * time.Minute}
	req, err := http.NewRequest(http.MethodGet, update.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Sleep-Sound-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download update: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	file, err := os.CreateTemp("", "sleep-sound-update-*.zip")
	if err != nil {
		return "", err
	}
	path := file.Name()
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, 512<<20))
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(path)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(path)
		return "", closeErr
	}
	if strings.HasPrefix(update.Digest, "sha256:") {
		expected := strings.TrimPrefix(update.Digest, "sha256:")
		if !strings.EqualFold(expected, hex.EncodeToString(hash.Sum(nil))) {
			_ = os.Remove(path)
			return "", fmt.Errorf("download checksum mismatch; installation cancelled")
		}
	}
	return path, nil
}

func launchUpdateScript(archive, executable string) error {
	dir := filepath.Dir(executable)
	script := `param([int]$OldPid, [string]$Archive, [string]$TargetDir, [string]$ExeName)
$ErrorActionPreference = "Stop"
$work = Join-Path $env:TEMP ("SleepSoundUpdate-" + [guid]::NewGuid().ToString("N"))
$extract = Join-Path $work "new"
$backup = Join-Path $work "backup"
New-Item -ItemType Directory -Force -Path $extract, $backup | Out-Null
try {
  Wait-Process -Id $OldPid -ErrorAction SilentlyContinue
  Expand-Archive -LiteralPath $Archive -DestinationPath $extract -Force
  if (!(Test-Path (Join-Path $extract $ExeName))) { throw "Update package is missing the application executable." }
  Get-ChildItem -LiteralPath $TargetDir -Force | Where-Object { $_.Name -in @($ExeName, "sleep-sound-gui.exe.manifest", "music") } | ForEach-Object {
    Copy-Item -LiteralPath $_.FullName -Destination $backup -Recurse -Force
  }
  try {
    Copy-Item -Path (Join-Path $extract "*") -Destination $TargetDir -Recurse -Force
  } catch {
    Copy-Item -Path (Join-Path $backup "*") -Destination $TargetDir -Recurse -Force
    throw
  }
  Start-Process -FilePath (Join-Path $TargetDir $ExeName) -WorkingDirectory $TargetDir
} catch {
  Add-Content -Path (Join-Path $env:TEMP "SleepSound-update-error.log") -Value $_.ToString()
  if (Test-Path (Join-Path $backup $ExeName)) {
    Copy-Item -Path (Join-Path $backup "*") -Destination $TargetDir -Recurse -Force
    Start-Process -FilePath (Join-Path $TargetDir $ExeName) -WorkingDirectory $TargetDir
  }
} finally {
  Remove-Item -LiteralPath $Archive -Force -ErrorAction SilentlyContinue
  Start-Sleep -Seconds 2
  Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
  Remove-Item -LiteralPath $PSCommandPath -Force -ErrorAction SilentlyContinue
}
`
	scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("sleep-sound-update-%d.ps1", os.Getpid()))
	if err := os.WriteFile(scriptPath, []byte(script), 0600); err != nil {
		return fmt.Errorf("write update helper: %w", err)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", scriptPath,
		"-OldPid", fmt.Sprint(os.Getpid()), "-Archive", archive, "-TargetDir", dir, "-ExeName", filepath.Base(executable))
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return fmt.Errorf("start update helper: %w", err)
	}
	go cmd.Wait()
	return nil
}
