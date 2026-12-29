package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/slack-go/slack"
)

const (
	mockPostMessageTimestamp = "1234567890.123456"
	mockUploadFileID         = "F0000MOCK"
)

type postMessageCall struct {
	channel string
	text    string
}

type uploadToURLCall struct {
	url      string
	filename string
	content  string
}

type SlackMockClient struct {
	ContentType string

	GetUploadURLCalls   []slack.GetUploadURLExternalParameters
	UploadToURLCalls    []uploadToURLCall
	CompleteUploadCalls []slack.CompleteUploadExternalParameters
	GetFileInfoCalls    []string
	PostMessageCalls    []postMessageCall
	DeleteMessageCalls  []MessageRef
	DeleteFileCalls     []string

	UploadErrAt       int
	CompleteUploadErr error
	CompletedFiles    []slack.FileSummary
	FileInfo          slack.File
	FileInfoErr       error
	DeleteMessageErr  error
	DeleteFileErr     error
}

func NewSlackMockClient() *SlackMockClient {
	return &SlackMockClient{}
}

func (smc *SlackMockClient) GetUploadURLExternalContext(_ context.Context, params slack.GetUploadURLExternalParameters) (*slack.GetUploadURLExternalResponse, error) {
	smc.GetUploadURLCalls = append(smc.GetUploadURLCalls, params)
	id := fmt.Sprintf("F%04dMOCK", len(smc.GetUploadURLCalls)-1)
	return &slack.GetUploadURLExternalResponse{FileID: id, UploadURL: "https://upload.invalid/" + id}, nil
}

func (smc *SlackMockClient) UploadToURL(_ context.Context, params slack.UploadToURLParameters) error {
	content, err := io.ReadAll(params.Reader)
	if err != nil {
		return err
	}
	smc.UploadToURLCalls = append(smc.UploadToURLCalls, uploadToURLCall{params.UploadURL, params.Filename, string(content)})
	if len(smc.UploadToURLCalls) == smc.UploadErrAt {
		return errors.New("upload failed")
	}
	return nil
}

func (smc *SlackMockClient) CompleteUploadExternalContext(_ context.Context, params slack.CompleteUploadExternalParameters) (*slack.CompleteUploadExternalResponse, error) {
	smc.ContentType = "file"
	smc.CompleteUploadCalls = append(smc.CompleteUploadCalls, params)
	files := smc.CompletedFiles
	if files == nil {
		files = params.Files
	}
	return &slack.CompleteUploadExternalResponse{Files: files}, smc.CompleteUploadErr
}

func (smc *SlackMockClient) GetFileInfoContext(_ context.Context, fileID string, count, page int) (*slack.File, []slack.Comment, *slack.Paging, error) {
	smc.GetFileInfoCalls = append(smc.GetFileInfoCalls, fileID)
	return &smc.FileInfo, nil, nil, smc.FileInfoErr
}

func (smc *SlackMockClient) PostMessage(channel string, opts ...slack.MsgOption) (string, string, error) {
	_, values, err := slack.UnsafeApplyMsgOptions("", channel, "", opts...)
	if err != nil {
		return "", "", err
	}
	smc.ContentType = "message"
	smc.PostMessageCalls = append(smc.PostMessageCalls, postMessageCall{channel: channel, text: values.Get("text")})
	return channel, mockPostMessageTimestamp, nil
}

// chat.delete は削除したメッセージの channel と ts を返すため、モックは引数をそのまま返す
func (smc *SlackMockClient) DeleteMessage(channel, messageTimestamp string) (string, string, error) {
	smc.ContentType = "delete-message"
	smc.DeleteMessageCalls = append(smc.DeleteMessageCalls, MessageRef{channel: channel, timestamp: messageTimestamp})
	if smc.DeleteMessageErr != nil {
		return "", "", smc.DeleteMessageErr
	}
	return channel, messageTimestamp, nil
}

func (smc *SlackMockClient) DeleteFile(fileID string) error {
	smc.ContentType = "delete-file"
	smc.DeleteFileCalls = append(smc.DeleteFileCalls, fileID)
	return smc.DeleteFileErr
}
