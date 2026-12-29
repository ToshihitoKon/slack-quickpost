package main

import (
	"context"

	"github.com/slack-go/slack"
)

type SlackClient interface {
	GetUploadURLExternalContext(context.Context, slack.GetUploadURLExternalParameters) (*slack.GetUploadURLExternalResponse, error)
	UploadToURL(context.Context, slack.UploadToURLParameters) error
	CompleteUploadExternalContext(context.Context, slack.CompleteUploadExternalParameters) (*slack.CompleteUploadExternalResponse, error)
	GetFileInfoContext(context.Context, string, int, int) (*slack.File, []slack.Comment, *slack.Paging, error)
	PostMessage(string, ...slack.MsgOption) (string, string, error)
	DeleteMessage(channel, messageTimestamp string) (string, string, error)
	DeleteFile(fileID string) error
}
