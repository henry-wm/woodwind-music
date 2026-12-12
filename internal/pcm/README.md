# PCM extensions

Adapted from [henry-wm/nsgo at a8aad737cc56](https://github.com/henry-wm/nsgo/tree/a8aad737cc56/audio/sequence) under the [Apache 2.0 license](LICENSE), including the generated decoder fixtures.

NSGo v0.6.0 owns WAV decoding, buffering, track transitions and crossfades. The codec package resamples compressed inputs into NSGo sources. The effects wrapper processes the stereo frames returned by the upstream mixer and advances volume ramps across underruns on the same output clock.
