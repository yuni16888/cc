#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")"
convert -size 256x256 xc:none -fill '#191817' -stroke '#ecc56a' -strokewidth 7 -draw "roundrectangle 7,7 248,248 54,54" \
  -stroke none -fill '#f0cd78' -font DejaVu-Sans-Bold -gravity center -pointsize 130 -annotate +0+4 A8 -define icon:auto-resize=128,64,48,32,24,16 ../cmd/a8/app.ico
