package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/slack-go/slack"
)

func postSnippet(client SlackClient, opts *PostOptions, text string) (*CliOutput, error) {
	name := time.Now().Format("20060102_150405.999999") + ".txt"
	file, err := uploadFile(client, strings.NewReader(text), name, len(text))
	if err != nil {
		return nil, err
	}
	return completeUpload(client, opts, []slack.FileSummary{file})
}

func postFiles(client SlackClient, opts *PostOptions, paths []string) (*CliOutput, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("--file requires a non-empty path")
	}
	files := make([]slack.FileSummary, 0, len(paths))
	for _, path := range paths {
		file, err := uploadPath(client, path)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return completeUpload(client, opts, files)
}

func uploadPath(client SlackClient, path string) (slack.FileSummary, error) {
	file, err := os.Open(path)
	if err != nil {
		return slack.FileSummary{}, fmt.Errorf("failed to open file: %s: %w", path, err)
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return slack.FileSummary{}, fmt.Errorf("failed to stat file: %s: %w", path, err)
	}
	summary, err := uploadFile(client, file, filepath.Base(path), int(st.Size()))
	if err != nil {
		return slack.FileSummary{}, fmt.Errorf("failed to upload file: %s: %w", path, err)
	}
	return summary, nil
}

// slack.UploadFile はファイルごとに投稿を確定するため、ここでは転送までに留める。
func uploadFile(client SlackClient, reader io.Reader, name string, size int) (slack.FileSummary, error) {
	ctx := context.Background()
	upload, err := client.GetUploadURLExternalContext(ctx, slack.GetUploadURLExternalParameters{
		FileName: name,
		FileSize: size,
	})
	if err != nil {
		return slack.FileSummary{}, fmt.Errorf("GetUploadURLExternal: %w", err)
	}

	if upload.FileID == "" {
		return slack.FileSummary{}, fmt.Errorf("GetUploadURLExternal: missing file ID")
	}
	err = client.UploadToURL(ctx, slack.UploadToURLParameters{
		UploadURL: upload.UploadURL,
		Filename:  name,
		Reader:    reader,
	})
	if err != nil {
		return slack.FileSummary{}, fmt.Errorf("UploadToURL: %w", err)
	}
	return slack.FileSummary{ID: upload.FileID}, nil
}

func completeUpload(client SlackClient, opts *PostOptions, files []slack.FileSummary) (*CliOutput, error) {
	completed, err := client.CompleteUploadExternalContext(context.Background(), slack.CompleteUploadExternalParameters{
		Files:           files,
		Channel:         opts.channel,
		ThreadTimestamp: opts.threadTs,
	})
	if err != nil {
		return nil, fmt.Errorf("CompleteUploadExternal: %w", err)
	}
	if len(completed.Files) != len(files) {
		return nil, fmt.Errorf("CompleteUploadExternal: received %d files instead of %d", len(completed.Files), len(files))
	}

	// 応答の順序には依存せず、指定したファイルがすべて揃っていることを確認する。
	confirmed := make(map[string]bool, len(completed.Files))
	for _, file := range completed.Files {
		confirmed[file.ID] = true
	}
	for _, file := range files {
		if !confirmed[file.ID] {
			return nil, fmt.Errorf("CompleteUploadExternal: missing file %s", file.ID)
		}
		delete(confirmed, file.ID)
	}

	// どのファイルも同じメッセージに属するため、先頭の 1 件だけ問い合わせる。
	output := &CliOutput{
		Channel:   opts.channel,
		Timestamp: uploadTimestamp(client, files[0].ID, opts),
	}
	if len(files) == 1 {
		output.File = files[0].ID
	} else {
		for _, file := range files {
			output.Files = append(output.Files, file.ID)
		}
	}
	return output, nil
}

// 投稿はすでに成功している。files:read がない場合や shares の反映前は、再試行せず timestamp を省く。
func uploadTimestamp(client SlackClient, id string, opts *PostOptions) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	file, _, _, err := client.GetFileInfoContext(ctx, id, 1, 1)
	if err != nil || file == nil {
		return ""
	}
	// 同じチャンネルに複数の共有先があれば、指定したスレッドへの返信を優先する。
	var fallback string
	for _, shares := range [][]slack.ShareFileInfo{file.Shares.Public[opts.channel], file.Shares.Private[opts.channel]} {
		for _, share := range shares {
			if share.Ts == "" {
				continue
			}
			if share.ThreadTs == opts.threadTs {
				return share.Ts
			}
			if share.ThreadTs == "" && fallback == "" {
				fallback = share.Ts
			}
		}
	}
	return fallback
}
