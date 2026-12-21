#ifndef WATCHIT_RENDERER_H
#define WATCHIT_RENDERER_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// Window lifecycle
void wi_load_persian_fonts(const char** paths, int count);
int  wi_init_and_run(const char* title_utf8, int width, int height);
void wi_request_redraw(void);
void wi_post_wake(void);
void wi_set_anim_timer(int enable);
void wi_toggle_fullscreen(void);
int  wi_is_fullscreen(void);
void wi_set_cursor_hand(int hand);
void wi_set_cursor_hidden(int hidden);
float wi_get_dpi_scale(void);
void wi_quit(void);

// Clipboard helpers (caller frees wi_get_clipboard result with wi_free)
char* wi_get_clipboard(void);
void  wi_set_clipboard(const char* text_utf8);
void  wi_free(void* p);

// Direct2D drawing primitives (valid only inside goOnRender)
void wi_clear(float r, float g, float b, float a);
void wi_fill_rect(float x, float y, float w, float h, float r, float g, float b, float a);
void wi_fill_rounded_rect(float x, float y, float w, float h, float rx, float ry, float r, float g, float b, float a);
void wi_stroke_rounded_rect(float x, float y, float w, float h, float rx, float ry, float strokeW, float r, float g, float b, float a);
void wi_fill_linear_grad_rect(float x, float y, float w, float h, float rx,
                              int vertical,
                              float r0, float g0, float b0, float a0,
                              float r1, float g1, float b1, float a1);
void wi_fill_diag_grad_rect(float x, float y, float w, float h, float rx,
                            float r0, float g0, float b0, float a0,
                            float r1, float g1, float b1, float a1);
void wi_fill_angle_grad_rect(float x, float y, float w, float h, float rx,
                             float angleDeg, float stop1Pos,
                             float r0, float g0, float b0, float a0,
                             float r1, float g1, float b1, float a1);
void wi_fill_grad4_rect(float x, float y, float w, float h, float rx, int vertical,
                        float p1, float p2,
                        float r0, float g0, float b0, float a0,
                        float r1, float g1, float b1, float a1,
                        float r2, float g2, float b2, float a2,
                        float r3, float g3, float b3, float a3);
void wi_fill_circle(float cx, float cy, float radius, float r, float g, float b, float a);
void wi_draw_vector_icon(int kind, float cx, float cy, float size, float strokeW, float r, float g, float b, float a);
void wi_draw_radial_glow(float cx, float cy, float rx, float ry, float r, float g, float b, float innerAlpha);
void wi_draw_arc_spinner(float cx, float cy, float radius, float strokeW, float angleRad, float r, float g, float b, float a);

// Clipping
void wi_push_rect_clip(float x, float y, float w, float h);
void wi_pop_rect_clip(void);
void wi_push_rounded_clip(float x, float y, float w, float h, float radius);
void wi_pop_rounded_clip(void);

// DirectWrite text (align: 0=leading, 1=center, 2=trailing; vAlign: 0=top, 1=center, 2=bottom; wrap: 0=ellipsis, 1=wrap)
void  wi_draw_text(const char* text_utf8, float x, float y, float w, float h,
                   float fontSize, int weight,
                   float r, float g, float b, float a,
                   int align, int vAlign, int wrap, int autoRTL);
void  wi_draw_brand_text(const char* text_utf8, float x, float y, float w, float h,
                         float fontSize, float letterSpacing,
                         float r, float g, float b, float a);
float wi_measure_text_height(const char* text_utf8, float maxW, float fontSize, int weight, int autoRTL);
float wi_measure_text_width(const char* text_utf8, float fontSize, int weight);

// GPU WIC image cache
int  wi_has_image(uint64_t id);
int  wi_upload_image(uint64_t id, const void* bytes, int len);
void wi_draw_image(uint64_t id, float x, float y, float w, float h, float radius, int coverMode, float opacity);
void wi_draw_image_aligned(uint64_t id, float x, float y, float w, float h, float radius, int coverMode, float alignY, float opacity);
void wi_evict_images(int maxCount);

// Live video BGRA frame texture
void wi_update_video_frame(const void* bgra, int w, int h);
void wi_draw_video_frame(float x, float y, float w, float h);

// Go callbacks implemented in callbacks.go
extern void goOnRender(int width, int height, float dpiScale);
extern void goOnMouseMove(float x, float y);
extern void goOnMouseButton(int button, int down, float x, float y);
extern void goOnMouseWheel(float delta, float x, float y, int shift);
extern void goOnKeyDown(int vk, int ctrl, int shift, int alt);
extern void goOnChar(uint32_t runeVal);
extern void goOnResize(int width, int height, float dpiScale);
extern void goOnClose(void);

#ifdef __cplusplus
}
#endif

#endif // WATCHIT_RENDERER_H
