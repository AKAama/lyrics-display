package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStableUpdateComparison(t *testing.T) {
	for _, tc := range []struct {
		current, latest string
		want            bool
	}{
		{"0.2.1", "v0.2.2", true},
		{"v0.9.9", "v0.10.0", true},
		{"1.0.0", "0.99.99", false},
		{"0.2.2", "v0.2.2", false},
		{"0.2.2-dev", "v0.2.2", true},
		{"0.2.2-dev", "v0.2.1", false},
		{"0.2.2+build.12", "v0.2.2", false},
		{"0.2.2", "v0.3.0-beta.1", false},
		{"dev", "v0.2.2", false},
		{"unknown", "v0.2.2", false},
		{"0.2.1", "v02.2.2", false},
		{"0.2.1", "v0.2.2/../../other", false},
		{"0.2.1", "9999999999999999999999.0.0", false},
	} {
		t.Run(tc.current+"_"+tc.latest, func(t *testing.T) {
			if got := isNewerRelease(tc.current, tc.latest); got != tc.want {
				t.Fatalf("isNewerRelease(%q, %q) = %v", tc.current, tc.latest, got)
			}
		})
	}
}

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchLatestRelease(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		fail   bool
	}{
		{"stable", 200, `{"tag_name":"v0.2.2","html_url":"https://untrusted.example"}`, false},
		{"no-release", 404, `{}`, true},
		{"rate-limited", 403, `{}`, true},
		{"server-error", 500, `{}`, true},
		{"invalid-json", 200, `<html>error</html>`, true},
		{"empty-payload", 200, `{}`, true},
		{"draft", 200, `{"tag_name":"v0.2.2","draft":true}`, true},
		{"prerelease", 200, `{"tag_name":"v0.2.2","prerelease":true}`, true},
		{"preview-tag", 200, `{"tag_name":"v0.2.2-beta"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: releaseTransport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("User-Agent") == "" || r.Header.Get("Accept") != "application/vnd.github+json" {
					t.Fatal("missing API headers")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}
			release, err := fetchLatestRelease(context.Background(), client, latestReleaseAPI)
			if (err != nil) != tc.fail {
				t.Fatalf("release=%+v err=%v", release, err)
			}
			if !tc.fail && releasePage(release.Tag) != releasesURL+"/tag/v0.2.2" {
				t.Fatal("download link must stay on the project's release page")
			}
		})
	}
}

func TestReleaseCheckNetworkFailureAndCancellation(t *testing.T) {
	failure := errors.New("offline")
	client := &http.Client{Transport: releaseTransport(func(r *http.Request) (*http.Response, error) {
		if r.Context().Err() != nil {
			return nil, r.Context().Err()
		}
		return nil, failure
	})}
	if _, err := fetchLatestRelease(context.Background(), client, latestReleaseAPI); !errors.Is(err, failure) {
		t.Fatalf("network failure = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fetchLatestRelease(ctx, client, latestReleaseAPI); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
}
