Outside Linux, `scripts/build.sh` stages the Linux `windlock` binary here while building the host binary (which embeds it), then deletes it. This file keeps `//go:embed all:bin` valid when empty.
