package main

import (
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

type SlackMockClient struct {
	ContentType string

	UploadFileCalls    []slack.UploadFileParameters
	PostMessageCalls   []postMessageCall
	DeleteMessageCalls []MessageRef
	DeleteFileCalls    []string

	DeleteMessageErr error
	DeleteFileErr    error
}

func NewSlackMockClient() *SlackMockClient {
	return &SlackMockClient{}
}

func (smc *SlackMockClient) UploadFile(params slack.UploadFileParameters) (*slack.FileSummary, error) {
	smc.ContentType = "file"
	smc.UploadFileCalls = append(smc.UploadFileCalls, params)
	return &slack.FileSummary{ID: mockUploadFileID}, nil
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
