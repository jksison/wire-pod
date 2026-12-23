package assistant

import (
	"context"
	"encoding/base64"
	"time"

	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
	"github.com/kercre123/wire-pod/chipper/pkg/botconn"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	"github.com/sashabaranov/go-openai"
)

func whatDoYouSee(esn string) {
	robot, err := botconn.Get(esn)
	if err != nil {
		speak(esn, "I can't reach my camera right now.")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	shot, err := robot.Conn.CaptureSingleImage(ctx, &vectorpb.CaptureSingleImageRequest{})
	if err != nil || len(shot.Data) == 0 {
		logger.Println("Assistant: camera capture failed: " + err.Error())
		speak(esn, "I couldn't take a picture just now.")
		return
	}

	client, model := llmClient()
	if client == nil {
		speak(esn, "My brain is offline right now, so I can't describe what I see.")
		return
	}

	reqCtx, reqCancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer reqCancel()
	resp, err := client.CreateChatCompletion(reqCtx, openai.ChatCompletionRequest{
		Model: model,
		Messages: []openai.ChatCompletionMessage{{
			Role:    openai.ChatMessageRoleUser,
			Content: `You are speaking aloud through a small robot's speaker. Describe what you see in one or two short, friendly sentences.`,
			MultiContent: []openai.ChatMessagePart{
				{Type: openai.ChatMessagePartTypeImageURL, ImageURL: &openai.ChatMessageImageURL{
					URL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(shot.Data),
				}},
			},
		}},
	})
	if err != nil {
		logger.Println("Assistant: vision LLM error: " + err.Error())
		speak(esn, "I took a picture, but I couldn't make sense of it.")
		return
	}
	if len(resp.Choices) == 0 {
		speak(esn, "I took a picture, but I have nothing to report.")
		return
	}
	speak(esn, resp.Choices[0].Message.Content)
}

// llmClient builds an OpenAI-compatible client from wire-pod's knowledge config.
func llmClient() (*openai.Client, string) {
	cfg := vars.Config().Knowledge
	if !cfg.Enable {
		return nil, ""
	}
	var client *openai.Client
	switch cfg.Provider {
	case "together":
		conf := openai.DefaultConfig(cfg.Key)
		conf.BaseURL = "https://api.together.xyz/v1"
		client = openai.NewClientWithConfig(conf)
	case "custom":
		conf := openai.DefaultConfig(cfg.Key)
		conf.BaseURL = cfg.Endpoint
		client = openai.NewClientWithConfig(conf)
	case "openai":
		client = openai.NewClient(cfg.Key)
	case "monica":
		conf := openai.DefaultConfig(cfg.Key)
		conf.BaseURL = "https://openapi.monica.im/v1"
		client = openai.NewClientWithConfig(conf)
	default:
		return nil, ""
	}
	return client, cfg.Model
}
