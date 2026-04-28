package grpc

import (
	"context"
	"fmt"
	"strings"

	"connectrpc.com/connect"
	zarlv1 "github.com/zarldev/zarl/transport/grpc/gen/zarl/v1"
)

// Voice Settings — TTS voice configuration + preview.

func (a *AdminServer) GetVoiceSettings(ctx context.Context, req *connect.Request[zarlv1.GetVoiceSettingsRequest]) (*connect.Response[zarlv1.GetVoiceSettingsResponse], error) {
	if a.synthesizer == nil {
		return nil, connect.NewError(connect.CodeUnavailable, fmt.Errorf("TTS not configured"))
	}
	return connect.NewResponse(&zarlv1.GetVoiceSettingsResponse{
		Speaker:     int32(a.synthesizer.Speaker()),
		Speed:       a.synthesizer.Speed(),
		NumSpeakers: int32(a.synthesizer.NumSpeakers()),
	}), nil
}

func (a *AdminServer) SetVoiceSettings(ctx context.Context, req *connect.Request[zarlv1.SetVoiceSettingsRequest]) (*connect.Response[zarlv1.SetVoiceSettingsResponse], error) {
	if a.synthesizer == nil {
		return nil, connect.NewError(connect.CodeUnavailable, fmt.Errorf("TTS not configured"))
	}
	a.synthesizer.Tune(int(req.Msg.Speaker), req.Msg.Speed)

	v := fmt.Sprintf("%d:%.2f", req.Msg.Speaker, req.Msg.Speed)
	if err := a.settings.Set(ctx, "voice", v); err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("persist voice setting: %w", err))
	}

	return connect.NewResponse(&zarlv1.SetVoiceSettingsResponse{}), nil
}

func (a *AdminServer) PreviewVoice(ctx context.Context, req *connect.Request[zarlv1.PreviewVoiceRequest]) (*connect.Response[zarlv1.PreviewVoiceResponse], error) {
	if a.synthesizer == nil {
		return nil, connect.NewError(connect.CodeUnavailable, fmt.Errorf("TTS not configured"))
	}
	// Preview temporarily swaps voice; restore on return so the setting is
	// untouched after the preview renders.
	origSpeaker := a.synthesizer.Speaker()
	origSpeed := a.synthesizer.Speed()
	a.synthesizer.Tune(int(req.Msg.Speaker), req.Msg.Speed)
	defer a.synthesizer.Tune(origSpeaker, origSpeed)

	previewText := strings.TrimSpace(req.Msg.Text)
	if previewText == "" {
		previewText = "Hi there! This is what I sound like. How do you like my voice?"
	}
	pcm, err := a.synthesizer.Synthesize(ctx, previewText)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("synthesize preview: %w", err))
	}
	pcmBytes := make([]byte, len(pcm)*2)
	for i, s := range pcm {
		pcmBytes[i*2] = byte(s)
		pcmBytes[i*2+1] = byte(s >> 8)
	}
	return connect.NewResponse(&zarlv1.PreviewVoiceResponse{
		Pcm:        pcmBytes,
		SampleRate: int32(a.synthesizer.SampleRate()),
	}), nil
}
