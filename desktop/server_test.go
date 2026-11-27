package desktop

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"sleep-sound/eventlog"
)

func TestDashboardServesPageAndProtectsAPI(t *testing.T) {
	server, err := startDashboard(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.close()

	response, err := http.Get(server.url)
	if err != nil {
		t.Fatal(err)
	}
	page, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(page), `id="timeline"`) {
		t.Fatalf("dashboard response status %d did not contain timeline", response.StatusCode)
	}

	apiURL, err := url.Parse(server.url)
	if err != nil {
		t.Fatal(err)
	}
	apiURL.Path = "/api/events"
	apiURL.RawQuery = ""
	response, err = http.Get(apiURL.String())
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated API status = %d, want %d", response.StatusCode, http.StatusUnauthorized)
	}
}

func TestStartupAPIRejectsTrailingJSON(t *testing.T) {
	events := &eventlog.Log{}
	server, err := startDashboard(events)
	if err != nil {
		t.Fatal(err)
	}
	defer server.close()

	pageURL, err := url.Parse(server.url)
	if err != nil {
		t.Fatal(err)
	}
	token := pageURL.Query().Get("token")
	pageURL.Path = "/api/startup"
	pageURL.RawQuery = ""
	request, err := http.NewRequest(http.MethodPut, pageURL.String(), strings.NewReader(`{"enabled":true} trailing`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Sleep-Sound-Token", token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid startup request status = %d, want %d", response.StatusCode, http.StatusBadRequest)
	}
}
