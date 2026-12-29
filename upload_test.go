package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slack-go/slack"
)

func Test_runWith_multipleFiles_oneThreadReply(t *testing.T) {
	t.Setenv("SLACK_QUICKPOST_PROFILE", "")
	const content = "こんにちは\x00"
	dir := t.TempDir()
	path, other := filepath.Join(dir, "one, two.txt"), filepath.Join(dir, "upload.txt")
	for name, data := range map[string]string{path: content, other: "second"} {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	client := NewSlackMockClient()
	client.FileInfo.Shares = slack.Share{
		Public: map[string][]slack.ShareFileInfo{"C999": {{Ts: "999.000001"}}},
		Private: map[string][]slack.ShareFileInfo{"C123": {
			{Ts: "200.000000", ThreadTs: "100.000005"},
			{Ts: "200.000001"},
			{Ts: "200.000002", ThreadTs: "100.000001"},
		}},
	}
	client.CompletedFiles = []slack.FileSummary{{ID: "F0001MOCK"}, {ID: mockUploadFileID}}
	args := []string{"slack-quickpost", "--token", "xoxb-test", "--channel", "C123", "--thread-ts", "100.000001", "--file", path, "--file=" + other}
	code, stdout, stderr := runWithClient(args, client)
	want := `{"channel":"C123","timestamp":"200.000002","files":["F0000MOCK","F0001MOCK"]}` + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q, want 0, %q, empty stderr", code, stdout, stderr, want)
	}

	wantURLs := []slack.GetUploadURLExternalParameters{
		{FileName: "one, two.txt", FileSize: len(content)},
		{FileName: "upload.txt", FileSize: len("second")},
	}
	if !slices.Equal(client.GetUploadURLCalls, wantURLs) {
		t.Errorf("GetUploadURL calls = %+v, want %+v", client.GetUploadURLCalls, wantURLs)
	}
	wantUploads := []uploadToURLCall{
		{"https://upload.invalid/F0000MOCK", "one, two.txt", content},
		{"https://upload.invalid/F0001MOCK", "upload.txt", "second"},
	}
	if !slices.Equal(client.UploadToURLCalls, wantUploads) {
		t.Errorf("UploadToURL calls = %+v, want %+v", client.UploadToURLCalls, wantUploads)
	}
	if len(client.CompleteUploadCalls) != 1 || len(client.PostMessageCalls) != 0 {
		t.Fatalf("CompleteUpload calls = %d, PostMessage calls = %d, want 1 and 0", len(client.CompleteUploadCalls), len(client.PostMessageCalls))
	}
	post := client.CompleteUploadCalls[0]
	wantFiles := []slack.FileSummary{{ID: mockUploadFileID}, {ID: "F0001MOCK"}}
	if post.Channel != "C123" || post.ThreadTimestamp != "100.000001" || !slices.Equal(post.Files, wantFiles) {
		t.Errorf("unexpected post: %+v", post)
	}
	if !slices.Equal(client.GetFileInfoCalls, []string{mockUploadFileID}) {
		t.Errorf("GetFileInfo calls = %v, want only the first file", client.GetFileInfoCalls)
	}
}

func Test_runWith_uploadTimestamp(t *testing.T) {
	t.Setenv("SLACK_QUICKPOST_PROFILE", "")
	file := []string{"--file", "tests/upload.txt"}
	shares := slack.Share{Public: map[string][]slack.ShareFileInfo{"C123": {{}, {Ts: "200.000002"}}}}
	const withTS = `{"channel":"C123","timestamp":"200.000002","file":"F0000MOCK"}` + "\n"
	const withoutTS = `{"channel":"C123","file":"F0000MOCK"}` + "\n"

	tests := []struct {
		title  string
		args   []string
		shares slack.Share
		err    error
		want   string
	}{
		{"file", file, shares, nil, withTS},
		{"missing thread_ts", []string{"--file", "tests/upload.txt", "--thread-ts", "100.000001"}, shares, nil, withTS},
		{"snippet", []string{"--text", "hello", "--snippet"}, shares, nil, withTS},
		{"auto snippet", []string{"--text", strings.Repeat("a", 3001)}, shares, nil, withTS},
		{"not shared yet", file, slack.Share{}, nil, withoutTS},
		{"different channel", file, slack.Share{Private: map[string][]slack.ShareFileInfo{"C999": {{Ts: "999.000001"}}}}, nil, withoutTS},
		{"no files:read scope", file, slack.Share{}, errors.New("missing_scope"), withoutTS},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			client := NewSlackMockClient()
			client.FileInfo.Shares = tt.shares
			client.FileInfoErr = tt.err
			args := append([]string{"slack-quickpost", "--token", "xoxb-test", "--channel", "C123"}, tt.args...)
			code, stdout, _ := runWithClient(args, client)
			if code != 0 || stdout != tt.want {
				t.Errorf("exit code = %d, stdout = %q, want 0, %q", code, stdout, tt.want)
			}
			if !slices.Equal(client.GetFileInfoCalls, []string{mockUploadFileID}) {
				t.Errorf("GetFileInfo calls = %v, want [%s]", client.GetFileInfoCalls, mockUploadFileID)
			}
		})
	}
}

func Test_runWith_multipleFiles_failure(t *testing.T) {
	t.Setenv("SLACK_QUICKPOST_PROFILE", "")
	tests := []struct {
		title       string
		extraArgs   []string
		client      SlackMockClient
		wantError   string
		wantUploads int
		wantPosts   int
		wantCode    int
	}{
		{"empty path", []string{"--file="}, SlackMockClient{}, "--file requires a non-empty path", 0, 0, 1},
		{"missing file", []string{"--file", "tests/missing"}, SlackMockClient{}, "failed to open file", 1, 0, 1},
		{"second upload failed", []string{"--file", "go.mod", "--file", "go.sum"}, SlackMockClient{UploadErrAt: 2}, "go.mod: UploadToURL: upload failed", 2, 0, 1},
		{"missing ID", []string{"--file", "go.mod"}, SlackMockClient{CompletedFiles: []slack.FileSummary{{ID: mockUploadFileID}, {ID: mockUploadFileID}}}, "missing file F0001MOCK", 2, 1, 1},
		{"completion failed", []string{"--file", "go.mod", "--nofail"}, SlackMockClient{CompleteUploadErr: errors.New("channel_not_found")}, "channel_not_found", 2, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			args := append([]string{"slack-quickpost", "--token", "xoxb-test", "--channel", "C123", "--file", "tests/upload.txt"}, tt.extraArgs...)
			client := &tt.client
			code, stdout, _ := runWithClient(args, client)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			assertStdoutIsErrorJSON(t, stdout, tt.wantError)
			if len(client.UploadToURLCalls) != tt.wantUploads || len(client.CompleteUploadCalls) != tt.wantPosts || len(client.GetFileInfoCalls) != 0 {
				t.Errorf("uploads = %d, completions = %d, lookups = %d, want %d, %d, 0", len(client.UploadToURLCalls), len(client.CompleteUploadCalls), len(client.GetFileInfoCalls), tt.wantUploads, tt.wantPosts)
			}
		})
	}
}
