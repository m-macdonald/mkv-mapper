package engine

import (
	"context"
	"fmt"

	"m-macdonald/mkv-mapper/internal/discdb"
	"m-macdonald/mkv-mapper/internal/event"
	"m-macdonald/mkv-mapper/internal/files"
	"m-macdonald/mkv-mapper/internal/makemkv"
	"m-macdonald/mkv-mapper/internal/makemkv/lines"
	"m-macdonald/mkv-mapper/internal/model"
	"m-macdonald/mkv-mapper/internal/naming"

	"go.uber.org/zap"
)

type Engine struct {
	makemkv  *makemkv.Client
	discdb   *discdb.CachedClient
	selector model.Selector
	logger   *zap.SugaredLogger
	naming   naming.Generators
}

type EngineEventSink func(event.Event)

func New(
	makemkv *makemkv.Client,
	discdb *discdb.CachedClient,
	logger *zap.SugaredLogger,
	selector model.Selector,
	naming naming.Generators,
) *Engine {
	return &Engine{
		makemkv:  makemkv,
		discdb:   discdb,
		logger:   logger,
		selector: selector,
		naming:   naming,
	}
}

// TODO: ScanDisc returns makemkv.DiscInfo, maybe this should be moved into model? The commands do not need to be aware of makemkv
func (e *Engine) ScanDisc(ctx context.Context, discRoot string) (model.DiscIdentity, makemkv.DiscInfo, error) {
	resolvedRoot, err := e.resolveDiscRoot(discRoot)
	if err != nil {
		return model.DiscIdentity{}, makemkv.DiscInfo{}, err
	}

	discInfo, err := e.makemkv.ReadDisc(ctx, resolvedRoot)
	if err != nil {
		return model.DiscIdentity{}, makemkv.DiscInfo{}, fmt.Errorf("unable to read disc titles with MakeMKV: %w", err)
	}

	identity := model.DiscIdentity{
		DiscRoot: resolvedRoot,
		Label:    discInfo.Label,
	}

	return identity, discInfo, nil
}

func parsedLineToEvent(line lines.ParsedLine) (event.Event, bool) {
	switch l := line.(type) {
	case lines.ProgressValue:
		return event.ProgressPercentEvent{
			TotalPercent:   l.TotalPercent(),
			CurrentPercent: l.CurrentPercent(),
		}, true
	case lines.ProgressCurrent:
		return event.ProgressCurrentEvent{
			Message: l.Name,
		}, true
	case lines.ProgressTitle:
		return event.ProgressTotalEvent{
			Message: l.Name,
		}, true
	case lines.Message:
		return event.MessageEvent{
			Message: l.Message,
		}, true
	}

	return nil, false
}

func resolveOutputDirectory[C any](directoryGen naming.Generator[C], ctx C) (string, error) {
	outputDir, err := directoryGen(ctx)
	if err != nil {
		return "", fmt.Errorf("resolving output directory: %w", err)
	}
	if err := files.EnsureDir(outputDir); err != nil {
		return "", err
	}
	return outputDir, nil
}
