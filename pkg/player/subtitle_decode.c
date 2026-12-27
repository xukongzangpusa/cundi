#include "subtitle_decode.h"

#include <stdlib.h>
#include <string.h>
#include <strings.h>

#include <libavcodec/avcodec.h>
#include <libavutil/mem.h>
#include <libavutil/pixfmt.h>

// FFmpeg's native subrip/ass decoders fill rect->ass with a full ASS Dialogue
// line and leave rect->text empty. Skip the nine leading fields to get the
// actual caption text; the caller strips ASS override tags.
static const char *cundi_ass_text(const char *ass)
{
    const char *p = ass;
    int need = 8;
    if (strncasecmp(p, "Dialogue:", 9) == 0) {
        p += 9;
        while (*p == ' ' || *p == '\t') {
            p++;
        }
        need = 9;
    }
    int commas = 0;
    for (; *p; p++) {
        if (*p == ',') {
            if (++commas == need) {
                return p + 1;
            }
        }
    }
    return ass;
}

int cundi_decode_subtitle(int codec_id,
                          const uint8_t *extradata, int extradata_size,
                          int width, int height,
                          const uint8_t *data, int size, int64_t pts,
                          int duration_ms, cundi_sub_output *out)
{
    out->frames = NULL;
    out->count = 0;
    if (!data || size <= 0) {
        return 0;
    }

    const AVCodec *dec = avcodec_find_decoder((enum AVCodecID)codec_id);
    if (!dec) {
        return -1;
    }
    AVCodecContext *ctx = avcodec_alloc_context3(dec);
    if (!ctx) {
        return AVERROR(ENOMEM);
    }
    ctx->pkt_timebase = (AVRational){1, 1000};
    ctx->width = width;
    ctx->height = height;
    if (extradata && extradata_size > 0) {
        ctx->extradata = av_mallocz(extradata_size + AV_INPUT_BUFFER_PADDING_SIZE);
        if (!ctx->extradata) {
            avcodec_free_context(&ctx);
            return AVERROR(ENOMEM);
        }
        memcpy(ctx->extradata, extradata, extradata_size);
        ctx->extradata_size = extradata_size;
    }

    int ret = avcodec_open2(ctx, dec, NULL);
    if (ret < 0) {
        avcodec_free_context(&ctx);
        return ret;
    }

    AVPacket *pkt = av_packet_alloc();
    if (!pkt) {
        avcodec_free_context(&ctx);
        return AVERROR(ENOMEM);
    }
    ret = av_new_packet(pkt, size);
    if (ret < 0) {
        av_packet_free(&pkt);
        avcodec_free_context(&ctx);
        return ret;
    }
    memcpy(pkt->data, data, size);
    pkt->pts = pts;
    pkt->dts = pts;
    // pkt_timebase is 1/1000, so duration is in milliseconds. FFmpeg fills
    // sub.end_display_time from it when the decoder itself leaves it at zero.
    pkt->duration = duration_ms;

    AVSubtitle sub;
    memset(&sub, 0, sizeof(sub));
    int got = 0;
    ret = avcodec_decode_subtitle2(ctx, &sub, &got, pkt);
    if (ret < 0) {
        av_packet_free(&pkt);
        avcodec_free_context(&ctx);
        return ret;
    }

    if (got && sub.num_rects > 0) {
        cundi_sub_frame *frames = calloc(sub.num_rects, sizeof(*frames));
        if (!frames) {
            avsubtitle_free(&sub);
            av_packet_free(&pkt);
            avcodec_free_context(&ctx);
            return AVERROR(ENOMEM);
        }
        out->frames = frames;
        for (unsigned i = 0; i < sub.num_rects; i++) {
            AVSubtitleRect *r = sub.rects[i];
            cundi_sub_frame *f = &frames[out->count];
            f->start_ms = (int)sub.start_display_time;
            // PGS leaves end_display_time at UINT32_MAX; the caller derives the
            // end from the next cue's start.
            f->end_ms = sub.end_display_time == UINT32_MAX ? 0 : (int)sub.end_display_time;

            if (r->type == SUBTITLE_BITMAP) {
                f->is_bitmap = 1;
                f->x = r->x;
                f->y = r->y;
                f->w = r->w;
                f->h = r->h;
                // FFmpeg 9: data[0] is an 8-bit palette index plane,
                // data[1] is an AVPALETTE_SIZE uint32_t palette (0xRRGGBBAA).
                if (r->data[0] && r->data[1] && r->w > 0 && r->h > 0 &&
                    r->linesize[0] >= r->w) {
                    size_t len = (size_t)r->w * (size_t)r->h * 4;
                    uint8_t *rgba = malloc(len);
                    if (rgba) {
                        uint32_t *pal = (uint32_t *)r->data[1];
                        for (int y = 0; y < r->h; y++) {
                            const uint8_t *src = r->data[0] + (ptrdiff_t)y * r->linesize[0];
                            uint8_t *dst = rgba + (size_t)y * r->w * 4;
                            for (int x = 0; x < r->w; x++) {
                                uint8_t idx = src[x];
                                uint32_t c = pal[idx];
                                dst[x * 4 + 0] = (uint8_t)((c >> 24) & 0xFF);
                                dst[x * 4 + 1] = (uint8_t)((c >> 16) & 0xFF);
                                dst[x * 4 + 2] = (uint8_t)((c >> 8) & 0xFF);
                                dst[x * 4 + 3] = (uint8_t)(c & 0xFF);
                            }
                        }
                        f->rgba = rgba;
                        f->rgba_len = (int)len;
                    }
                }
                out->count++;
                continue;
            }

            const char *text = r->text ? r->text : (r->ass ? cundi_ass_text(r->ass) : NULL);
            if (text && *text) {
                f->text = av_strdup(text);
                if (f->text) {
                    out->count++;
                }
            }
        }
        if (out->count == 0) {
            free(out->frames);
            out->frames = NULL;
        }
    }

    avsubtitle_free(&sub);
    av_packet_free(&pkt);
    avcodec_free_context(&ctx);
    return 0;
}

void cundi_free_subtitle_output(cundi_sub_output *out)
{
    if (!out) {
        return;
    }
    for (int i = 0; i < out->count; i++) {
        av_free(out->frames[i].text);
        free(out->frames[i].rgba);
    }
    free(out->frames);
    out->frames = NULL;
    out->count = 0;
}
