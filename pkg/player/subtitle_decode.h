// Minimal bridge to FFmpeg's subtitle decoder. go-astiav v0.43 does not expose
// AVSubtitle, so this helper takes plain Go values and returns plain C frames.
#ifndef CUNDI_SUBTITLE_DECODE_H
#define CUNDI_SUBTITLE_DECODE_H

#include <stdint.h>

typedef struct {
    int is_bitmap;
    int x, y, w, h;          // bitmap rectangle in video pixels
    int start_ms;            // relative to the packet PTS
    int end_ms;
    char *text;              // UTF-8 text or ASS event line for text rects
    uint8_t *rgba;           // straight-alpha RGBA pixels for bitmap rects
    int rgba_len;
} cundi_sub_frame;

typedef struct {
    cundi_sub_frame *frames;
    int count;
} cundi_sub_output;

// Returns a negative FFmpeg error on failure, 0 otherwise. When got_subtitle is
// false, out->count is zero (a clear event).
int cundi_decode_subtitle(int codec_id,
                          const uint8_t *extradata, int extradata_size,
                          int width, int height,
                          const uint8_t *data, int size, int64_t pts,
                          int duration_ms, cundi_sub_output *out);

void cundi_free_subtitle_output(cundi_sub_output *out);

#endif
