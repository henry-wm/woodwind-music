#!/usr/bin/env bash
# Run from the repository root. Every iteration gets a new process and data dir.
set -euo pipefail

cases=(
  PlaylistCover ArtworkRemoval CustomTheme
  PhonePluginInstallReviewAndRemove PluginMyGoSettingsUIAndDisableSwitch
  PluginSettingsInputsSurvive KugouMusicCloudNavigationRemoved
  WallShowsPlayingTrack KugouHomeCacheSurvives
  LibraryRadioFeedsAndDeduplicates SequenceOutput
)
pattern=$(IFS='|'; echo "^Test(${cases[*]})")

for round in 1 2 3; do
  echo "Stability run $round/3"
  go run scripts/test-quiet.go -run "$pattern" ./internal/app
done
