#!/bin/bash
# Android has no video encoder here, so it hands over plain frames and ffmpeg makes the video.
timeout "${1:-10}" adb exec-out screenrecord --output-format raw-frames --size 720x1520 - 2>/dev/null \
  | ffmpeg -v fatal -y -use_wallclock_as_timestamps 1 -f rawvideo -pix_fmt rgb24 -s 720x1520 -i - \
      -vf fps=30 -c:v libx264 -preset veryfast -pix_fmt yuv420p -movflags +faststart /tmp/r.mp4
